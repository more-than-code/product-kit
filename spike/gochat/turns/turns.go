// Package turns keeps the chat turns running in this process, so the user's
// Stop can end one. A port of Briefed's src/lib/chat-turns.ts: a turn keeps
// running when its client goes away; Stop ends it. Turns are keyed by user
// and a client-made turn id, so a stop only reaches the requester's own turn.
// In memory: a stop that lands on another instance does nothing.
package turns

import (
	"context"
	"regexp"
	"strings"
	"sync"
	"time"
)

// EarlyStop is how long a stop for a turn that has not started is remembered.
const EarlyStop = 60 * time.Second

var turnID = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// IsTurnID reports whether s is a UUID, the form clients name turns with.
func IsTurnID(s string) bool { return turnID.MatchString(s) }

// Registry is the small interface a shared (Postgres) version would also meet.
type Registry interface {
	// Start registers a turn and returns a context that Stop cancels with cause.
	Start(parent context.Context, user, turn string) (context.Context, context.CancelCauseFunc)
	// Stop stops the user's turn; false when it is not running here.
	Stop(user, turn string, cause error) bool
	// Finish forgets a turn.
	Finish(user, turn string)
}

// Memory is the in-process Registry.
type Memory struct {
	mu      sync.Mutex
	running map[string]context.CancelCauseFunc
	early   map[string]early
	now     func() time.Time
}

func NewMemory() *Memory {
	return &Memory{running: map[string]context.CancelCauseFunc{}, early: map[string]early{}, now: time.Now}
}

func key(user, turn string) string { return user + ":" + strings.ToLower(turn) }

func (m *Memory) Start(parent context.Context, user, turn string) (context.Context, context.CancelCauseFunc) {
	ctx, cancel := context.WithCancelCause(parent)
	k := key(user, turn)
	m.mu.Lock()
	defer m.mu.Unlock()
	if e, ok := m.early[k]; ok {
		delete(m.early, k)
		if e.until.After(m.now()) {
			cancel(e.cause)
		}
	}
	m.running[k] = cancel
	return ctx, cancel
}

type early struct {
	until time.Time
	cause error
}

func (m *Memory) Stop(user, turn string, cause error) bool {
	k := key(user, turn)
	m.mu.Lock()
	defer m.mu.Unlock()
	if cancel, ok := m.running[k]; ok {
		cancel(cause)
		return true
	}
	now := m.now()
	for s, e := range m.early {
		if !e.until.After(now) {
			delete(m.early, s)
		}
	}
	m.early[k] = early{until: now.Add(EarlyStop), cause: cause}
	return false
}

func (m *Memory) Finish(user, turn string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.running, key(user, turn))
}
