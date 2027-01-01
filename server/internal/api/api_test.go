package api

import (
	"context"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type fakeDB struct{ err error }

func (f fakeDB) Ping(context.Context) error { return f.err }

// everyone is a door without a password.
func everyone(t *testing.T) *Door {
	t.Helper()
	d, err := NewDoor(NoPassword, "secret key")
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestRoutes(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "web")
	for name, body := range map[string]string{"web/index.html": "the app", "web/app.js": "script", "secret": "private"} {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		name, path string
		db         error
		status     int
		body       string
	}{
		{"healthy", "/api/health", nil, 200, `"database":"ok"`},
		{"test results", "/api/evals/latest", nil, 200, `"ships":true`},
		{"one test question", "/api/evals/latest/how-many-food-orders-did-tampines-have-last", nil, 200, `"expected":"5,280"`},
		{"unknown test question", "/api/evals/latest/nope", nil, 404, `"error"`},
		{"database down", "/api/health", errors.New("refused"), 503, `"database":"unreachable"`},
		{"unknown API path", "/api/nope", nil, 404, `"error"`},
		{"metrics", "/api/metrics", nil, 200, `"id":"out_of_stock_rate"`},
		{"one metric, with its SQL", "/api/metrics/completed_orders", nil, 200, `NOT o.is_test;`},
		{"unknown metric", "/api/metrics/profit", nil, 404, `"error"`},
		{"part of a metric", "/api/metrics/refund_value", nil, 404, `"error"`},
		{"landing", "/", nil, 200, "the app"},
		{"built file", "/app.js", nil, 200, "script"},
		{"app route", "/map", nil, 200, "the app"},
	} {
		w := httptest.NewRecorder()
		New(fakeDB{c.db}, nil, fakeAsker{}, everyone(t), "secret key", dir, "test").ServeHTTP(w, httptest.NewRequest("GET", c.path, nil))
		if w.Code != c.status || !strings.Contains(w.Body.String(), c.body) {
			t.Errorf("%s: got %d %q", c.name, w.Code, w.Body)
		}
	}
	r := httptest.NewRequest("GET", "/", nil)
	r.URL.Path = "/../secret"
	w := httptest.NewRecorder()
	web(dir).ServeHTTP(w, r)
	if strings.Contains(w.Body.String(), "private") {
		t.Error("served a file outside the web folder")
	}
}
