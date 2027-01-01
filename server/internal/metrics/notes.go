package metrics

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Note is something people wrote about a district or its sellers.
type Note struct {
	ID       int
	At       time.Time
	Source   string // incident_log, operations_log or seller
	District string
	Sellers  []string // those it names
	Title    string
	Body     string
}

// NoteSearch finds notes that name one of the sellers or, with Nearby, any note from their
// districts. From and To are Singapore days, both included. With Words a note needs one of them.
type NoteSearch struct {
	Sellers  []string
	Nearby   bool
	From, To string
	Words    string
}

// Notes returns at most limit notes, best match first, then oldest first, and whether there are more.
func Notes(ctx context.Context, db Querier, s NoteSearch, limit int) (found []Note, more bool, err error) {
	rows, err := db.Query(ctx, `SELECT id, written_at, source, district, sellers, title, body
FROM notes, websearch_to_tsquery('english', $5) wanted
WHERE CASE WHEN $2 THEN district IN (SELECT district FROM sellers WHERE name = ANY($1::text[])) ELSE sellers && $1::text[] END
  AND written_at >= ($3 || ' 00:00+08')::timestamptz
  AND written_at < ($4 || ' 00:00+08')::timestamptz + interval '1 day'
  AND ($5 = '' OR words @@ wanted)
ORDER BY ts_rank(words, wanted) DESC, written_at, id
LIMIT $6`, s.Sellers, s.Nearby, s.From, s.To, strings.Join(strings.Fields(s.Words), " or "), limit+1)
	if err != nil {
		return nil, false, fmt.Errorf("search notes: %w", err)
	}
	found, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Note])
	if err != nil {
		return nil, false, fmt.Errorf("search notes: %w", err)
	}
	if len(found) > limit {
		return found[:limit], true, nil
	}
	return found, false, nil
}
