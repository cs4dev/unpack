package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"mime"
	"net/http"
	"time"

	"unpack/internal/ask"
	"unpack/internal/metrics"
	"unpack/internal/why"
)

// Asker answers questions. *ask.Service does.
type Asker interface {
	Ask(ctx context.Context, from ask.Visitor, question, after string, step func(ask.Step)) (*ask.Result, error)
	Choose(ctx context.Context, id string, metric metrics.ID, step func(ask.Step)) (*ask.Result, error)
	Get(ctx context.Context, id string) (*ask.Result, error)
	Why(ctx context.Context, from ask.Visitor, id string, step func(why.Step)) (*why.Reason, error)
	Reason(ctx context.Context, id string) (*why.Reason, error)
	Vote(ctx context.Context, from ask.Visitor, id string, yes bool, comment string) error
	Visit(ctx context.Context, visitor string)
	Usage(ctx context.Context) (*ask.Usage, error)
}

const (
	answerTime = 40 * time.Second // the AI's two tries and the slowest question on the full set; a search ends itself before
	largest    = 4 << 10          // bytes; 300 characters fit in any script
)

func addQuestions(mux *http.ServeMux, asker Asker, who visitors) {
	mux.HandleFunc("POST /api/questions", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Question string `json:"question"`
			After    string `json:"after"` // for a follow-up, the answer it was asked from
		}
		if read(w, r, &in) {
			from := who.identify(w, r)
			inSteps(w, r, func(ctx context.Context, step func(ask.Step)) (*ask.Result, error) {
				return asker.Ask(ctx, from, in.Question, in.After, step)
			})
		}
	})
	mux.HandleFunc("POST /api/questions/{id}/choice", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Choice metrics.ID `json:"choice"`
		}
		if read(w, r, &in) {
			inSteps(w, r, func(ctx context.Context, step func(ask.Step)) (*ask.Result, error) {
				return asker.Choose(ctx, r.PathValue("id"), in.Choice, step)
			})
		}
	})
	mux.HandleFunc("GET /api/answers/{id}", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), answerTime)
		defer cancel()
		result, err := asker.Get(ctx, r.PathValue("id"))
		if err != nil {
			status, body := failure(r, err)
			reply(w, status, body)
			return
		}
		reply(w, http.StatusOK, result)
	})
	mux.HandleFunc("POST /api/answers/{id}/why", func(w http.ResponseWriter, r *http.Request) {
		var in struct{}
		if read(w, r, &in) { // only JSON, so that another site's form cannot start a search
			from := who.identify(w, r)
			inSteps(w, r, func(ctx context.Context, step func(why.Step)) (*why.Reason, error) {
				return asker.Why(ctx, from, r.PathValue("id"), step)
			})
		}
	})
	mux.HandleFunc("GET /api/answers/{id}/why", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), answerTime)
		defer cancel()
		reason, err := asker.Reason(ctx, r.PathValue("id"))
		if err != nil {
			status, body := failure(r, err)
			reply(w, status, body)
			return
		}
		reply(w, http.StatusOK, reason)
	})
	mux.HandleFunc("POST /api/answers/{id}/vote", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Right   *bool  `json:"right"`
			Comment string `json:"comment"`
		}
		if !read(w, r, &in) {
			return
		}
		if in.Right == nil {
			reply(w, http.StatusBadRequest, map[string]string{"error": "bad_vote"})
			return
		}
		if err := asker.Vote(r.Context(), who.identify(w, r), r.PathValue("id"), *in.Right, in.Comment); err != nil {
			status, body := failure(r, err)
			reply(w, status, body)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

func read(w http.ResponseWriter, r *http.Request, into any) bool {
	if kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); kind != "application/json" {
		reply(w, http.StatusUnsupportedMediaType, map[string]string{"error": "send application/json"})
		return false
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, largest)).Decode(into); err != nil {
		reply(w, http.StatusBadRequest, map[string]string{"error": "the request could not be read"})
		return false
	}
	return true
}

// inSteps replies with one JSON object per line: each step as it is done, then {"result": …} or
// {"error": …}. An error before the first step has its usual status code instead.
func inSteps[S, R any](w http.ResponseWriter, r *http.Request, work func(context.Context, func(S)) (*R, error)) {
	ctx, cancel := context.WithTimeout(r.Context(), answerTime)
	defer cancel()
	started := false
	line := func(v any) {
		if !started {
			w.Header().Set("Content-Type", "application/x-ndjson")
			started = true
		}
		// A write fails when the visitor has left, which also ends ctx and with it the work.
		_ = json.NewEncoder(w).Encode(v)
		_ = http.NewResponseController(w).Flush()
	}
	result, err := work(ctx, func(s S) { line(s) })
	if err != nil {
		status, body := failure(r, err)
		if started {
			line(body)
		} else {
			reply(w, status, body)
		}
		return
	}
	line(map[string]any{"result": result})
}

// failure says what went wrong. Details go to the log only.
func failure(r *http.Request, err error) (int, map[string]string) {
	known := func(status int, code string) (int, map[string]string) {
		return status, map[string]string{"error": code}
	}
	switch {
	case r.Context().Err() != nil: // nobody is waiting for the reply
		return known(http.StatusServiceUnavailable, "cancelled")
	case errors.Is(err, ask.ErrQuestion):
		return known(http.StatusBadRequest, "bad_question")
	case errors.Is(err, ask.ErrComment):
		return known(http.StatusBadRequest, "bad_vote")
	case errors.Is(err, ask.ErrChoice):
		return known(http.StatusBadRequest, "not_offered")
	case errors.Is(err, ask.ErrNotFound):
		return known(http.StatusNotFound, "not_found")
	case errors.Is(err, ask.ErrLimit):
		return known(http.StatusTooManyRequests, "limit")
	case errors.Is(err, ask.ErrUnavailable):
		return known(http.StatusServiceUnavailable, "ai_unavailable")
	}
	slog.ErrorContext(r.Context(), "question failed", "error", err)
	return known(http.StatusInternalServerError, "failed")
}
