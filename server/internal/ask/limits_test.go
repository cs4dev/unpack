package ask

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"unpack/internal/store/questions"
)

func TestLimits(t *testing.T) {
	ctx := context.Background()
	s, owner, _ := service(t, nil)
	refusal := aiReply{text: `{"kind":"refuse","reason":"off_topic"}`}
	const refusalCost = 1800*inputNanoUSD + 200*outputNanoUSD
	// replies makes the AI ready for exactly n more calls; one more fails the test.
	replies := func(n int, r aiReply) (made *atomic.Int32) {
		all := make([]aiReply, n)
		for i := range all {
			all[i] = r
		}
		s.Planner, made, _ = standIn(t, all...)
		s.Planner.tryTime = 5 * time.Second
		return made
	}
	count := func(name, who string) (n int64) {
		t.Helper()
		if err := owner.QueryRow(ctx, "SELECT coalesce(sum(amount), 0) FROM ask_test_app.daily_counts WHERE name = $1 AND who = $2", name, who).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	do := func(sql string) {
		t.Helper()
		if _, err := owner.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	// together asks n questions at the same time and counts the answers and the refusals by limit.
	together := func(n int, from func(int) Visitor) (answered, stopped int32) {
		var wg sync.WaitGroup
		var ok, limited atomic.Int32
		for i := range n {
			wg.Go(func() {
				switch _, err := s.Ask(ctx, from(i), "hello", "", nil); {
				case err == nil:
					ok.Add(1)
				case errors.Is(err, ErrLimit):
					limited.Add(1)
				default:
					t.Error(err)
				}
			})
		}
		wg.Wait()
		return ok.Load(), limited.Load()
	}

	t.Run("10 for a visitor, also when they arrive together", func(t *testing.T) {
		made := replies(perVisitor, refusal)
		if ok, stopped := together(25, func(int) Visitor { return me }); ok != 10 || stopped != 15 || made.Load() != 10 {
			t.Errorf("%d answered, %d stopped, %d AI calls", ok, stopped, made.Load())
		}
		if got := count("spend", ""); got != 10*refusalCost {
			t.Errorf("spend counts %d, want the real cost %d", got, 10*refusalCost)
		}
	})
	t.Run("at the limit, what needs no AI still works", func(t *testing.T) {
		for _, q := range []string{"Why did food orders drop in Tampines last week?", "What was food GMV in Tampines last week?"} {
			if _, err := s.Ask(ctx, me, q, "", nil); err != nil {
				t.Errorf("%s: %v", q, err)
			}
		}
		if _, err := s.Choose(ctx, "tampines-food-gmv", "net_gmv", nil); err != nil {
			t.Error(err)
		}
		if count("visitor", me.ID) != 10 {
			t.Error("an example was counted")
		}
	})
	t.Run("50 for an address, with a new cookie each time", func(t *testing.T) {
		replies(perAddress-10, refusal)
		if ok, stopped := together(45, func(i int) Visitor { return Visitor{fmt.Sprint("new", i), me.Address} }); ok != 40 || stopped != 5 {
			t.Errorf("%d answered, %d stopped", ok, stopped)
		}
	})
	t.Run("the next day starts at zero", func(t *testing.T) {
		do("UPDATE ask_test_app.daily_counts SET day = day - 1")
		replies(1, refusal)
		if _, err := s.Ask(ctx, me, "hello", "", nil); err != nil {
			t.Fatal(err)
		}
		if count("visitor", me.ID) != 1 || count("visitor", "new1") != 0 {
			t.Error("the day before is still there")
		}
	})
	t.Run("the budget holds when questions arrive together", func(t *testing.T) {
		const room = 3
		do(fmt.Sprintf("UPDATE ask_test_app.daily_counts SET amount = %d WHERE name = 'spend'", int64(budgetNanoUSD-room*tries*maxTryNanoUSD)))
		// Slow enough that all of them are open at once.
		made := replies(room, aiReply{text: refusal.text, wait: 500 * time.Millisecond})
		if ok, stopped := together(12, func(i int) Visitor { return Visitor{fmt.Sprint("b", i), fmt.Sprint("b", i)} }); ok != room || stopped != 12-room || made.Load() != room {
			t.Errorf("%d answered, %d stopped, %d AI calls", ok, stopped, made.Load())
		}
		if count("spend", "") > budgetNanoUSD || count("visitor", "b0")+count("address", "b0") == 1 {
			t.Error("over budget, or counted by half")
		}
	})
	t.Run("only what may cost money counts", func(t *testing.T) {
		do("DELETE FROM ask_test_app.daily_counts")
		for _, c := range []struct {
			name    string
			planner func()
			visitor int64
			spend   int64
		}{
			{"the AI service replies with an error", func() { replies(tries, aiReply{status: 529}) }, 0, 0},
			{"no key", func() { s.Planner = NewPlanner("") }, 0, 0},
			{"no usable plan", func() { replies(tries, aiReply{text: "no"}) }, 1, tries * refusalCost},
			{"no reply in time", func() {
				s.Planner, _, _ = standIn(t, aiReply{wait: time.Second}, aiReply{wait: time.Second})
			}, 2, tries*refusalCost + tries*maxTryNanoUSD},
		} {
			c.planner()
			if _, err := s.Ask(ctx, me, "hello", "", nil); !errors.Is(err, ErrUnavailable) {
				t.Errorf("%s: %v", c.name, err)
			}
			if v, a, spend := count("visitor", me.ID), count("address", me.Address), count("spend", ""); v != c.visitor || a != c.visitor || spend != c.spend {
				t.Errorf("%s: counted %d, %d and %d, want %d and %d", c.name, v, a, spend, c.visitor, c.spend)
			}
		}
	})
	t.Run("a reset in the middle of a question", func(t *testing.T) {
		do("DELETE FROM ask_test_app.daily_counts")
		spend := questions.Limit{Name: "spend", Add: 5, Most: 10}
		day, err := s.Store.Take(ctx, spend)
		if err != nil {
			t.Fatal(err)
		}
		do("DELETE FROM ask_test_app.daily_counts")
		if err := s.Store.GiveBack(ctx, day, spend); err != nil || count("spend", "") != 0 {
			t.Errorf("got %d, %v", count("spend", ""), err)
		}
	})
	t.Run("without counts the AI is not called", func(t *testing.T) {
		do("DROP TABLE ask_test_app.daily_counts")
		made := replies(1, refusal)
		if _, err := s.Ask(ctx, me, "hello", "", nil); err == nil || errors.Is(err, ErrLimit) || made.Load() != 0 {
			t.Errorf("got %v after %d calls", err, made.Load())
		}
	})
}
