package guardrail

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/more-than-code/product-kit/server/httpx"
	"github.com/more-than-code/product-kit/server/ratelimit"
	"github.com/more-than-code/product-kit/server/usage"
)

// Codes of a Refused. The web package's chat entry has words for each, by the
// code or by the status.
const (
	// CodeEmpty: the message has no text.
	CodeEmpty = "message_empty"
	// CodeTooLong: the message is over Rules.MaxMessageChars.
	CodeTooLong = "message_too_long"
	// CodeBusy: a reply to this person is still running.
	CodeBusy = "chat_busy"
	// CodeFull: Rules.MaxRunning replies are running; try again in a moment.
	CodeFull = "chat_full"
	// CodeMessages: the person's messages are used up.
	CodeMessages = "chat_limit"
	// CodeSpend: a spend cap is reached.
	CodeSpend = "chat_resting"
)

// Refused is Run's error for a message that a limit held back. No model was
// called and nothing was sent.
type Refused struct {
	Code string
	// ResetsAt is when to try again, or zero when no time is known.
	ResetsAt time.Time
}

func (r *Refused) Error() string { return "guardrail: refused: " + r.Code }

// Status is the refusal's HTTP status.
func (r *Refused) Status() int {
	switch r.Code {
	case CodeEmpty:
		return http.StatusBadRequest
	case CodeTooLong:
		return http.StatusRequestEntityTooLarge
	case CodeBusy:
		return http.StatusConflict
	}
	return http.StatusTooManyRequests
}

// Write answers the request in the kit's shape (docs/api-answers.md):
// {"error": code, "resetsAt": time}, with Retry-After. A product with another
// shape writes Code and ResetsAt its own way.
func (r *Refused) Write(w http.ResponseWriter, now time.Time) {
	var fields map[string]any
	if !r.ResetsAt.IsZero() {
		w.Header().Set("Retry-After", ratelimit.RetryAfter(r.ResetsAt.Sub(now)))
		fields = map[string]any{"resetsAt": r.ResetsAt.UTC().Format(time.RFC3339)}
	}
	httpx.WriteError(w, r.Status(), r.Code, fields)
}

// Limits are the limits of a chat that can change while the server runs, such as
// from a settings page. Each means what the field of the same name in Rules or
// Spend does; every other rule stays as New got it.
type Limits struct {
	Day            int64
	KeepForTrusted int64
	PersonDay      int64
	Person30Days   int64
	MessagesPerDay int
	MaxRunning     int
}

func (r Rules) limits() Limits {
	return Limits{
		Day: r.Spend.Day, KeepForTrusted: r.Spend.KeepForTrusted, PersonDay: r.Spend.PersonDay, Person30Days: r.Spend.Person30Days,
		MessagesPerDay: r.MessagesPerDay, MaxRunning: r.MaxRunning,
	}
}

// Limits are the limits in use now: those of the Rules until SetLimits changes them.
func (g *Guard) Limits() Limits { return *g.limits.Load() }

// SetLimits replaces all the limits, from the next message on. Start from
// Limits and change its fields: a field left out is 0, which is no limit for
// Person30Days and MessagesPerDay, and nothing kept for KeepForTrusted. A reply that is
// running finishes under the ones it started with. What was spent and counted
// stays, so an amount or a count that is already used up refuses the next
// message. Messages sent while MessagesPerDay was 0 were not counted.
//
// Limits that New would refuse are an error, and the old ones stay in use.
// Like the Rules they are this process's: tell each one.
func (g *Guard) SetLimits(l Limits) error {
	r := g.rules
	r.Spend.Day, r.Spend.KeepForTrusted, r.Spend.PersonDay, r.Spend.Person30Days = l.Day, l.KeepForTrusted, l.PersonDay, l.Person30Days
	r.MessagesPerDay, r.MaxRunning = l.MessagesPerDay, l.MaxRunning
	if err := r.check(g.spend.shared != nil); err != nil {
		return err
	}
	g.limits.Store(&l)
	return nil
}

// fullWait is when a person who found the chat full may try again.
const fullWait = 10 * time.Second

// running holds the replies that run now, in this process.
type running struct {
	mu     sync.Mutex
	people map[string]bool
}

func (r *running) take(person string, most int, now func() time.Time) (release func(), err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.people[person] {
		return nil, &Refused{Code: CodeBusy}
	}
	if len(r.people) >= most {
		return nil, &Refused{Code: CodeFull, ResetsAt: now().Add(fullWait)}
	}
	r.people[person] = true
	return func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		delete(r.people, person)
	}, nil
}

// takeMessage counts the message, first in its conversation, then in the day.
func (g *Guard) takeMessage(ctx context.Context, t Turn, perDay int) error {
	now := g.now()
	g.prune.run(ctx, g.counts, now)
	if most := g.rules.MessagesPerConversation; most > 0 {
		if t.Conversation == "" || t.Started.IsZero() || t.Started.After(now.Add(time.Minute)) {
			return errors.New("guardrail: MessagesPerConversation needs the turn's Conversation and when it Started")
		}
		// The count is kept for a day, so an older conversation would start again at zero.
		if now.Sub(t.Started) >= ratelimit.PruneAfter {
			return &Refused{Code: CodeMessages}
		}
		ok, err := g.counts.Take(ctx, g.bucket("conversation", t.Conversation), t.Started.UTC().Truncate(time.Second), most)
		if err != nil {
			return err
		}
		if !ok {
			return &Refused{Code: CodeMessages}
		}
	}
	if perDay > 0 {
		day := usage.Day(now)
		ok, err := g.counts.Take(ctx, g.bucket("day", t.Person), day.From, perDay)
		if err != nil {
			return err
		}
		if !ok {
			return &Refused{Code: CodeMessages, ResetsAt: day.ResetsAt}
		}
	}
	return nil
}

// bucket never holds the id itself: a visitor's session id is a credential.
func (g *Guard) bucket(kind, id string) string {
	sum := sha256.Sum256([]byte(id))
	return "chat-" + g.rules.Name + "-" + kind + ":" + hex.EncodeToString(sum[:16])
}

// pruner lets the store drop old counts, at most once a minute.
type pruner struct {
	mu   sync.Mutex
	last time.Time
}

func (p *pruner) run(ctx context.Context, s ratelimit.Store, now time.Time) {
	p.mu.Lock()
	due := now.Sub(p.last) >= time.Minute
	if due {
		p.last = now
	}
	p.mu.Unlock()
	if due {
		_ = s.Prune(ctx, now.Add(-ratelimit.PruneAfter)) // It never fails the message that triggered it.
	}
}
