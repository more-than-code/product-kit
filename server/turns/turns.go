// Package turns lets a user stop their own chat turn, on whichever instance
// runs it.
//
// A client names each turn with a UUID it makes and sends with the turn, and
// sends Stop for that id (for example POST /api/chat/turns/{id}/stop). A
// client that goes away is not a stop: the turn runs on and is stored.
// Turns are keyed by user and id, so a stop only reaches the requester's own
// turn. A turn id is used once: a flag stays recorded after its turn ends.
//
// Stop cancels the turn at once when it runs in this process, and always
// records a flag in the product's Store. A running turn asks the Store once a
// second and cancels itself when the flag is set, so a stop that lands on
// another instance takes about a second, and a stop that arrives before its
// turn starts is found by the turn's first check.
//
// The product owns the Store, the route and its answer. A Postgres table for
// the flag could be:
//
//	create table chat_turn_stops (
//	    user_id    text        not null,
//	    turn_id    uuid        not null,
//	    stopped_at timestamptz not null default now(),
//	    primary key (user_id, turn_id)
//	);
//
// with RecordStop an insert ... on conflict do nothing, Stopped a select of
// that key, and rows older than a day deleted by the product's cleanup.
package turns

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"sync"
	"time"
)

// ErrStopped is the cause of a stopped turn's context (context.Cause).
var ErrStopped = errors.New("stopped by the user")

// ErrBadTurnID is Stop's answer to an id that is not a UUID.
var ErrBadTurnID = errors.New("turn id is not a UUID")

// DefaultInterval is how often a running turn asks the Store.
const DefaultInterval = time.Second

var turnID = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// IsTurnID reports whether s is a UUID, the form clients name turns with.
// Check it before using a client's id.
func IsTurnID(s string) bool { return turnID.MatchString(s) }

// Store keeps the stop flags, shared by every instance. Turn ids reach it in
// lower case.
type Store interface {
	// RecordStop sets the flag for the user's turn. Setting it twice is not
	// an error.
	RecordStop(ctx context.Context, user, turn string) error
	// Stopped reports whether the flag is set for the user's turn.
	Stopped(ctx context.Context, user, turn string) (bool, error)
}

// Registry tracks the turns running in this process. Its zero value is not
// usable: set Store. A Registry is safe for concurrent use.
type Registry struct {
	// Store holds the shared flags.
	Store Store
	// Interval is how often a running turn asks the Store (DefaultInterval
	// when 0).
	Interval time.Duration
	// OnError, when set, is told of a failed Store call. A failed check is
	// tried again at the next interval.
	OnError func(err error)

	mu      sync.Mutex
	running map[key]*entry
}

type entry struct{ cancel context.CancelCauseFunc }

type key struct{ user, turn string }

func keyOf(user, turn string) key { return key{user, strings.ToLower(turn)} }

// Start registers the user's turn and returns its context, which Stop
// cancels with cause ErrStopped, here or from another instance. parent must
// not be the request's context (use context.WithoutCancel), and turn must
// have passed IsTurnID. Call done when the turn has ended: it stops the
// checks and forgets the turn.
func (r *Registry) Start(parent context.Context, user, turn string) (ctx context.Context, done func()) {
	if r.Store == nil {
		panic("turns: Registry.Store is nil")
	}
	ctx, cancel := context.WithCancelCause(parent)
	k := keyOf(user, turn)
	e := &entry{cancel: cancel}
	r.mu.Lock()
	if r.running == nil {
		r.running = map[key]*entry{}
	}
	r.running[k] = e
	r.mu.Unlock()

	interval := r.Interval
	if interval <= 0 {
		interval = DefaultInterval
	}
	finished := make(chan struct{})
	go r.watch(ctx, k, interval, cancel, finished)
	var once sync.Once
	return ctx, func() {
		once.Do(func() {
			r.mu.Lock()
			if r.running[k] == e {
				delete(r.running, k)
			}
			r.mu.Unlock()
			close(finished)
			cancel(nil)
		})
	}
}

// watch asks the Store at once, then every interval, until the turn ends.
// Each check may take one interval, so a hung query is reported and tried
// again instead of ending the checks.
func (r *Registry) watch(ctx context.Context, k key, interval time.Duration, cancel context.CancelCauseFunc, finished <-chan struct{}) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		check, end := context.WithTimeout(ctx, interval)
		stopped, err := r.Store.Stopped(check, k.user, k.turn)
		end()
		if err != nil && ctx.Err() == nil && r.OnError != nil {
			r.OnError(err)
		}
		if stopped {
			cancel(ErrStopped)
			return
		}
		select {
		case <-finished:
			return
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Stop stops the user's turn. It cancels the turn at once when it runs in
// this process (here is true), and always records the flag, so a turn on
// another instance, or one not started yet, stops too. A turn that already
// ended is not affected. An id that is not a UUID is refused with
// ErrBadTurnID. Otherwise err is the Store's; the turn is cancelled here even
// when recording fails.
func (r *Registry) Stop(ctx context.Context, user, turn string) (here bool, err error) {
	if !IsTurnID(turn) {
		return false, ErrBadTurnID
	}
	k := keyOf(user, turn)
	r.mu.Lock()
	e, here := r.running[k]
	r.mu.Unlock()
	if here {
		e.cancel(ErrStopped)
	}
	return here, r.Store.RecordStop(ctx, k.user, k.turn)
}

// MemoryStore is a Store in this process, for tests and a single-instance
// local run. It forgets a flag after an hour, longer than any turn.
type MemoryStore struct {
	mu    sync.Mutex
	flags map[key]time.Time
	now   func() time.Time
}

// memoryTTL is how long a MemoryStore keeps a flag.
const memoryTTL = time.Hour

// NewMemoryStore returns an empty MemoryStore.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{flags: map[key]time.Time{}, now: time.Now}
}

// RecordStop sets the flag and forgets flags older than an hour.
func (m *MemoryStore) RecordStop(_ context.Context, user, turn string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.now()
	for k, at := range m.flags {
		if now.Sub(at) > memoryTTL {
			delete(m.flags, k)
		}
	}
	m.flags[keyOf(user, turn)] = now
	return nil
}

// Stopped reports whether the flag is set.
func (m *MemoryStore) Stopped(_ context.Context, user, turn string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	at, ok := m.flags[keyOf(user, turn)]
	return ok && m.now().Sub(at) <= memoryTTL, nil
}
