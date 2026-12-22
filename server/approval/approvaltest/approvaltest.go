// Package approvaltest has an in-memory approval.Store for tests and Run, the
// contract every product's Store must pass.
package approvaltest

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/approval"
	"github.com/more-than-code/product-kit/server/token"
)

// Harness is how the suite reaches the product's store and database.
type Harness[Tx any] struct {
	// New returns an empty store.
	New func(t *testing.T) approval.Store[Tx]
	// Write writes a marker through tx; Has reports whether a marker is committed. They prove that
	// the change and its status share a transaction. Every marker is different.
	Write func(ctx context.Context, tx Tx, marker string) error
	Has   func(ctx context.Context, marker string) (bool, error)
	// UserID returns a user that exists in the store's database (for foreign keys), a different one
	// on each call.
	UserID func(t *testing.T) string
	// Requester returns a requester whose ids fit the product's columns and foreign keys, with a
	// different ClientID on each call. Optional: nil makes up ids that are plain text.
	Requester func(t *testing.T) approval.Requester
}

const (
	life    = 7 * 24 * time.Hour
	plenty  = 50               // a maxOpen no case reaches
	timeout = 30 * time.Second // for a case that would hang on a lock
)

var (
	// base has whole microseconds, as Postgres keeps time.
	base     = time.Date(2026, 1, 2, 3, 4, 5, 678901000, time.UTC)
	errApply = errors.New("approvaltest: fn failed")
)

type suite[Tx any] struct {
	Harness[Tx]
	t     *testing.T
	ctx   context.Context
	store approval.Store[Tx]
}

// Run checks a Store against the rules approval.Store states.
func Run[Tx any](t *testing.T, h Harness[Tx]) {
	if h.Requester == nil {
		h.Requester = func(*testing.T) approval.Requester {
			return approval.Requester{ClientID: token.New("client_"), GrantID: token.New("grant_"), Name: "Claude"}
		}
	}
	run := func(name string, f func(*suite[Tx])) {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), timeout)
			defer cancel()
			f(&suite[Tx]{Harness: h, t: t, ctx: ctx, store: h.New(t)})
		})
	}
	run("round trip", (*suite[Tx]).roundTrip)
	run("a retry is one row", (*suite[Tx]).retry)
	run("a retry after expiry or a decision is a new row", (*suite[Tx]).retryLater)
	run("maxOpen", (*suite[Tx]).maxOpen)
	run("another user's change", (*suite[Tx]).otherUser)
	run("approve", (*suite[Tx]).approve)
	run("refusal", (*suite[Tx]).refusal)
	run("fn error", (*suite[Tx]).fnError)
	run("fn panic", (*suite[Tx]).fnPanic)
	run("concurrent Decide", (*suite[Tx]).concurrentDecide)
	run("concurrent Hold", (*suite[Tx]).concurrentHold)
	run("concurrent Hold at maxOpen", (*suite[Tx]).concurrentMaxOpen)
	run("List order and limit", (*suite[Tx]).list)
}

func (s *suite[Tx]) roundTrip() {
	who := s.Requester(s.t)
	who.Unverified = true
	want := change(s.UserID(s.t), who, base)
	held := s.hold(want, base)
	s.same("Hold", held, want)
	s.same("Get", s.get(want), want)
	list := s.listed(want.UserID, 10)
	if len(list) != 1 {
		s.t.Fatalf("List has %d changes, want 1", len(list))
	}
	s.same("List", list[0], want)
}

func (s *suite[Tx]) retry() {
	first := change(s.UserID(s.t), s.Requester(s.t), base)
	s.hold(first, base)
	again := first
	again.ID, again.CreatedAt, again.ExpiresAt = token.New(""), base.Add(time.Hour), base.Add(time.Hour+life)
	s.same("a retry", s.hold(again, base.Add(time.Hour)), first)
	if n := len(s.listed(first.UserID, 10)); n != 1 {
		s.t.Fatalf("a retry left %d rows, want 1", n)
	}

	client, tool, user, args := again, again, again, again
	client.Requester = s.Requester(s.t)
	tool.Tool = "delete_note"
	user.UserID = s.UserID(s.t)
	setArgs(&args, `{"id":2}`)
	for name, c := range map[string]approval.Change{"client": client, "tool": tool, "user": user, "arguments": args} {
		c.ID = token.New("")
		if got := s.hold(c, base.Add(time.Hour)); got.ID != c.ID {
			s.t.Errorf("a call with a different %s answered the first change", name)
		}
	}
}

func (s *suite[Tx]) retryLater() {
	first := change(s.UserID(s.t), s.Requester(s.t), base)
	s.hold(first, base)
	next := func(at time.Time) approval.Change {
		c := first
		c.ID, c.CreatedAt, c.ExpiresAt = token.New(""), at, at.Add(life)
		return c
	}
	// ExpiresAt itself is past: a change waits while ExpiresAt is after now.
	afterExpiry := next(first.ExpiresAt)
	if got := s.hold(afterExpiry, first.ExpiresAt); got.ID != afterExpiry.ID {
		s.t.Fatal("a retry at ExpiresAt answered the expired change")
	}
	s.decide(afterExpiry, approval.Decision{Status: approval.Declined, At: first.ExpiresAt.Add(time.Minute)}, "")
	at := first.ExpiresAt.Add(time.Hour)
	afterDecision := next(at)
	if got := s.hold(afterDecision, at); got.ID != afterDecision.ID {
		s.t.Fatal("a retry after a decision answered the decided change")
	}
}

func (s *suite[Tx]) maxOpen() {
	user, who := s.UserID(s.t), s.Requester(s.t)
	make := func(n string, at time.Time) approval.Change {
		c := change(user, who, at)
		setArgs(&c, `{"id":`+n+`}`)
		return c
	}
	one, two := make("1", base), make("2", base.Add(time.Hour))
	for _, c := range []approval.Change{one, two} {
		if _, err := s.store.Hold(s.ctx, c, c.CreatedAt, 2); err != nil {
			s.t.Fatal(err)
		}
	}
	now := base.Add(2 * time.Hour)
	if _, err := s.store.Hold(s.ctx, make("3", now), now, 2); !errors.Is(err, approval.ErrTooMany) {
		s.t.Fatalf("Hold past maxOpen = %v, want ErrTooMany", err)
	}
	if n := len(s.listed(user, 10)); n != 2 {
		s.t.Fatalf("%d rows after ErrTooMany, want 2", n)
	}
	if got, err := s.store.Hold(s.ctx, make("2", now), now, 2); err != nil || got.ID != two.ID {
		s.t.Fatalf("a retry at maxOpen = %v, want the waiting change", err)
	}
	other := change(s.UserID(s.t), who, now)
	if _, err := s.store.Hold(s.ctx, other, now, 2); err != nil {
		s.t.Fatalf("another user's Hold = %v; maxOpen is per user", err)
	}
	// A decided change does not count.
	s.decide(one, approval.Decision{Status: approval.Declined, At: now}, "")
	if _, err := s.store.Hold(s.ctx, make("4", now), now, 2); err != nil {
		s.t.Fatalf("Hold after a decision = %v; decided changes do not count", err)
	}
	// Nor does an expired one: two is past its time, four is not.
	now = two.ExpiresAt
	if _, err := s.store.Hold(s.ctx, make("5", now), now, 2); err != nil {
		s.t.Fatalf("Hold after an expiry = %v; expired changes do not count", err)
	}
}

func (s *suite[Tx]) otherUser() {
	c := change(s.UserID(s.t), s.Requester(s.t), base)
	s.hold(c, base)
	stranger := s.UserID(s.t)
	for name, id := range map[string]string{"another user's id": c.ID, "an unknown id": token.New("")} {
		if got, err := s.store.Get(s.ctx, stranger, id); err != nil || got != nil {
			s.t.Errorf("Get of %s = %v, %v, want nil, nil", name, got, err)
		}
		_, err := s.store.Decide(s.ctx, stranger, id, func(context.Context, Tx, approval.Change) (approval.Decision, error) {
			s.t.Errorf("Decide of %s called fn", name)
			return approval.Decision{}, errApply
		})
		if !errors.Is(err, approval.ErrNotFound) {
			s.t.Errorf("Decide of %s = %v, want ErrNotFound", name, err)
		}
	}
	if n := len(s.listed(stranger, 10)); n != 0 {
		s.t.Errorf("List shows %d of another user's changes", n)
	}
	s.same("the change", s.get(c), c)
}

func (s *suite[Tx]) approve() {
	c := change(s.UserID(s.t), s.Requester(s.t), base)
	s.hold(c, base)
	marker := token.New("")
	s.decide(c, approval.Decision{Status: approval.Approved, Result: json.RawMessage(`{"id":1,"saved":true}`), At: base.Add(time.Minute)}, marker)
	s.committed(marker, true)
}

func (s *suite[Tx]) refusal() {
	c := change(s.UserID(s.t), s.Requester(s.t), base)
	s.hold(c, base)
	marker := token.New("")
	s.decide(c, approval.Decision{Status: approval.Failed, Result: json.RawMessage(`{"error":"stale"}`), At: base.Add(time.Minute), Undo: true}, marker)
	s.committed(marker, false)
}

func (s *suite[Tx]) fnError() {
	c := change(s.UserID(s.t), s.Requester(s.t), base)
	s.hold(c, base)
	marker := token.New("")
	_, err := s.store.Decide(s.ctx, c.UserID, c.ID, func(ctx context.Context, tx Tx, _ approval.Change) (approval.Decision, error) {
		if err := s.Write(ctx, tx, marker); err != nil {
			s.t.Error(err)
		}
		return approval.Decision{Status: approval.Approved, At: base}, errApply
	})
	if !errors.Is(err, errApply) {
		s.t.Errorf("Decide = %v, want fn's error", err)
	}
	s.untouched(c, marker)
}

func (s *suite[Tx]) fnPanic() {
	c := change(s.UserID(s.t), s.Requester(s.t), base)
	s.hold(c, base)
	marker := token.New("")
	func() {
		defer func() {
			if got := recover(); got != errApply {
				s.t.Errorf("recovered %v, want fn's panic", got)
			}
		}()
		_, err := s.store.Decide(s.ctx, c.UserID, c.ID, func(ctx context.Context, tx Tx, _ approval.Change) (approval.Decision, error) {
			if err := s.Write(ctx, tx, marker); err != nil {
				s.t.Error(err)
			}
			panic(errApply)
		})
		s.t.Errorf("Decide returned %v, want fn's panic", err)
	}()
	s.untouched(c, marker)
}

// untouched checks that a Decide that failed saved nothing and let go of the row.
func (s *suite[Tx]) untouched(c approval.Change, marker string) {
	s.t.Helper()
	s.committed(marker, false)
	s.same("the change", s.get(c), c)
	s.decide(c, approval.Decision{Status: approval.Approved, At: base.Add(time.Minute)}, "")
}

func (s *suite[Tx]) concurrentDecide() {
	c := change(s.UserID(s.t), s.Requester(s.t), base)
	s.hold(c, base)
	first, second := token.New(""), token.New("")
	entered, release, seen := make(chan struct{}), make(chan struct{}), make(chan approval.Status, 1)

	var wg sync.WaitGroup
	wg.Go(func() {
		_, err := s.store.Decide(s.ctx, c.UserID, c.ID, func(ctx context.Context, tx Tx, _ approval.Change) (approval.Decision, error) {
			close(entered)
			<-release
			return approval.Decision{Status: approval.Approved, At: base.Add(time.Minute)}, s.Write(ctx, tx, first)
		})
		if err != nil {
			s.t.Errorf("the first Decide = %v", err)
		}
	})
	select {
	case <-entered:
	case <-s.ctx.Done():
		close(release)
		wg.Wait()
		s.t.Fatal("Decide never called fn")
	}
	wg.Go(func() {
		_, err := s.store.Decide(s.ctx, c.UserID, c.ID, func(ctx context.Context, tx Tx, c approval.Change) (approval.Decision, error) {
			seen <- c.Status
			if c.Status != approval.Pending {
				return approval.Decision{}, approval.ErrDecided
			}
			return approval.Decision{Status: approval.Approved, At: base.Add(time.Minute)}, s.Write(ctx, tx, second)
		})
		if !errors.Is(err, approval.ErrDecided) {
			s.t.Errorf("the second Decide = %v, want ErrDecided", err)
		}
	})
	// The second must wait for the first's row lock, not read the row beside it.
	select {
	case status := <-seen:
		s.t.Errorf("the second Decide ran fn beside the first, on a change that is %s", status)
	case <-time.After(200 * time.Millisecond):
	}
	close(release)
	wg.Wait()
	select {
	case status := <-seen:
		if status != approval.Approved {
			s.t.Errorf("the second Decide saw a change that is %s, want approved", status)
		}
	default:
	}
	s.committed(first, true)
	s.committed(second, false)
}

func (s *suite[Tx]) concurrentHold() {
	c := change(s.UserID(s.t), s.Requester(s.t), base)
	const calls = 8
	ids := make(chan string, calls)
	s.together(calls, func(int) {
		c := c
		c.ID = token.New("")
		got, err := s.store.Hold(s.ctx, c, base, plenty)
		if err != nil {
			s.t.Errorf("Hold = %v", err)
		}
		ids <- got.ID
	})
	list := s.listed(c.UserID, calls)
	if len(list) != 1 {
		s.t.Fatalf("%d Holds of one call left %d rows, want 1", calls, len(list))
	}
	for range calls {
		if id := <-ids; id != list[0].ID {
			s.t.Errorf("a Hold answered the id %q, want the stored row's", id)
		}
	}
}

func (s *suite[Tx]) concurrentMaxOpen() {
	user, who := s.UserID(s.t), s.Requester(s.t)
	const calls = 8
	s.together(calls, func(i int) {
		c := change(user, who, base)
		setArgs(&c, `{"id":`+string(rune('0'+i))+`}`)
		if _, err := s.store.Hold(s.ctx, c, base, 2); err != nil && !errors.Is(err, approval.ErrTooMany) {
			s.t.Errorf("Hold = %v", err)
		}
	})
	if n := len(s.listed(user, calls)); n != 2 {
		s.t.Fatalf("%d Holds at once left %d rows, want maxOpen, 2", calls, n)
	}
}

func (s *suite[Tx]) list() {
	user, who := s.UserID(s.t), s.Requester(s.t)
	// Held out of order; the last two at the same time.
	var held []approval.Change
	for i, hours := range []int{1, 3, 0, 2, 2} {
		c := change(user, who, base.Add(time.Duration(hours)*time.Hour))
		setArgs(&c, `{"id":`+string(rune('0'+i))+`}`)
		s.hold(c, c.CreatedAt)
		held = append(held, c)
	}
	all := s.listed(user, 10)
	if len(all) != len(held) {
		s.t.Fatalf("List has %d changes, want %d", len(all), len(held))
	}
	for i := 1; i < len(all); i++ {
		if all[i].CreatedAt.After(all[i-1].CreatedAt) {
			s.t.Fatal("List is not newest first")
		}
	}
	for limit := 1; limit <= len(all); limit++ {
		some := s.listed(user, limit)
		if len(some) != limit {
			s.t.Fatalf("List with limit %d has %d changes", limit, len(some))
		}
		for i := range some {
			if some[i].ID != all[i].ID {
				s.t.Fatalf("List with limit %d is not the start of the whole list", limit)
			}
		}
	}
}

// change is a pending change held at now.
func change(userID string, who approval.Requester, now time.Time) approval.Change {
	c := approval.Change{
		ID: token.New(""), UserID: userID, Requester: who, Tool: "update_note", Kind: approval.Edits,
		Status: approval.Pending, CreatedAt: now, ExpiresAt: now.Add(life),
	}
	setArgs(&c, `{"id":1,"text":"It's <b>new</b> 安静","tags":["a","b"],"base":null}`)
	return c
}

func setArgs(c *approval.Change, args string) {
	sum := sha256.Sum256([]byte(args))
	c.Args, c.ArgsHash = json.RawMessage(args), sum[:]
}

func (s *suite[Tx]) hold(c approval.Change, now time.Time) approval.Change {
	s.t.Helper()
	got, err := s.store.Hold(s.ctx, c, now, plenty)
	if err != nil {
		s.t.Fatalf("Hold = %v", err)
	}
	return got
}

func (s *suite[Tx]) get(c approval.Change) approval.Change {
	s.t.Helper()
	got, err := s.store.Get(s.ctx, c.UserID, c.ID)
	if err != nil || got == nil {
		s.t.Fatalf("Get = %v, %v, want the change", got, err)
	}
	return *got
}

func (s *suite[Tx]) listed(userID string, limit int) []approval.Change {
	s.t.Helper()
	list, err := s.store.List(s.ctx, userID, limit)
	if err != nil {
		s.t.Fatalf("List = %v", err)
	}
	return list
}

// decide decides the pending change c as d, writing marker unless it is empty, and checks what fn
// got, what Decide returned and what is stored.
func (s *suite[Tx]) decide(c approval.Change, d approval.Decision, marker string) {
	s.t.Helper()
	got, err := s.store.Decide(s.ctx, c.UserID, c.ID, func(ctx context.Context, tx Tx, row approval.Change) (approval.Decision, error) {
		s.same("fn's change", row, c)
		if marker != "" {
			if err := s.Write(ctx, tx, marker); err != nil {
				return approval.Decision{}, err
			}
		}
		return d, nil
	})
	if err != nil {
		s.t.Fatalf("Decide = %v", err)
	}
	c.Status, c.Result, c.DecidedAt = d.Status, d.Result, d.At
	s.same("Decide", got, c)
	s.same("Get after Decide", s.get(c), c)
}

func (s *suite[Tx]) committed(marker string, want bool) {
	s.t.Helper()
	got, err := s.Has(s.ctx, marker)
	if err != nil {
		s.t.Fatalf("Has = %v", err)
	}
	if got != want {
		s.t.Errorf("fn's write committed: %v, want %v", got, want)
	}
}

// same compares two changes: JSON by value, since jsonb rewrites it, and times as instants.
func (s *suite[Tx]) same(what string, got, want approval.Change) {
	s.t.Helper()
	diff := func(field string, equal bool) {
		s.t.Helper()
		if !equal {
			s.t.Errorf("%s: %s differs", what, field)
		}
	}
	diff("ID", got.ID == want.ID)
	diff("UserID", got.UserID == want.UserID)
	diff("Requester", got.Requester == want.Requester)
	diff("Tool", got.Tool == want.Tool)
	diff("Kind", got.Kind == want.Kind)
	diff("Args", sameJSON(got.Args, want.Args))
	diff("ArgsHash", bytes.Equal(got.ArgsHash, want.ArgsHash))
	diff("Status", got.Status == want.Status)
	diff("Result", sameJSON(got.Result, want.Result))
	diff("CreatedAt", got.CreatedAt.Equal(want.CreatedAt))
	diff("ExpiresAt", got.ExpiresAt.Equal(want.ExpiresAt))
	diff("DecidedAt", got.DecidedAt.Equal(want.DecidedAt))
}

func sameJSON(a, b json.RawMessage) bool {
	if len(a) == 0 || len(b) == 0 {
		return len(a) == len(b)
	}
	var x, y any
	return json.Unmarshal(a, &x) == nil && json.Unmarshal(b, &y) == nil && reflect.DeepEqual(x, y)
}

// together runs f n times at once.
func (s *suite[Tx]) together(n int, f func(i int)) {
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			<-start
			f(i)
		})
	}
	close(start)
	wg.Wait()
}
