package ask

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"unpack/internal/plan"
	"unpack/internal/trace"
)

const (
	// MaxComment is how many characters a vote's comment may have (SPEC §5).
	MaxComment = 500
	// kept is how long questions, votes and traces stay (SPEC §6).
	kept = 30 * 24 * time.Hour
)

// ErrComment means the comment is too long.
var ErrComment = errors.New("the comment is too long")

// Vote records whether an answer was right, or the reason found for it, whose id ends in whyMark.
// Nothing else can be voted on.
func (s *Service) Vote(ctx context.Context, from Visitor, id string, yes bool, comment string) error {
	comment = tidy(comment)
	if utf8.RuneCountInString(comment) > MaxComment {
		return ErrComment
	}
	if about, onReason := strings.CutSuffix(id, whyMark); onReason {
		if _, err := s.Reason(ctx, about); err != nil {
			return err
		}
	} else if q, _, err := s.find(ctx, id); err != nil {
		return err
	} else if q.Plan.Kind != plan.Lookup && q.Plan.Kind != plan.Explain {
		return ErrNotFound
	}
	if err := s.Store.Vote(ctx, id, from.ID, yes, comment); err != nil {
		return err
	}
	select {
	case s.Voted <- struct{}{}:
	default: // Housekeep has a vote to look for already
	}
	return nil
}

// Housekeep sends votes to Langfuse, and deletes what is older than 30 days. It looks at the start,
// every hour, and after each vote, until ctx ends. What fails is tried again the next time.
func (s *Service) Housekeep(ctx context.Context, langfuse trace.Langfuse) {
	hour := time.NewTicker(time.Hour)
	defer hour.Stop()
	s.deleteOld(ctx, langfuse, time.Now().Add(-kept))
	for {
		s.sendVotes(ctx, langfuse)
		select {
		case <-ctx.Done():
			return
		case <-s.Voted:
		case now := <-hour.C:
			s.deleteOld(ctx, langfuse, now.Add(-kept))
		}
	}
}

func (s *Service) sendVotes(ctx context.Context, langfuse trace.Langfuse) {
	if langfuse.URL == "" {
		return
	}
	votes, err := s.Store.Unsent(ctx)
	for _, v := range votes {
		if err == nil {
			err = langfuse.Score(ctx, v.ID, v.TraceID, v.Yes, v.Comment)
		}
		if err == nil {
			err = s.Store.Sent(ctx, v)
		}
	}
	if err != nil && ctx.Err() == nil {
		slog.WarnContext(ctx, "votes were not sent", "error", err)
	}
}

func (s *Service) deleteOld(ctx context.Context, langfuse trace.Langfuse, before time.Time) {
	deleted, err := s.Store.DeleteBefore(ctx, before)
	traces := 0
	if langfuse.URL != "" {
		var failed error
		traces, failed = langfuse.DeleteBefore(ctx, before)
		err = errors.Join(err, failed)
	}
	if err != nil && ctx.Err() == nil {
		slog.ErrorContext(ctx, "old questions were not all deleted", "error", err)
	}
	if deleted > 0 || traces > 0 {
		slog.InfoContext(ctx, "deleted after 30 days", "questions_and_votes", deleted, "traces", traces)
	}
}
