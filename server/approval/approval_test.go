package approval_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/approval"
	"github.com/more-than-code/product-kit/server/approval/approvaltest"
	"github.com/more-than-code/product-kit/server/token"
)

type (
	tx      = *approvaltest.MemTx
	service = approval.Service[tx]
)

var start = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

// fixture is a service on a MemStore, with a clock, its events and how often Apply ran.
type fixture struct {
	*service
	store   *approvaltest.MemStore
	clock   time.Time
	events  []approval.Event
	applied int
}

// setup's Apply writes the marker "saved" and answers {"ok":true}; then runs after that when set.
func setup(then func(ctx context.Context, c approval.Change) error) *fixture {
	f := &fixture{store: &approvaltest.MemStore{}, clock: start}
	f.service = &service{
		Store: f.store,
		Apply: func(ctx context.Context, tx tx, c approval.Change) (json.RawMessage, error) {
			f.applied++
			tx.Write("saved")
			if then != nil {
				if err := then(ctx, c); err != nil {
					return nil, err
				}
			}
			return json.RawMessage(`{"ok":true}`), nil
		},
		Now:   func() time.Time { return f.clock },
		Event: func(e approval.Event) { f.events = append(f.events, e) },
	}
	return f
}

func call() approval.NewChange {
	return approval.NewChange{
		UserID: "u1", Requester: approval.Requester{ClientID: "c1", Name: "Claude", Unverified: true},
		Tool: "update_note", Kind: approval.Edits, Args: json.RawMessage(`{"text":"private words"}`),
	}
}

func (f *fixture) hold(t *testing.T) approval.Change {
	t.Helper()
	c, existing, err := f.Hold(t.Context(), call())
	if err != nil || existing {
		t.Fatalf("Hold = existing %v, %v", existing, err)
	}
	return c
}

func (f *fixture) status(t *testing.T, id string) approval.Status {
	t.Helper()
	c, err := f.Get(t.Context(), "u1", id)
	if err != nil || c == nil {
		t.Fatalf("Get = %v, %v", c, err)
	}
	return c.State(f.clock)
}

func (f *fixture) types() string {
	var out []string
	for _, e := range f.events {
		out = append(out, e.Type)
	}
	return strings.Join(out, " ")
}

func TestHold(t *testing.T) {
	f := setup(nil)
	f.IDPrefix = "chg_"
	f.clock = start.Add(1234567 * time.Nanosecond) // finer than Postgres keeps
	c := f.hold(t)
	if !token.WellFormed(c.ID, "chg_") {
		t.Errorf("id %q is not a token", c.ID)
	}
	at := start.Add(1234 * time.Microsecond)
	if c.Status != approval.Pending || !c.CreatedAt.Equal(at) || !c.ExpiresAt.Equal(at.Add(7*24*time.Hour)) || !c.DecidedAt.IsZero() {
		t.Errorf("held change = %+v", c)
	}
	if string(c.ArgsHash) != string(token.Hash(`{"text":"private words"}`)) {
		t.Error("ArgsHash is not the SHA-256 of Args")
	}
	again, existing, err := f.Hold(t.Context(), call())
	if err != nil || !existing || again.ID != c.ID {
		t.Errorf("a retry = %q, existing %v, %v", again.ID, existing, err)
	}
	if got := f.types(); got != "held" {
		t.Errorf("events = %q, want one held: a retry is none", got)
	}
}

func TestHoldRefuses(t *testing.T) {
	f := setup(nil)
	f.MaxArgs = 40
	for name, change := range map[string]func(*approval.NewChange){
		"no user":      func(n *approval.NewChange) { n.UserID = "" },
		"no client":    func(n *approval.NewChange) { n.Requester.ClientID = "" },
		"no tool":      func(n *approval.NewChange) { n.Tool = "" },
		"no kind":      func(n *approval.NewChange) { n.Kind = "" },
		"unknown kind": func(n *approval.NewChange) { n.Kind = "edit" },
		"no arguments": func(n *approval.NewChange) { n.Args = nil },
		"not JSON":     func(n *approval.NewChange) { n.Args = json.RawMessage(`{"secret":`) },
	} {
		n := call()
		change(&n)
		_, _, err := f.Hold(t.Context(), n)
		if err == nil || errors.Is(err, approval.ErrTooLarge) {
			t.Errorf("%s: Hold = %v, want a plain error", name, err)
		} else if strings.Contains(err.Error(), "secret") {
			t.Errorf("%s: the error %q carries the arguments", name, err)
		}
	}
	n := call()
	n.Args = json.RawMessage(`"` + strings.Repeat("a", 38) + `"`) // 40 bytes: just fits
	if _, _, err := f.Hold(t.Context(), n); err != nil {
		t.Errorf("Hold at MaxArgs = %v", err)
	}
	n.Args = json.RawMessage(`"` + strings.Repeat("a", 39) + `"`)
	if _, _, err := f.Hold(t.Context(), n); !errors.Is(err, approval.ErrTooLarge) {
		t.Errorf("Hold over MaxArgs = %v, want ErrTooLarge", err)
	}
	list, err := f.List(t.Context(), "u1", 10)
	if err != nil || len(list) != 1 {
		t.Errorf("%d changes stored, %v, want only the one that fits", len(list), err)
	}
}

func TestHoldLimits(t *testing.T) {
	f := setup(nil)
	for i := range 51 {
		n := call()
		n.Args = json.RawMessage(fmt.Sprint(i))
		_, _, err := f.Hold(t.Context(), n)
		if i < 50 && err != nil {
			t.Fatalf("Hold %d = %v", i+1, err)
		}
		if i == 50 && !errors.Is(err, approval.ErrTooMany) {
			t.Fatalf("Hold 51 = %v, want ErrTooMany", err)
		}
	}
}

func TestApprove(t *testing.T) {
	var got approval.Change
	f := setup(func(_ context.Context, c approval.Change) error { got = c; return nil })
	held := f.hold(t)
	f.clock = start.Add(time.Hour)
	c, err := f.Approve(t.Context(), "u1", held.ID)
	if err != nil || c.Status != approval.Approved || string(c.Result) != `{"ok":true}` || !c.DecidedAt.Equal(f.clock) {
		t.Fatalf("Approve = %+v, %v", c, err)
	}
	if string(got.Args) != string(call().Args) || got.ID != held.ID {
		t.Errorf("Apply got %+v, want the stored change", got)
	}
	if !f.store.Has("saved") {
		t.Error("Apply's write was not committed")
	}
	for name, decide := range map[string]func(context.Context, string, string) (approval.Change, error){"Approve": f.Approve, "Decline": f.Decline} {
		if _, err := decide(t.Context(), "u1", held.ID); !errors.Is(err, approval.ErrDecided) {
			t.Errorf("%s again = %v, want ErrDecided", name, err)
		}
	}
	if f.applied != 1 || f.types() != "held approved" {
		t.Errorf("Apply ran %d times, events %q", f.applied, f.types())
	}
}

func TestApproveRefused(t *testing.T) {
	f := setup(func(context.Context, approval.Change) error {
		return fmt.Errorf("update_note: %w", &approval.Refusal{Result: json.RawMessage(`{"error":"stale"}`)})
	})
	held := f.hold(t)
	c, err := f.Approve(t.Context(), "u1", held.ID)
	if err != nil || c.Status != approval.Failed || string(c.Result) != `{"error":"stale"}` {
		t.Fatalf("Approve = %+v, %v, want failed with the refusal", c, err)
	}
	if f.store.Has("saved") {
		t.Error("a refused change left a write")
	}
	if _, err := f.Approve(t.Context(), "u1", held.ID); !errors.Is(err, approval.ErrDecided) {
		t.Errorf("Approve again = %v, want ErrDecided", err)
	}
	if f.types() != "held failed" {
		t.Errorf("events = %q", f.types())
	}
	if msg := (&approval.Refusal{Result: json.RawMessage(`{"text":"private"}`)}).Error(); strings.Contains(msg, "private") {
		t.Errorf("Refusal's error %q carries its result", msg)
	}
}

func TestApproveError(t *testing.T) {
	down := errors.New("database down")
	fail := down
	f := setup(func(context.Context, approval.Change) error { return fail })
	held := f.hold(t)
	if _, err := f.Approve(t.Context(), "u1", held.ID); !errors.Is(err, down) {
		t.Fatalf("Approve = %v, want Apply's error", err)
	}
	if f.store.Has("saved") || f.status(t, held.ID) != approval.Pending || f.types() != "held" {
		t.Errorf("after an error: status %s, events %q", f.status(t, held.ID), f.types())
	}
	fail = nil
	if c, err := f.Approve(t.Context(), "u1", held.ID); err != nil || c.Status != approval.Approved {
		t.Errorf("Approve again = %s, %v", c.Status, err)
	}
}

func TestApprovePanic(t *testing.T) {
	f := setup(func(context.Context, approval.Change) error { panic("bug") })
	held := f.hold(t)
	func() {
		defer func() {
			if recover() != "bug" {
				t.Error("Apply's panic did not reach the caller")
			}
		}()
		_, _ = f.Approve(t.Context(), "u1", held.ID)
	}()
	if f.store.Has("saved") || f.status(t, held.ID) != approval.Pending || f.types() != "held" {
		t.Errorf("after a panic: status %s, events %q", f.status(t, held.ID), f.types())
	}
}

func TestDecline(t *testing.T) {
	f := setup(nil)
	held := f.hold(t)
	c, err := f.Decline(t.Context(), "u1", held.ID)
	if err != nil || c.Status != approval.Declined || c.Result != nil {
		t.Fatalf("Decline = %+v, %v", c, err)
	}
	if _, err := f.Approve(t.Context(), "u1", held.ID); !errors.Is(err, approval.ErrDecided) {
		t.Errorf("Approve after Decline = %v, want ErrDecided", err)
	}
	if f.applied != 0 || f.types() != "held declined" {
		t.Errorf("Apply ran %d times, events %q", f.applied, f.types())
	}
}

func TestExpired(t *testing.T) {
	f := setup(nil)
	f.Life = time.Hour
	held := f.hold(t)
	f.clock = held.ExpiresAt.Add(-time.Microsecond)
	if got := f.status(t, held.ID); got != approval.Pending {
		t.Errorf("just before ExpiresAt it is %s", got)
	}
	f.clock = held.ExpiresAt
	if got := f.status(t, held.ID); got != approval.Expired {
		t.Errorf("at ExpiresAt it is %s", got)
	}
	for name, decide := range map[string]func(context.Context, string, string) (approval.Change, error){"Approve": f.Approve, "Decline": f.Decline} {
		if _, err := decide(t.Context(), "u1", held.ID); !errors.Is(err, approval.ErrExpired) {
			t.Errorf("%s = %v, want ErrExpired", name, err)
		}
	}
	c, _ := f.Get(t.Context(), "u1", held.ID)
	if f.applied != 0 || c.Status != approval.Pending || !c.DecidedAt.IsZero() || f.types() != "held" {
		t.Errorf("an expired change was written: %+v, events %q", c, f.types())
	}
	// A decided change stays what it is after its time.
	if got := (approval.Change{Status: approval.Approved, ExpiresAt: start}).State(start.Add(time.Hour)); got != approval.Approved {
		t.Errorf("an approved change past ExpiresAt is %s", got)
	}
}

func TestOtherUser(t *testing.T) {
	f := setup(nil)
	held := f.hold(t)
	if c, err := f.Get(t.Context(), "u2", held.ID); c != nil || err != nil {
		t.Errorf("Get = %v, %v, want nil, nil", c, err)
	}
	for name, decide := range map[string]func(context.Context, string, string) (approval.Change, error){"Approve": f.Approve, "Decline": f.Decline} {
		if _, err := decide(t.Context(), "u2", held.ID); !errors.Is(err, approval.ErrNotFound) {
			t.Errorf("%s = %v, want ErrNotFound", name, err)
		}
	}
	if f.applied != 0 || f.status(t, held.ID) != approval.Pending {
		t.Error("another user decided the change")
	}
}

func TestApplyTimeout(t *testing.T) {
	var left time.Duration
	f := setup(func(ctx context.Context, _ approval.Change) error {
		deadline, ok := ctx.Deadline()
		if !ok {
			t.Error("Apply's context has no deadline")
		}
		left = time.Until(deadline)
		if left < time.Second {
			<-ctx.Done()
			return ctx.Err()
		}
		return errors.New("stop here")
	})
	held := f.hold(t)
	_, _ = f.Approve(t.Context(), "u1", held.ID)
	if left <= 25*time.Second || left > 30*time.Second {
		t.Errorf("Apply had %v by default, want 30 s", left)
	}
	f.ApplyTimeout = time.Millisecond
	if _, err := f.Approve(t.Context(), "u1", held.ID); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Approve = %v, want DeadlineExceeded", err)
	}
	if f.status(t, held.ID) != approval.Pending {
		t.Error("a change whose Apply ran out of time is no longer pending")
	}
}

func TestEvents(t *testing.T) {
	f := setup(nil)
	held := f.hold(t)
	if _, err := f.Approve(t.Context(), "u1", held.ID); err != nil {
		t.Fatal(err)
	}
	for _, e := range f.events {
		if e.Change.Args != nil || e.Change.Result != nil {
			t.Errorf("%s carries Args or Result", e.Type)
		}
		if e.Change.ID != held.ID || e.Change.Requester != call().Requester {
			t.Errorf("%s is about %+v", e.Type, e.Change)
		}
	}
	// No event when the store failed.
	f.store.Err = errors.New("database down")
	f.events = nil
	n := call()
	n.Tool = "delete_note"
	if _, _, err := f.Hold(t.Context(), n); !errors.Is(err, f.store.Err) {
		t.Errorf("Hold = %v, want the store's error", err)
	}
	if _, err := f.Decline(t.Context(), "u1", held.ID); !errors.Is(err, f.store.Err) {
		t.Errorf("Decline = %v, want the store's error", err)
	}
	if len(f.events) != 0 {
		t.Errorf("events after a failure: %q", f.types())
	}
	f.Event = nil // optional
	f.store.Err = nil
	if _, _, err := f.Hold(t.Context(), n); err != nil {
		t.Error(err)
	}
}
