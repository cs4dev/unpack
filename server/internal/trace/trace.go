// Package trace records how each question was answered, in Langfuse (SPEC AC-17). Spans leave in
// the background. When Langfuse does not answer they are dropped, and visitors notice nothing.
package trace

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/sdk/resource"
	sdk "go.opentelemetry.io/otel/sdk/trace"
	otrace "go.opentelemetry.io/otel/trace"
)

// Project is the id of the project in Langfuse, as in deploy/langfuse/compose.yaml.
const Project = "unpack"

// Open sends spans to the Langfuse at url. Without a url nothing is recorded. Call stop at the end, to send the last ones.
func Open(ctx context.Context, url, key, version string) (stop func(context.Context) error, err error) {
	if url == "" {
		return func(context.Context) error { return nil }, nil
	}
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) { slog.Warn("traces were not sent", "error", err) }))
	exporter, err := otlptracehttp.New(ctx,
		otlptracehttp.WithEndpointURL(strings.TrimRight(url, "/")+"/api/public/otel/v1/traces"),
		otlptracehttp.WithHeaders(headers(key)),
		otlptracehttp.WithTimeout(5*time.Second))
	if err != nil {
		return nil, fmt.Errorf("prepare traces: %w", err)
	}
	return use(sdk.NewBatchSpanProcessor(exporter), version), nil
}

func use(processor sdk.SpanProcessor, version string) func(context.Context) error {
	provider := sdk.NewTracerProvider(
		sdk.WithResource(resource.NewSchemaless(attribute.String("service.name", "unpack"))),
		sdk.WithSpanProcessor(release(version)), sdk.WithSpanProcessor(processor))
	otel.SetTracerProvider(provider)
	return provider.Shutdown
}

// release puts the running version on every span.
type release string

func (r release) OnStart(_ context.Context, s sdk.ReadWriteSpan) {
	s.SetAttributes(attribute.String("langfuse.release", string(r)))
}
func (release) OnEnd(sdk.ReadOnlySpan)           {}
func (release) Shutdown(context.Context) error   { return nil }
func (release) ForceFlush(context.Context) error { return nil }

// Kind is how Langfuse shows a span.
type Kind string

const (
	Chain      Kind = "chain"      // a question from start to end
	Generation Kind = "generation" // a call to the AI
	Work       Kind = "span"
	Query      Kind = "retriever"
)

// Level is how much attention a span needs.
type Level string

const (
	Normal  Level = "DEFAULT"
	Warning Level = "WARNING"
	Error   Level = "ERROR"
)

// Span is one piece of work.
type Span struct{ span otrace.Span }

// Start begins a span inside the one in ctx, or a new trace.
func Start(ctx context.Context, kind Kind, name string, input any) (context.Context, Span) {
	ctx, span := otel.Tracer("unpack").Start(ctx, name)
	s := Span{span}
	s.set("langfuse.observation.type", string(kind))
	s.set("langfuse.observation.input", input)
	return ctx, s
}

// TraceID is the trace the span is in, or empty when nothing is recorded.
func (s Span) TraceID() string {
	if !s.span.SpanContext().IsSampled() {
		return ""
	}
	return s.span.SpanContext().TraceID().String()
}

// Note adds a detail that Langfuse can filter by.
func (s Span) Note(name string, value any) { s.set("langfuse.observation.metadata."+name, value) }

// Cost records what a call to the AI used.
func (s Span) Cost(model string, input, output, nanoUSD int64) {
	s.set("langfuse.observation.model.name", model)
	s.set("langfuse.observation.usage_details", map[string]int64{"input": input, "output": output})
	s.set("langfuse.observation.cost_details", map[string]float64{"total": float64(nanoUSD) / 1e9})
}

// End finishes the span. message says why the level is not Normal.
func (s Span) End(output any, level Level, message string) {
	if output != nil {
		s.set("langfuse.observation.output", output)
	}
	s.set("langfuse.observation.level", string(level))
	if message != "" {
		s.set("langfuse.observation.status_message", message)
	}
	s.span.End()
}

func (s Span) set(name string, value any) {
	if !s.span.IsRecording() {
		return
	}
	text, ok := value.(string)
	if !ok {
		raw, err := json.Marshal(value)
		if err != nil {
			raw = []byte(`"could not be written"`)
		}
		text = string(raw)
	}
	s.span.SetAttributes(attribute.String(name, text))
}

// Queries makes a span for each database query made while answering a question. Others leave no trace.
type Queries struct{}

type queryKey struct{}

// TraceQueryStart is called by pgx.
func (Queries) TraceQueryStart(ctx context.Context, _ *pgx.Conn, q pgx.TraceQueryStartData) context.Context {
	if !otrace.SpanFromContext(ctx).IsRecording() || strings.HasPrefix(q.SQL, "begin") || q.SQL == "rollback" {
		return ctx
	}
	ctx, span := Start(ctx, Query, "query", q.SQL)
	span.Note("values", q.Args)
	return context.WithValue(ctx, queryKey{}, span)
}

// TraceQueryEnd is called by pgx, when the rows are read.
func (Queries) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, q pgx.TraceQueryEndData) {
	span, ok := ctx.Value(queryKey{}).(Span)
	if !ok || !span.span.IsRecording() {
		return
	}
	if q.Err != nil {
		span.End(nil, Error, q.Err.Error())
		return
	}
	span.End(q.CommandTag.String(), Normal, "")
}
