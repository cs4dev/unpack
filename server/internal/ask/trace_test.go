package ask

import (
	"context"
	"strings"
	"testing"

	"go.opentelemetry.io/otel"
	sdk "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace/noop"
)

// SPEC AC-17: a question leaves one trace with its plan, checks, queries and cost, and nothing about who asked.
func TestTrace(t *testing.T) {
	planner, _, _ := standIn(t, aiReply{text: wrongPlan}, aiReply{text: tampines})
	s, _, _ := service(t, planner)
	spans := tracetest.NewInMemoryExporter()
	otel.SetTracerProvider(sdk.NewTracerProvider(sdk.WithSyncer(spans)))
	t.Cleanup(func() { otel.SetTracerProvider(noop.NewTracerProvider()) })
	visitor := Visitor{"visitor-7Q", "203.0.113.9"}

	// ask returns the spans by name, and checks what is true for every trace.
	ask := func(question string) map[string][]map[string]string {
		t.Helper()
		spans.Reset()
		if _, err := s.Ask(context.Background(), visitor, question, "", nil); err != nil {
			t.Fatal(err)
		}
		found := map[string][]map[string]string{}
		all := spans.GetSpans()
		for _, span := range all {
			details := map[string]string{}
			for _, a := range span.Attributes {
				details[strings.TrimPrefix(string(a.Key), "langfuse.observation.")] = a.Value.AsString()
				for _, private := range []string{visitor.ID, visitor.Address} {
					if strings.Contains(a.Value.AsString(), private) {
						t.Errorf("%s: %s holds %q", span.Name, a.Key, private)
					}
				}
			}
			if span.SpanContext.TraceID() != all[0].SpanContext.TraceID() {
				t.Errorf("%s is in another trace", span.Name)
			}
			found[span.Name] = append(found[span.Name], details)
		}
		return found
	}

	got := ask("Why are orders down in Tampines?")
	if len(got) != 4 || len(got["question"]) != 1 || len(got["plan"]) != 2 || len(got["answer"]) != 1 || len(got["query"]) == 0 {
		t.Fatalf("got %v", got)
	}
	if q := got["question"][0]; q["input"] != "Why are orders down in Tampines?" || q["level"] != "DEFAULT" || !strings.Contains(q["output"], "Three restaurants") {
		t.Errorf("question: %v", q)
	}
	if p := got["plan"][0]; p["level"] != "WARNING" || p["metadata.outcome"] != "rejected" || p["cost_details"] != `{"total":0.00028}` {
		t.Errorf("rejected plan: %v", p)
	}
	if p := got["plan"][1]; p["level"] != "DEFAULT" || p["model.name"] != Model || p["usage_details"] != `{"input":1800,"output":200}` || !strings.Contains(p["output"], "completed_orders") {
		t.Errorf("plan: %v", p)
	}
	if a := got["answer"][0]; !strings.Contains(a["output"], `"checks_passed":[`) {
		t.Errorf("answer: %v", a)
	}

	// An example question costs nothing, and an answer that fails a check stands out.
	got = ask("Which restaurants in Punggol grew last week?")
	if len(got["plan"]) != 0 || got["answer"][0]["level"] != "WARNING" {
		t.Errorf("held answer: %v", got)
	}
}
