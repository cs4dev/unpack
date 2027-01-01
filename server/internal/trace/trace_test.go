package trace

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/trace/noop"
)

// Traces never keep anyone waiting, whatever Langfuse does.
func TestOpen(t *testing.T) {
	t.Cleanup(func() { otel.SetTracerProvider(noop.NewTracerProvider()) })
	leave := make(chan struct{})
	var path, key, project string
	up := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		path, key, project = r.URL.Path, r.Header.Get("Authorization"), r.Header.Get("langfuse-project-id")
	}))
	defer up.Close()
	slow := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-leave }))
	defer slow.Close()
	defer close(leave)
	gone := httptest.NewServer(nil)
	gone.Close()

	for _, c := range []struct {
		name, url string
		spans     int
	}{{"off", "", 10}, {"running", up.URL + "/", 10}, {"stopped", gone.URL, 5000}, {"slow", slow.URL, 5000}} {
		stop, err := Open(context.Background(), c.url, "secret", "v1")
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		start := time.Now()
		for range c.spans {
			_, span := Start(context.Background(), Work, "work", "in")
			span.End("out", Normal, "")
		}
		if took := time.Since(start); took > 500*time.Millisecond {
			t.Errorf("%s: %d spans took %v", c.name, c.spans, took)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
		_ = stop(ctx)
		cancel()
		if took := time.Since(start); took > 2*time.Second {
			t.Errorf("%s: stopped after %v", c.name, took)
		}
	}
	if path != "/api/public/otel/v1/traces" || key != "Bearer secret" || project != Project {
		t.Errorf("sent to %q with %q for %q", path, key, project)
	}
}
