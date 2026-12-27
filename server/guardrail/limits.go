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

// fullWait is when a person who found the chat full may try again.
const fullWait = 10 * time.Second

// running holds the replies that run now, in this process.
type running struct {
	mu     sync.Mutex
	max    int
	people map[string]bool
}

func (r *running) take(person string, now func() time.Time) (release func(), err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.people[person] {
		return nil, &Refused{Code: CodeBusy}
	}
	if len(r.people) >= r.max {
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
func (g *Guard) takeMessage(ctx context.Context, t Turn) error {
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
	if most := g.rules.MessagesPerDay; most > 0 {
		day := usage.Day(now)
		ok, err := g.counts.Take(ctx, g.bucket("day", t.Person), day.From, most)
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
