package ask

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"unpack/internal/store/questions"
)

// What is allowed in one day, Singapore time (SPEC §4.8).
const (
	perVisitor    = 10
	perAddress    = 50
	budgetNanoUSD = 2_000_000_000
)

// Visitor is who asks: a random id from a cookie, and a hash of the network address.
type Visitor struct{ ID, Address string }

// reserve counts a question before the AI is called, at the most it can cost. Call settle with
// the calls made, to record them and correct the count. It reserves the cost of calls tries.
func (s *Service) reserve(ctx context.Context, from Visitor, calls, maxTryNanoUSD int64) (settle func([]questions.Call) error, err error) {
	spend := questions.Limit{Name: "spend", Add: calls * maxTryNanoUSD, Most: budgetNanoUSD}
	visitor := questions.Limit{Name: "visitor", Who: from.ID, Add: 1, Most: perVisitor}
	address := questions.Limit{Name: "address", Who: from.Address, Add: 1, Most: perAddress}
	day, err := s.Store.Take(ctx, spend, visitor, address)
	if limit := (questions.LimitError{}); errors.As(err, &limit) {
		slog.InfoContext(ctx, "daily limit reached", "limit", limit.Name)
		return nil, ErrLimit
	}
	if err != nil {
		return nil, err
	}
	return func(made []questions.Call) error {
		// Also when the visitor has left: the money is spent.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		var errs []error
		for _, c := range made {
			errs = append(errs, s.Store.Record(ctx, c))
			spend.Add -= c.CostNanoUSD
			if c.Unknown {
				spend.Add -= maxTryNanoUSD
			}
		}
		errs = append(errs, s.Store.GiveBack(ctx, day, spend))
		if spend.Add == calls*maxTryNanoUSD { // it cost nothing, so it does not count
			errs = append(errs, s.Store.GiveBack(ctx, day, visitor), s.Store.GiveBack(ctx, day, address))
		}
		return errors.Join(errs...)
	}, nil
}
