package guardrail

import (
	"context"
	"encoding/json"
	"sync"
	"testing"

	"github.com/more-than-code/product-kit/server/agent"
	"github.com/more-than-code/product-kit/server/uistream"
)

func (w *world) set(change func(*Limits)) {
	w.t.Helper()
	l := w.g.Limits()
	change(&l)
	if err := w.g.SetLimits(l); err != nil {
		w.t.Fatal(err)
	}
	if w.g.Limits() != l {
		w.t.Errorf("limits %+v, want %+v", w.g.Limits(), l)
	}
}

func TestTheRulesLimitsHoldUntilTheyAreSet(t *testing.T) {
	r := signedIn()
	r.Spend.KeepForTrusted, r.Spend.Person30Days = 300, 600
	want := Limits{Day: 1000, KeepForTrusted: 300, PersonDay: 500, Person30Days: 600, MessagesPerDay: 5, MaxRunning: 3}
	if got := newWorld(t, r).g.Limits(); got != want {
		t.Errorf("limits %+v, want %+v", got, want)
	}
}

// Each amount is lowered under what is spent, and then raised again.
func TestAChangedAmountHoldsTheNextMessageToWhatIsSpent(t *testing.T) {
	for name, c := range map[string]struct {
		person      string
		lower, more func(*Limits)
	}{
		"the day":            {"x", func(l *Limits) { l.Day = 390 }, func(l *Limits) { l.Day = 510 }},
		"kept for trusted":   {"x", func(l *Limits) { l.KeepForTrusted = 700 }, func(l *Limits) { l.KeepForTrusted = 400 }},
		"the person's day":   {"p1", func(l *Limits) { l.PersonDay = 390 }, func(l *Limits) { l.PersonDay = 510 }},
		"the person's month": {"p1", func(l *Limits) { l.Person30Days = 390 }, func(l *Limits) { l.Person30Days = 0 }},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, signedIn())
			w.spent(c.person, "support", 300, noon)
			w.run(w.turn("Hi")) // 10
			w.set(c.lower)
			w.refused(w.turn("Hi"), CodeSpend)
			w.set(c.more)
			w.run(w.turn("Hi"))
		})
	}
}

func TestAChangedMessageCountKeepsWhatWasSent(t *testing.T) {
	w := newWorld(t, signedIn())
	for range 3 {
		w.run(w.turn("Hi"))
	}
	w.set(func(l *Limits) { l.MessagesPerDay = 2 })
	w.refused(w.turn("Hi"), CodeMessages)
	w.set(func(l *Limits) { l.MessagesPerDay = 4 })
	w.run(w.turn("Hi"))
	w.refused(w.turn("Hi"), CodeMessages)
	w.set(func(l *Limits) { l.MessagesPerDay = 0 })
	w.run(w.turn("Hi"))
}

func TestARunningReplyFinishesUnderTheLimitsItStartedWith(t *testing.T) {
	in, leave := make(chan bool), make(chan bool)
	w := newWorld(t, signedIn(), func(context.Context, agent.Request, *uistream.Writer) (agent.Step, error) {
		in <- true
		<-leave
		return calls(200, "logs")(nil, agent.Request{}, nil)
	}, says("Done.", 10))
	first := w.turn("Hi")
	first.Open = uistream.NewRecorder
	first.Tools = []agent.Tool{{Name: "logs", Run: func(context.Context, json.RawMessage) (any, error) { return "ok", nil }}}
	var out Outcome
	var err error
	var done sync.WaitGroup
	done.Go(func() { out, err = w.g.Run(context.Background(), first) })
	<-in
	w.set(func(l *Limits) { l.Day, l.PersonDay, l.MaxRunning = 210, 210, 1 })
	second := w.turn("Hi")
	second.Person = "p2"
	w.refused(second, CodeFull)
	close(leave)
	done.Wait()
	if err != nil || out.End != agent.EndFinish || out.Finish != uistream.FinishStop || w.model.calls != 2 {
		t.Errorf("the running reply: %v, %d calls, %+v", err, w.model.calls, out.Outcome)
	}
	w.refused(second, CodeSpend) // 210 is spent of 210
	w.set(func(l *Limits) { l.Day, l.PersonDay = 1000, 500 })
	w.run(second)
}

func TestSetLimitsRefusesWhatNewWould(t *testing.T) {
	for name, change := range map[string]func(*Limits){
		"nothing set": func(l *Limits) { *l = Limits{} }, "no day": func(l *Limits) { l.Day = 0 },
		"a day under one call": func(l *Limits) { l.Day = 99 }, "all kept": func(l *Limits) { l.KeepForTrusted = 950 },
		"nothing for a person": func(l *Limits) { l.PersonDay = 0 }, "a month under one call": func(l *Limits) { l.Person30Days = 99 },
		"messages under 0": func(l *Limits) { l.MessagesPerDay = -1 }, "no replies": func(l *Limits) { l.MaxRunning = 0 },
	} {
		w := newWorld(t, signedIn())
		before := w.g.Limits()
		l := before
		change(&l)
		if err := w.g.SetLimits(l); err == nil {
			t.Errorf("%s: no error", name)
		}
		if got := w.g.Limits(); got != before {
			t.Errorf("%s: the limits are now %+v", name, got)
		}
	}
	// Beside a shared budget a chat needs no day of its own, also when one is taken away.
	r := visitors()
	w := newWorldOn(t, r, budget(t, 1000))
	w.spent("x", "demo", 400, noon)
	w.set(func(l *Limits) { l.Day = 400 })
	w.refused(w.turn("Hi"), CodeSpend)
	w.set(func(l *Limits) { l.Day = 0 })
	w.run(w.turn("Hi"))
}

func TestLimitsChangeWhileMessagesArrive(t *testing.T) {
	w := newWorld(t, signedIn())
	w.set(func(l *Limits) { l.MessagesPerDay = 0 })
	var done sync.WaitGroup
	done.Go(func() {
		for i := range 200 {
			w.set(func(l *Limits) { l.Day = int64(1000 + i) })
		}
	})
	for range 20 {
		w.run(w.turn("Hi"))
	}
	done.Wait()
}
