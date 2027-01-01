package ask

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"unpack/internal/answer"
	"unpack/internal/trace"
)

// endTrace records what a question led to. Nothing in a trace says who asked.
func (s *Service) endTrace(ctx context.Context, span trace.Span, r *Result, err error) {
	switch {
	case ctx.Err() != nil:
		span.End(nil, trace.Warning, "the visitor left, or it took too long")
	case errors.Is(err, ErrLimit), errors.Is(err, ErrChoice), errors.Is(err, ErrNotFound):
		span.End(nil, trace.Warning, err.Error())
	case err != nil:
		span.End(nil, trace.Error, err.Error())
	default:
		span.Note("question_id", r.ID)
		span.Note("result", r.Kind)
		out := map[string]any{"result": r.Kind}
		if r.Answer != nil {
			span.Note("status", r.Answer.Status)
			out["status"], out["headline"], out["lead"] = r.Answer.Status, plain(r.Answer.Headline), plain(r.Answer.Lead...)
		}
		if r.Reason != "" {
			out["reason"] = r.Reason
		}
		span.End(out, trace.Normal, "")
		if id := span.TraceID(); id != "" { // a vote on this answer goes there
			if err := s.Store.SetTrace(ctx, r.ID, id); err != nil {
				slog.WarnContext(ctx, "a vote cannot reach its trace", "error", err)
			}
		}
	}
}

func plain(lines ...answer.Line) string {
	var b strings.Builder
	for i, line := range lines {
		if i > 0 {
			b.WriteByte(' ')
		}
		for _, p := range line {
			b.WriteString(p.Text)
		}
	}
	return b.String()
}
