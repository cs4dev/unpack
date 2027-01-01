package api

import (
	"log/slog"
	"net/http"
	"slices"

	"unpack/internal/evals"
)

// addEvals serves the last test run. The list leaves out the details of each question.
func addEvals(mux *http.ServeMux) {
	run, err := evals.Latest()
	if err != nil {
		slog.Error("read the test results", "error", err)
	}
	none := map[string]string{"error": "not found"}
	mux.HandleFunc("GET /api/evals/latest", func(w http.ResponseWriter, _ *http.Request) {
		if run == nil {
			reply(w, http.StatusNotFound, none)
			return
		}
		list := *run
		list.Cases = slices.Clone(run.Cases)
		for i := range list.Cases {
			list.Cases[i].Rows = nil
		}
		reply(w, http.StatusOK, list)
	})
	mux.HandleFunc("GET /api/evals/latest/{case}", func(w http.ResponseWriter, r *http.Request) {
		if run != nil {
			for _, c := range run.Cases {
				if c.ID == r.PathValue("case") {
					reply(w, http.StatusOK, c)
					return
				}
			}
		}
		reply(w, http.StatusNotFound, none)
	})
}
