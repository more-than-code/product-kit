package turns

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

const (
	turnA = "0d4b3a7e-1c2f-4e5a-9b8c-7d6e5f4a3b2c"
	turnB = "9f8e7d6c-5b4a-4321-8fed-cba987654321"
)

func waitStopped(t *testing.T, ctx context.Context, within time.Duration) {
	t.Helper()
	select {
	case <-ctx.Done():
		if !errors.Is(context.Cause(ctx), ErrStopped) {
			t.Fatalf("cause = %v", context.Cause(ctx))
		}
	case <-time.After(within):
		t.Fatal("turn not stopped")
	}
}

func TestStopHereIsImmediate(t *testing.T) {
	r := &Registry{Store: NewMemoryStore(), Interval: time.Hour}
	ctx, done := r.Start(context.Background(), "u1", turnA)
	defer done()
	here, err := r.Stop(context.Background(), "u1", turnA)
	if !here || err != nil {
		t.Fatalf("Stop = %v, %v", here, err)
	}
	waitStopped(t, ctx, 100*time.Millisecond)
}

// Two registries over one store stand in for two instances: the stop lands
// on the one that does not run the turn.
func TestStopFromAnotherInstance(t *testing.T) {
	store := NewMemoryStore()
	a := &Registry{Store: store, Interval: 10 * time.Millisecond}
	b := &Registry{Store: store, Interval: 10 * time.Millisecond}
	ctx, done := a.Start(context.Background(), "u1", turnA)
	defer done()
	here, err := b.Stop(context.Background(), "u1", turnA)
	if here || err != nil {
		t.Fatalf("Stop on b = %v, %v", here, err)
	}
	waitStopped(t, ctx, time.Second)
}

func TestStopBeforeStart(t *testing.T) {
	store := NewMemoryStore()
	b := &Registry{Store: store}
	if here, _ := b.Stop(context.Background(), "u1", turnA); here {
		t.Fatal("stopped a turn that is not running")
	}
	a := &Registry{Store: store, Interval: time.Hour}
	ctx, done := a.Start(context.Background(), "u1", turnA)
	defer done()
	waitStopped(t, ctx, time.Second) // found by the first check
}

func TestStopReachesOnlyThatUsersTurn(t *testing.T) {
	store := NewMemoryStore()
	r := &Registry{Store: store, Interval: 10 * time.Millisecond}
	other, done1 := r.Start(context.Background(), "u2", turnA)
	defer done1()
	sameUser, done2 := r.Start(context.Background(), "u1", turnB)
	defer done2()
	if here, _ := r.Stop(context.Background(), "u1", turnA); here {
		t.Fatal("u1's stop reached u2's turn here")
	}
	time.Sleep(50 * time.Millisecond)
	if other.Err() != nil || sameUser.Err() != nil {
		t.Fatal("a stop reached another turn")
	}
}

func TestTurnIDCaseIgnored(t *testing.T) {
	r := &Registry{Store: NewMemoryStore(), Interval: time.Hour}
	ctx, done := r.Start(context.Background(), "u1", "0D4B3A7E-1C2F-4E5A-9B8C-7D6E5F4A3B2C")
	defer done()
	if here, _ := r.Stop(context.Background(), "u1", turnA); !here {
		t.Fatal("stop missed the upper-case id")
	}
	waitStopped(t, ctx, 100*time.Millisecond)
}

func TestDoneEndsChecksAndForgets(t *testing.T) {
	var checks atomic.Int32
	s := &countingStore{Store: NewMemoryStore(), checks: &checks}
	r := &Registry{Store: s, Interval: 5 * time.Millisecond}
	ctx, done := r.Start(context.Background(), "u1", turnA)
	time.Sleep(30 * time.Millisecond)
	done()
	done() // a second call does nothing
	if ctx.Err() == nil || context.Cause(ctx) == ErrStopped {
		t.Fatalf("done: err %v, cause %v", ctx.Err(), context.Cause(ctx))
	}
	n := checks.Load()
	if n < 2 {
		t.Fatalf("only %d checks while running", n)
	}
	time.Sleep(30 * time.Millisecond)
	if checks.Load() > n+1 {
		t.Fatal("checks went on after done")
	}
	if here, _ := r.Stop(context.Background(), "u1", turnA); here {
		t.Fatal("a finished turn was still registered")
	}
}

func TestStoreErrorsReportedAndRetried(t *testing.T) {
	var errs atomic.Int32
	fail := &flakyStore{Store: NewMemoryStore()}
	fail.failing.Store(true)
	r := &Registry{Store: fail, Interval: 5 * time.Millisecond, OnError: func(error) { errs.Add(1) }}
	ctx, done := r.Start(context.Background(), "u1", turnA)
	defer done()
	time.Sleep(30 * time.Millisecond)
	if errs.Load() == 0 {
		t.Fatal("no error reported")
	}
	if _, err := (&Registry{Store: fail}).Stop(context.Background(), "u1", turnA); err == nil {
		t.Fatal("RecordStop error not returned")
	}
	fail.failing.Store(false)
	if _, err := (&Registry{Store: fail}).Stop(context.Background(), "u1", turnA); err != nil {
		t.Fatal(err)
	}
	waitStopped(t, ctx, time.Second)
}

func TestMemoryStoreForgetsOldFlags(t *testing.T) {
	m := NewMemoryStore()
	now := time.Now()
	m.now = func() time.Time { return now }
	_ = m.RecordStop(context.Background(), "u", turnA)
	now = now.Add(memoryTTL + time.Second)
	if ok, _ := m.Stopped(context.Background(), "u", turnA); ok {
		t.Fatal("expired flag still set")
	}
	_ = m.RecordStop(context.Background(), "u", turnB)
	if len(m.flags) != 1 {
		t.Fatalf("expired flags kept: %d", len(m.flags))
	}
}

func TestIsTurnID(t *testing.T) {
	if !IsTurnID(turnA) || IsTurnID("../x") || IsTurnID(turnA+"0") || IsTurnID("") {
		t.Fatal("IsTurnID")
	}
}

type countingStore struct {
	Store
	checks *atomic.Int32
}

func (c *countingStore) Stopped(ctx context.Context, user, turn string) (bool, error) {
	c.checks.Add(1)
	return c.Store.Stopped(ctx, user, turn)
}

type flakyStore struct {
	Store
	failing atomic.Bool
}

var errDown = errors.New("database down")

func (f *flakyStore) RecordStop(ctx context.Context, user, turn string) error {
	if f.failing.Load() {
		return errDown
	}
	return f.Store.RecordStop(ctx, user, turn)
}

func (f *flakyStore) Stopped(ctx context.Context, user, turn string) (bool, error) {
	if f.failing.Load() {
		return false, errDown
	}
	return f.Store.Stopped(ctx, user, turn)
}

// A check that hangs is cut off after one interval, reported, and tried
// again, so a later stop is still seen.
func TestHungCheckTimesOut(t *testing.T) {
	var errs atomic.Int32
	hung := &hangingStore{Store: NewMemoryStore()}
	hung.hang.Store(true)
	r := &Registry{Store: hung, Interval: 10 * time.Millisecond, OnError: func(err error) {
		if errors.Is(err, context.DeadlineExceeded) {
			errs.Add(1)
		}
	}}
	ctx, done := r.Start(context.Background(), "u1", turnA)
	defer done()
	time.Sleep(50 * time.Millisecond)
	if errs.Load() == 0 {
		t.Fatal("no timeout reported")
	}
	hung.hang.Store(false)
	if _, err := (&Registry{Store: hung}).Stop(context.Background(), "u1", turnA); err != nil {
		t.Fatal(err)
	}
	waitStopped(t, ctx, time.Second)
}

func TestStopRefusesBadID(t *testing.T) {
	store := NewMemoryStore()
	r := &Registry{Store: store}
	if _, err := r.Stop(context.Background(), "u1", "../x"); !errors.Is(err, ErrBadTurnID) {
		t.Fatalf("err = %v", err)
	}
	if len(store.flags) != 0 {
		t.Fatal("a bad id reached the store")
	}
}

// done of an earlier Start of the same turn does not forget a later one.
func TestDoneForgetsOnlyItsOwnTurn(t *testing.T) {
	r := &Registry{Store: NewMemoryStore(), Interval: time.Hour}
	_, done1 := r.Start(context.Background(), "u1", turnA)
	ctx2, done2 := r.Start(context.Background(), "u1", turnA)
	defer done2()
	done1()
	if here, _ := r.Stop(context.Background(), "u1", turnA); !here {
		t.Fatal("the later turn was forgotten")
	}
	waitStopped(t, ctx2, 100*time.Millisecond)
}

func TestStartWithoutStorePanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("no panic")
		}
	}()
	(&Registry{}).Start(context.Background(), "u1", turnA)
}

type hangingStore struct {
	Store
	hang atomic.Bool
}

func (h *hangingStore) Stopped(ctx context.Context, user, turn string) (bool, error) {
	if h.hang.Load() {
		<-ctx.Done()
		return false, ctx.Err()
	}
	return h.Store.Stopped(ctx, user, turn)
}
