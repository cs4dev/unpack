// Package api serves the JSON API under /api and the web app everywhere else.
package api

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"unpack/internal/metrics"
)

// Pinger reports whether the database can be reached.
type Pinger interface{ Ping(context.Context) error }

// New returns the handler for the whole site. data is the sample data, read only. The secret signs the visitor cookie.
// The door is shut for everything under /api but the health check and the password itself.
func New(db Pinger, data metrics.Querier, asker Asker, door *Door, secret, webDir, version string) http.Handler {
	site, mux := http.NewServeMux(), http.NewServeMux()
	site.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		status, database := http.StatusOK, "ok"
		if err := db.Ping(ctx); err != nil {
			slog.ErrorContext(ctx, "database unreachable", "error", err)
			status, database = http.StatusServiceUnavailable, "unreachable"
		}
		reply(w, status, map[string]string{"database": database, "version": version})
	})
	mux.HandleFunc("GET /api/metrics", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, http.StatusOK, map[string]any{"metrics": metrics.All()})
	})
	mux.HandleFunc("GET /api/metrics/{id}", func(w http.ResponseWriter, r *http.Request) {
		d, ok := metrics.Get(metrics.ID(r.PathValue("id")))
		if !ok || d.Services == nil { // the parts of net GMV are not metrics of their own
			reply(w, http.StatusNotFound, map[string]string{"error": "no such metric"})
			return
		}
		reply(w, http.StatusOK, struct {
			metrics.Definition
			Code string `json:"code"`
		}{d, d.Code()})
	})
	who := visitors{[]byte(secret)}
	addQuestions(mux, asker, who)
	mux.HandleFunc("GET /api/usage", func(w http.ResponseWriter, r *http.Request) {
		usage, err := asker.Usage(r.Context())
		if err != nil {
			status, body := failure(r, err)
			reply(w, status, body)
			return
		}
		reply(w, http.StatusOK, usage)
	})
	addEvals(mux)
	addMap(mux, data)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, http.StatusNotFound, map[string]string{"error": "not found"})
	})
	door.addSession(site, func(w http.ResponseWriter, r *http.Request) { asker.Visit(r.Context(), who.enter(w, r)) })
	site.Handle("/api/", door.guard(mux))
	site.Handle("/", web(webDir))
	return site
}

// web serves built files. Any other path gets index.html, and the app shows its page or "not found".
func web(dir string) http.Handler {
	files := http.FileServer(http.Dir(dir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Clean against "/" first, so the path cannot climb out of dir.
		path := filepath.Join(dir, filepath.Clean("/"+r.URL.Path))
		if info, err := os.Stat(path); err != nil || info.IsDir() {
			http.ServeFile(w, r, filepath.Join(dir, "index.html"))
			return
		}
		files.ServeHTTP(w, r)
	})
}

func reply(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		slog.Error("write reply", "error", err)
	}
}
