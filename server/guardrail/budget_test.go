package guardrail

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/agent"
	"github.com/more-than-code/product-kit/server/ratelimit"
	"github.com/more-than-code/product-kit/server/uistream"
	"github.com/more-than-code/product-kit/server/usage"
)

func budget(t *testing.T, day int64) *Budget {
	t.Helper()
	b, err := NewBudget(day)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// sharing is a visitors' chat with no message count and no cap but b, in a
// store of its own.
func sharing(t *testing.T, name string, b *Budget, steps ...script) *world {
	r := visitors()
	r.Name, r.MessagesPerConversation, r.Spend.Day = name, 0, 0
	return newWorldOn(t, r, b, steps...)
}

func today(t *testing.T, b *Budget) BudgetDay {
	t.Helper()
	d, err := b.Today(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestChatsShareABudget(t *testing.T) {
	b := budget(t, 1000)
	one, two := sharing(t, "one", b), sharing(t, "two", b)
	one.spent("x", "one", 500, noon)
	two.spent("x", "two", 380, noon)
	two.spent("x", "elsewhere", 900, noon)              // not a chat of this budget
	one.spent("x", "one", 900, noon.Add(-13*time.Hour)) // yesterday
	one.run(one.turn("Hi"))                             // 10 and 1 for the topic check
	if got, want := today(t, b), (BudgetDay{Amount: 1000, Spent: 891, Least: 100, ResetsAt: noon.Add(12 * time.Hour)}); got != want {
		t.Errorf("today %+v, want %+v", got, want)
	}
	two.run(two.turn("Hi"))
	for _, w := range []*world{one, two} {
		if r := w.refused(w.turn("Hi"), CodeSpend); !r.ResetsAt.Equal(noon.Add(12 * time.Hour)) {
			t.Errorf("resets %v", r.ResetsAt)
		}
	}
	one.now, two.now = noon.Add(12*time.Hour), noon.Add(12*time.Hour)
	two.run(two.turn("Hi"))
	if got := today(t, b); got.Spent != 11 {
		t.Errorf("the next day starts with %d", got.Spent)
	}
}

func TestARunningCallHoldsItsCostInTheOtherChat(t *testing.T) {
	b := budget(t, 150)
	in, leave := make(chan bool), make(chan bool)
	one := sharing(t, "one", b, func(context.Context, agent.Request, *uistream.Writer) (agent.Step, error) {
		in <- true
		<-leave
		return agent.Step{Finish: uistream.FinishStop, Model: "m", Usage: agent.Usage{OutputTokens: 10}}, nil
	})
	two := sharing(t, "two", b)
	done := make(chan error, 1)
	go func() {
		_, err := one.g.Run(context.Background(), one.turn("Hi"))
		done <- err
	}()
	select {
	case <-in:
	case err := <-done:
		t.Fatalf("the first chat did not answer: %v", err)
	}
	two.refused(two.turn("Hi"), CodeSpend)
	close(leave)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	two.run(two.turn("Hi"))
	if b.held != 0 {
		t.Errorf("%d is held with nothing running", b.held)
	}
}

func TestTheAmountChangesWhileTheServerRuns(t *testing.T) {
	b := budget(t, 0)
	w := sharing(t, "one", b)
	if !strings.Contains(w.log.String(), "too small") {
		t.Error("a budget that lets no chat answer is not logged")
	}
	if r := w.refused(w.turn("Hi"), CodeSpend); !r.ResetsAt.IsZero() {
		t.Error("a chat that waiting does not bring back says when it is back")
	}
	for day, want := range map[int64]error{-1: errBudgetNegative, 99: ErrBudgetTooSmall} {
		if err := b.Set(day); !errors.Is(err, want) {
			t.Errorf("Set(%d): %v", day, err)
		}
	}
	if err := b.Set(200); err != nil {
		t.Fatal(err)
	}
	w.run(w.turn("Hi"))
	w.model.steps = []script{nil, func(context.Context, agent.Request, *uistream.Writer) (agent.Step, error) {
		if err := b.Set(100); err != nil {
			t.Error(err)
		}
		return calls(1, "logs")(nil, agent.Request{}, nil)
	}, says("never", 1)}
	turn := w.turn("Hi")
	turn.Tools = []agent.Tool{tool("logs", "ok", nil)}
	if out := w.run(turn); w.model.calls != 2 || out.Finish != uistream.FinishLength {
		t.Errorf("%d calls, %+v", w.model.calls, out.Outcome) // one reply before, and one call of this
	}
	if _, err := NewBudget(-1); err == nil {
		t.Error("a budget under 0")
	}
}

func TestAChatsOwnCapHoldsBesideTheSharedOne(t *testing.T) {
	r := visitors()
	r.Spend.Day = 200
	b := budget(t, 1000)
	w := newWorldOn(t, r, b)
	w.spent("x", "demo", 101, noon)
	w.refused(w.turn("Hi"), CodeSpend)
	if b.held != 0 {
		t.Errorf("%d is held after a refusal", b.held)
	}
}

// unread is a store that is down for reading.
type unread struct{ usage.Store }

func (unread) GroupSpentSince(context.Context, string, time.Time) (int64, error) {
	return 0, errors.New("down")
}

func TestABudgetThatCannotBeReadOrStoredStillHolds(t *testing.T) {
	b := budget(t, 1000)
	one, two := sharing(t, "one", b), sharing(t, "two", b)
	one.g.spend.meter.Store = failing{one.store}
	one.run(one.turn("Hi"))
	if got := today(t, b).Spent; got != 11 {
		t.Errorf("%d of a cost that was not stored counts, want 11", got)
	}
	one.g.spend.meter.Store = unread{one.store}
	for _, w := range []*world{one, two} {
		before := w.model.calls
		var limit *Refused
		if _, err := w.g.Run(context.Background(), w.turn("Hi")); err == nil || errors.As(err, &limit) || w.model.calls != before {
			t.Errorf("err %v, %d calls", err, w.model.calls-before)
		}
	}
	if _, err := b.Today(context.Background()); err == nil {
		t.Error("Today of a store that is down has no error")
	}
	if b.held != 0 {
		t.Errorf("%d is held after a failed read", b.held)
	}
}

func TestNewWithABudget(t *testing.T) {
	b := budget(t, 1000)
	w := sharing(t, "one", b)
	config := func(change func(*Rules)) Config {
		r := visitors()
		r.Name, r.Spend.Day = "two", 0
		change(&r)
		return Config{Rules: r, Counts: ratelimit.NewMemStore(0), Meter: w.g.spend.meter, Budget: b, Ask: w.g.ask}
	}
	for name, change := range map[string]func(*Rules){
		"the name":       func(r *Rules) { r.Name = "one" },
		"KeepForTrusted": func(r *Rules) { r.Spend.KeepForTrusted = 10 },
		"Spend.Day":      func(r *Rules) { r.Spend.Day = 50 },
	} {
		if _, err := New(config(change)); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if len(b.chats) != 1 {
		t.Errorf("%d chats joined", len(b.chats))
	}
	none := config(func(*Rules) {})
	none.Budget = nil
	if _, err := New(none); err == nil {
		t.Error("a chat with neither a day's cap nor a budget")
	}
}

func TestNoMessageCountIsNoLimit(t *testing.T) {
	r := visitors()
	r.MessagesPerConversation, r.Spend.Day = 0, 100_000
	w := newWorld(t, r)
	turn := w.turn("Hi")
	turn.Conversation, turn.Started = "", time.Time{}
	for range 30 {
		w.run(turn)
	}
}
