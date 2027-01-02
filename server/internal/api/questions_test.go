package api

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"unpack/internal/ask"
	"unpack/internal/metrics"
	"unpack/internal/why"
)

// fakeAsker does what the question or id says.
type fakeAsker struct{}

func (fakeAsker) Ask(_ context.Context, _ ask.Visitor, question, after string, step func(ask.Step)) (*ask.Result, error) {
	switch question {
	case "":
		return nil, ask.ErrQuestion
	case "no AI":
		return nil, ask.ErrUnavailable
	case "over the limit":
		return nil, ask.ErrLimit
	case "breaks later":
		step(ask.Step{Step: "understood"})
		return nil, errors.New("password=secret")
	}
	step(ask.Step{Step: "understood"})
	step(ask.Step{Step: "measured"})
	return &ask.Result{ID: "new" + after, Question: question, Kind: ask.Answered}, nil
}

func (fakeAsker) Choose(_ context.Context, id string, metric metrics.ID, _ func(ask.Step)) (*ask.Result, error) {
	if metric != metrics.NetGMV {
		return nil, ask.ErrChoice
	}
	return &ask.Result{ID: id + "~net_gmv"}, nil
}

func (fakeAsker) Get(_ context.Context, id string) (*ask.Result, error) {
	if id != "known" {
		return nil, ask.ErrNotFound
	}
	return &ask.Result{ID: id}, nil
}

func (fakeAsker) Why(_ context.Context, from ask.Visitor, id string, step func(why.Step)) (*why.Reason, error) {
	if id != "known" || from.ID == "" {
		return nil, ask.ErrNotFound
	}
	step(why.Step{})
	return nil, ask.ErrUnavailable
}

func (fakeAsker) Reason(_ context.Context, id string) (*why.Reason, error) {
	if id != "known" {
		return nil, ask.ErrNotFound
	}
	return &why.Reason{Question: "why?"}, nil
}

func (fakeAsker) Vote(_ context.Context, from ask.Visitor, id string, _ bool, comment string) error {
	switch {
	case id != "known" || from.ID == "":
		return ask.ErrNotFound
	case comment == "too long":
		return ask.ErrComment
	}
	return nil
}

func (fakeAsker) Visit(context.Context, string) {}

func (fakeAsker) Usage(context.Context) (*ask.Usage, error) {
	return &ask.Usage{Since: "2027-01-02"}, nil
}

func TestQuestions(t *testing.T) {
	const asJSON = "application/json"
	for _, c := range []struct {
		name, method, path, kind, body string
		status                         int
		want                           string // the whole reply, or its start
	}{
		{"steps, then the result", "POST", "/api/questions", asJSON, `{"question":"why?"}`, 200,
			`{"step":"understood"}` + "\n" + `{"step":"measured"}` + "\n" + `{"result":{"id":"new"`},
		{"AI unavailable", "POST", "/api/questions", asJSON, `{"question":"no AI"}`, 503, `{"error":"ai_unavailable"}`},
		{"over the limit", "POST", "/api/questions", asJSON, `{"question":"over the limit"}`, 429, `{"error":"limit"}`},
		{"fails after a step", "POST", "/api/questions", asJSON, `{"question":"breaks later"}`, 200, `{"step":"understood"}` + "\n" + `{"error":"failed"}` + "\n"},
		{"empty question", "POST", "/api/questions", asJSON, `{}`, 400, `{"error":"bad_question"}`},
		{"not JSON", "POST", "/api/questions", asJSON, `why?`, 400, `{"error"`},
		{"too large", "POST", "/api/questions", asJSON, `{"question":"` + strings.Repeat("a", largest) + `"}`, 400, `{"error"`},
		{"a form from another site", "POST", "/api/questions", "text/plain", `{"question":"why?"}`, 415, `{"error"`},
		{"choice", "POST", "/api/questions/q/choice", asJSON, `{"choice":"net_gmv"}`, 200, `{"result":{"id":"q~net_gmv"`},
		{"choice not offered", "POST", "/api/questions/q/choice", asJSON, `{"choice":"hours_online"}`, 400, `{"error":"not_offered"}`},
		{"answer", "GET", "/api/answers/known", "", "", 200, `{"id":"known"`},
		{"vote", "POST", "/api/answers/known/vote", asJSON, `{"right":false,"comment":"wrong shop"}`, 204, ""},
		{"vote without yes or no", "POST", "/api/answers/known/vote", asJSON, `{}`, 400, `{"error":"bad_vote"}`},
		{"vote with a long comment", "POST", "/api/answers/known/vote", asJSON, `{"right":false,"comment":"too long"}`, 400, `{"error":"bad_vote"}`},
		{"vote on nothing", "POST", "/api/answers/nope/vote", asJSON, `{"right":true}`, 404, `{"error":"not_found"}`},
		{"vote from another site's form", "POST", "/api/answers/known/vote", "text/plain", `{"right":true}`, 415, `{"error"`},
		{"a search that stops", "POST", "/api/answers/known/why", asJSON, `{}`, 200, `{"done":null,"found":null}` + "\n" + `{"error":"ai_unavailable"}` + "\n"},
		{"a search for no answer", "POST", "/api/answers/nope/why", asJSON, `{}`, 404, `{"error":"not_found"}`},
		{"a search from another site's form", "POST", "/api/answers/known/why", "text/plain", `{}`, 415, `{"error"`},
		{"a reason", "GET", "/api/answers/known/why", "", "", 200, `{"question":"why?"`},
		{"no reason yet", "GET", "/api/answers/nope/why", "", "", 404, `{"error":"not_found"}`},
		{"usage", "GET", "/api/usage", "", "", 200, `{"since":"2027-01-02"`},
		{"no such answer", "GET", "/api/answers/nope", "", "", 404, `{"error":"not_found"}`},
	} {
		r := httptest.NewRequest(c.method, c.path, strings.NewReader(c.body))
		r.Header.Set("Content-Type", c.kind)
		w := httptest.NewRecorder()
		New(fakeDB{}, nil, fakeAsker{}, everyone(t), "secret key", t.TempDir(), "test").ServeHTTP(w, r)
		if w.Code != c.status || !strings.HasPrefix(w.Body.String(), c.want) || strings.Contains(w.Body.String(), "secret") {
			t.Errorf("%s: got %d %q", c.name, w.Code, w.Body)
		}
	}
}
