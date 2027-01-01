package trace

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

// Langfuse is where the traces are. The zero value has none: nothing is sent or deleted.
type Langfuse struct{ URL, Key string }

// Score puts a vote on a trace. The same id again replaces it.
func (l Langfuse) Score(ctx context.Context, id, trace string, yes bool, comment string) error {
	value := 0
	if yes {
		value = 1
	}
	return l.call(ctx, "POST", "scores", map[string]any{"id": id, "traceId": trace, "name": "right", "dataType": "BOOLEAN", "value": value, "comment": comment}, nil)
}

// DeleteBefore deletes the traces that began before a time, and returns how many. Those the owner
// made public in Langfuse stay, because their links are in use (SPEC §6). Langfuse does it
// in the background, so the same ones can be found and deleted again for a while.
func (l Langfuse) DeleteBefore(ctx context.Context, before time.Time) (int, error) {
	seen := map[string]bool{}
	for cursor := ""; ; {
		ask := url.Values{"toStartTime": {before.UTC().Format(time.RFC3339)}, "fields": {"core,basic"}, "limit": {"1000"}}
		if cursor != "" {
			ask.Set("cursor", cursor)
		}
		var page struct {
			Data []struct {
				TraceID string `json:"traceId"`
				Public  *bool  `json:"public"`
			} `json:"data"`
			Meta struct {
				Cursor string `json:"cursor"`
			} `json:"meta"`
		}
		if err := l.call(ctx, "GET", "v2/observations?"+ask.Encode(), nil, &page); err != nil {
			return 0, err
		}
		var found []string
		for _, o := range page.Data {
			if o.Public == nil { // better to delete nothing than a shared trace
				return 0, errors.New("delete old traces: Langfuse does not say which are public")
			}
			if !*o.Public && !seen[o.TraceID] {
				seen[o.TraceID] = true
				found = append(found, o.TraceID)
			}
		}
		for some := range slices.Chunk(found, 100) {
			if err := l.call(ctx, "DELETE", "traces", map[string]any{"traceIds": some}, nil); err != nil {
				return 0, err
			}
		}
		if cursor = page.Meta.Cursor; cursor == "" {
			return len(seen), nil
		}
	}
}

func (l Langfuse) call(ctx context.Context, method, path string, body, into any) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	raw, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("ask Langfuse: %w", err)
	}
	r, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(l.URL, "/")+"/api/public/"+path, bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("ask Langfuse: %w", err)
	}
	for name, value := range headers(l.Key) {
		r.Header.Set(name, value)
	}
	r.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(r)
	if err != nil {
		return fmt.Errorf("ask Langfuse: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode >= 300 {
		return fmt.Errorf("ask Langfuse: %s %s: %s", method, r.URL.Path, res.Status)
	}
	if into != nil {
		if err := json.NewDecoder(res.Body).Decode(into); err != nil {
			return fmt.Errorf("read Langfuse's reply: %w", err)
		}
	}
	return nil
}

func headers(key string) map[string]string {
	return map[string]string{"Authorization": "Bearer " + key, "langfuse-project-id": Project, "x-langfuse-ingestion-version": "4"}
}
