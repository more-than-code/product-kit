package ratelimit_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/clientip"
	"github.com/more-than-code/product-kit/server/ratelimit"
)

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *clock) set(t time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = t
}

func at(s string) time.Time {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		panic(err)
	}
	return t
}

func newLimiter(t *testing.T, store ratelimit.Store, c *clock) *ratelimit.Limiter {
	t.Helper()
	l, err := ratelimit.New(store, c.now)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestAllowCountsInClockWindows(t *testing.T) {
	c := &clock{t: at("2026-01-02T03:04:10Z")}
	l := newLimiter(t, ratelimit.NewMemStore(0), c)
	rule := ratelimit.Rule{Kind: "login", Window: time.Minute, Limit: 3}
	ctx := context.Background()

	for i := range 3 {
		if ok, wait, err := l.Allow(ctx, rule, "a"); !ok || wait != 0 || err != nil {
			t.Fatalf("hit %d: %v %v %v", i, ok, wait, err)
		}
	}
	// Over the limit: refused, and told the time left in this minute.
	if ok, wait, err := l.Allow(ctx, rule, "a"); ok || wait != 50*time.Second || err != nil {
		t.Fatalf("4th hit: %v %v %v", ok, wait, err)
	}
	// Another key and another kind have their own counts.
	if ok, _, _ := l.Allow(ctx, rule, "b"); !ok {
		t.Error("key b shares key a's count")
	}
	if ok, _, _ := l.Allow(ctx, ratelimit.Rule{Kind: "register", Window: time.Minute, Limit: 3}, "a"); !ok {
		t.Error("kind register shares kind login's count")
	}
	// A refused hit is not counted: the wait shrinks with the clock and never extends.
	c.set(at("2026-01-02T03:04:59.2Z"))
	if ok, wait, _ := l.Allow(ctx, rule, "a"); ok || wait != time.Second {
		t.Errorf("late in the window: %v %v, want a 1 s wait", ok, wait)
	}
	// The next minute is a new window.
	c.set(at("2026-01-02T03:05:00Z"))
	if ok, _, _ := l.Allow(ctx, rule, "a"); !ok {
		t.Error("the next window refused")
	}
}

// An hour-long window says how long is really left, not a minute (Defect
// Drainer's v2ob).
func TestAllowRetryAfterOfALongWindow(t *testing.T) {
	c := &clock{t: at("2026-01-02T03:10:00Z")}
	l := newLimiter(t, ratelimit.NewMemStore(0), c)
	rule := ratelimit.Rule{Kind: "register", Window: time.Hour, Limit: 1}
	l.Allow(context.Background(), rule, "a")
	if ok, wait, _ := l.Allow(context.Background(), rule, "a"); ok || wait != 50*time.Minute {
		t.Errorf("got %v %v, want a 50 min wait", ok, wait)
	}
}

func TestAllowRefusesABadRule(t *testing.T) {
	l := newLimiter(t, ratelimit.NewMemStore(0), &clock{t: at("2026-01-02T03:04:05Z")})
	for name, rule := range map[string]ratelimit.Rule{
		"no kind":     {Window: time.Minute, Limit: 1},
		"no window":   {Kind: "k", Limit: 1},
		"no limit":    {Kind: "k", Window: time.Minute},
		"long window": {Kind: "k", Window: 25 * time.Hour, Limit: 1},
	} {
		if ok, _, err := l.Allow(context.Background(), rule, "a"); ok || err == nil {
			t.Errorf("%s: %v %v", name, ok, err)
		}
	}
	if _, err := ratelimit.New(nil, nil); err == nil {
		t.Error("New accepted a nil Store")
	}
}

type failingStore struct{ pruned atomic.Int32 }

func (*failingStore) Take(context.Context, string, time.Time, int) (bool, error) {
	return false, errors.New("store down")
}

func (f *failingStore) Prune(context.Context, time.Time) error {
	f.pruned.Add(1)
	return errors.New("store down")
}

func TestStoreErrorsAndPruning(t *testing.T) {
	c := &clock{t: at("2026-01-02T03:04:05Z")}
	store := &failingStore{}
	l := newLimiter(t, store, c)
	rule := ratelimit.Rule{Kind: "k", Window: time.Minute, Limit: 1}
	// A Take error is returned; a Prune error is not.
	if ok, _, err := l.Allow(context.Background(), rule, "a"); ok || err == nil {
		t.Fatalf("got %v %v", ok, err)
	}
	// Pruned once a minute at most.
	l.Allow(context.Background(), rule, "a")
	c.set(at("2026-01-02T03:05:06Z"))
	l.Allow(context.Background(), rule, "a")
	if n := store.pruned.Load(); n != 2 {
		t.Errorf("pruned %d times, want 2", n)
	}
}

func TestMemStorePrune(t *testing.T) {
	ctx := context.Background()
	m := ratelimit.NewMemStore(0)
	t0 := at("2026-01-02T03:00:00Z")
	m.Take(ctx, "old", t0, 5)
	m.Take(ctx, "new", t0.Add(2*time.Hour), 5)
	if err := m.Prune(ctx, t0.Add(time.Hour)); err != nil || m.Len() != 1 {
		t.Fatalf("after Prune: %d buckets, %v", m.Len(), err)
	}
	// A zero limit never takes.
	if ok, _ := m.Take(ctx, "zero", t0, 0); ok {
		t.Error("a zero limit took a slot")
	}
}

// A flood of fresh keys on a one-minute rule, beside an hour rule in the
// same store: the store never holds more than its cap, a bucket is dropped
// once its own window has ended (not an hour later), and a caller at its
// limit stays refused. (Until item q06c this test also expected a full
// store to refuse new keys; that was the defect.)
func TestMemStoreStaysBoundedUnderAFlood(t *testing.T) {
	const max = 500
	ctx := context.Background()
	c := &clock{t: at("2026-01-02T03:00:10Z")}
	store := ratelimit.NewMemStore(max)
	l := newLimiter(t, store, c)
	minute := ratelimit.Rule{Kind: "token", Window: time.Minute, Limit: 2}
	hour := ratelimit.Rule{Kind: "register", Window: time.Hour, Limit: 1}

	// One caller at each limit.
	l.Allow(ctx, hour, "caller")
	l.Allow(ctx, minute, "caller")
	l.Allow(ctx, minute, "caller")

	for min := range 59 {
		for i := range 3 * max {
			// Each key twice within a second, then a second later: the sweep
			// is rated by time, so the cap must hold between sweeps too.
			c.set(at("2026-01-02T03:00:10Z").Add(time.Duration(min)*time.Minute + time.Duration(i%2)*time.Second))
			ok, _, err := l.Allow(ctx, minute, fmt.Sprintf("flood-%d-%d", min, i))
			if err != nil {
				t.Fatal(err)
			}
			if !ok {
				t.Fatalf("minute %d: flood key %d refused", min, i)
			}
			if n := store.Len(); n > max {
				t.Fatalf("minute %d: %d buckets, cap %d", min, n, max)
			}
		}
	}
	// The hour count survived 59 minutes of flood.
	c.set(at("2026-01-02T03:59:30Z"))
	if ok, wait, _ := l.Allow(ctx, hour, "caller"); ok || wait != 30*time.Second {
		t.Errorf("the hour limit was reset: %v %v", ok, wait)
	}
	// In the next hour everything from before has ended: one sweep and the
	// store is nearly empty again, and the caller may take a slot.
	c.set(at("2026-01-02T04:00:01Z"))
	if ok, _, _ := l.Allow(ctx, minute, "after"); !ok {
		t.Error("a new key was refused although every window had ended")
	}
	if n := store.Len(); n > 2 {
		t.Errorf("%d buckets after every window ended", n)
	}
	if ok, _, _ := l.Allow(ctx, hour, "caller"); !ok {
		t.Error("the next hour refused the caller")
	}
}

// Product Kit item q06c: a store full of live buckets must not refuse a
// caller it has not seen. A flood of distinct keys on one rule fills the
// store; a new caller on that rule and on another one is still let in, the
// store stays at its cap, and callers at their limit stay refused.
func TestMemStoreFullOfLiveBucketsLetsNewCallersIn(t *testing.T) {
	const max = 500
	ctx := context.Background()
	c := &clock{t: at("2026-01-02T03:00:10Z")}
	store := ratelimit.NewMemStore(max)
	l := newLimiter(t, store, c)
	register := ratelimit.Rule{Kind: "register", Window: time.Hour, Limit: 3}
	login := ratelimit.Rule{Kind: "login", Window: time.Minute, Limit: 5}

	// Ten callers at their login limit, then a flood of register keys.
	for i := range 10 {
		for range 5 {
			l.Allow(ctx, login, fmt.Sprintf("blocked-%d", i))
		}
	}
	for i := range 4 * max {
		if ok, _, err := l.Allow(ctx, register, fmt.Sprintf("flood-%d", i)); !ok || err != nil {
			t.Fatalf("flood key %d: %v %v", i, ok, err)
		}
		if n := store.Len(); n > max {
			t.Fatalf("%d buckets, cap %d", n, max)
		}
	}
	// Five minutes on (the reported case; the login windows are over, the
	// register ones are not): new callers of both rules get in.
	c.set(at("2026-01-02T03:05:10Z"))
	if ok, _, _ := l.Allow(ctx, login, "someone-new"); !ok {
		t.Error("a new login caller was refused by a full store")
	}
	if ok, _, _ := l.Allow(ctx, register, "someone-new"); !ok {
		t.Error("a new register caller was refused by a full store")
	}
	// A caller under its limit keeps counting to it.
	for i := range 5 {
		if ok, _, _ := l.Allow(ctx, login, "regular"); !ok {
			t.Fatalf("regular caller refused at request %d", i+1)
		}
	}
	if ok, _, _ := l.Allow(ctx, login, "regular"); ok {
		t.Error("regular caller got a sixth login in one minute")
	}
}

// When a full store makes room, it gives up a bucket that is under its
// limit before one that is at it, so a flood of fresh keys does not reopen
// the door for callers the limit is holding back.
func TestMemStoreKeepsBucketsAtTheirLimit(t *testing.T) {
	const max = 500
	ctx := context.Background()
	c := &clock{t: at("2026-01-02T03:00:10Z")}
	store := ratelimit.NewMemStore(max)
	l := newLimiter(t, store, c)
	login := ratelimit.Rule{Kind: "login", Window: time.Hour, Limit: 5}
	other := ratelimit.Rule{Kind: "other", Window: time.Hour, Limit: 100}

	for i := range 20 {
		for range 5 {
			l.Allow(ctx, login, fmt.Sprintf("blocked-%d", i))
		}
	}
	for i := range 20 * max {
		if ok, _, _ := l.Allow(ctx, other, fmt.Sprintf("flood-%d", i)); !ok {
			t.Fatalf("flood key %d refused", i)
		}
	}
	for i := range 20 {
		if ok, _, _ := l.Allow(ctx, login, fmt.Sprintf("blocked-%d", i)); ok {
			t.Errorf("blocked-%d was let in again after the flood", i)
		}
	}
	if n := store.Len(); n > max {
		t.Errorf("%d buckets, cap %d", n, max)
	}
}

// Over the cap, the map is rescanned at most once a second however many
// rules of different windows share the store.
func TestMemStoreSweepIsRatedByTime(t *testing.T) {
	const max = 20000
	ctx := context.Background()
	c := &clock{t: at("2026-01-02T03:00:10Z")}
	store := ratelimit.NewMemStore(max)
	l := newLimiter(t, store, c)
	minute := ratelimit.Rule{Kind: "a", Window: time.Minute, Limit: 1}
	hour := ratelimit.Rule{Kind: "b", Window: time.Hour, Limit: 1}
	for i := range max {
		l.Allow(ctx, hour, fmt.Sprintf("fill-%d", i))
	}
	start := time.Now()
	for i := range 20000 {
		rule := minute
		if i%2 == 1 {
			rule = hour
		}
		if ok, _, _ := l.Allow(ctx, rule, fmt.Sprintf("more-%d", i)); !ok {
			t.Fatal("a new key was refused by a full store")
		}
	}
	// 20,000 rescans of 20,000 buckets would take seconds; one does not.
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("20,000 takes on a full store took %v", d)
	}
	if n := store.Len(); n > max {
		t.Errorf("%d buckets, cap %d", n, max)
	}
}

// Windows count from the Unix epoch, also when they do not divide a day.
func TestWindowsCountFromTheUnixEpoch(t *testing.T) {
	c := &clock{}
	l := newLimiter(t, ratelimit.NewMemStore(0), c)
	rule := ratelimit.Rule{Kind: "odd", Window: 7 * time.Hour, Limit: 1}
	// floor(t / 7h) * 7h: a boundary falls on Unix second 7*3600*68000.
	edge := time.Unix(7*3600*68000, 0)
	c.set(edge.Add(-time.Second))
	l.Allow(context.Background(), rule, "a")
	if ok, wait, _ := l.Allow(context.Background(), rule, "a"); ok || wait != time.Second {
		t.Errorf("before the boundary: %v %v, want a 1 s wait", ok, wait)
	}
	c.set(edge)
	if ok, _, _ := l.Allow(context.Background(), rule, "a"); !ok {
		t.Error("the window did not start on the epoch boundary")
	}
}

func TestMemStoreIsAtomic(t *testing.T) {
	m := ratelimit.NewMemStore(0)
	start := at("2026-01-02T03:00:00Z")
	var took atomic.Int32
	var wg sync.WaitGroup
	for range 64 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if ok, _ := m.Take(context.Background(), "b", start, 10); ok {
				took.Add(1)
			}
		}()
	}
	wg.Wait()
	if took.Load() != 10 {
		t.Errorf("%d took a slot, want 10", took.Load())
	}
}

func TestHash(t *testing.T) {
	a := ratelimit.Hash([]byte("0123456789abcdef"), "203.0.113.9")
	if len(a) != 32 || a != ratelimit.Hash([]byte("0123456789abcdef"), "203.0.113.9") {
		t.Errorf("Hash is %q", a)
	}
	if a == ratelimit.Hash([]byte("another-salt-123"), "203.0.113.9") || a == ratelimit.Hash([]byte("0123456789abcdef"), "203.0.113.8") {
		t.Error("Hash ignores the salt or the value")
	}
}

func TestRetryAfter(t *testing.T) {
	for d, want := range map[time.Duration]string{0: "1", 200 * time.Millisecond: "1", time.Second: "1", 1500 * time.Millisecond: "2", time.Hour: "3600"} {
		if got := ratelimit.RetryAfter(d); got != want {
			t.Errorf("RetryAfter(%v) = %s, want %s", d, got, want)
		}
	}
}

func TestPerIP(t *testing.T) {
	c := &clock{t: at("2026-01-02T03:04:30Z")}
	l := newLimiter(t, ratelimit.NewMemStore(0), c)
	who := clientip.Resolver{Trusted: []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}}
	h := ratelimit.PerIP(l, ratelimit.Rule{Kind: "token", Window: time.Minute, Limit: 2}, who,
		func(w http.ResponseWriter, _ *http.Request, _ time.Duration) {
			w.WriteHeader(http.StatusTooManyRequests)
			w.Write([]byte("rate_limited"))
		})(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))

	do := func(peer, xff string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/oauth/token", nil)
		r.RemoteAddr = peer
		if xff != "" {
			r.Header.Set("X-Forwarded-For", xff)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	for i := range 2 {
		if w := do("10.0.0.2:1", "198.51.100.1"); w.Code != http.StatusNoContent {
			t.Fatalf("hit %d: %d", i, w.Code)
		}
	}
	w := do("10.0.0.2:1", "198.51.100.1")
	if w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") != "30" || w.Body.String() != "rate_limited" {
		t.Errorf("over the limit: %d, Retry-After %q, body %q", w.Code, w.Header().Get("Retry-After"), w.Body)
	}
	// A forged left entry does not buy a new bucket; another caller has its own.
	if w := do("10.0.0.2:1", "6.6.6.6, 198.51.100.1"); w.Code != http.StatusTooManyRequests {
		t.Errorf("forged entry: %d", w.Code)
	}
	if w := do("10.0.0.2:1", "198.51.100.2"); w.Code != http.StatusNoContent {
		t.Errorf("another caller: %d", w.Code)
	}
	// One /64 is one caller.
	for _, a := range []string{"[2001:db8:1:2::1]:1", "[2001:db8:1:2::2]:1"} {
		if w := do(a, ""); w.Code != http.StatusNoContent {
			t.Errorf("%s: %d", a, w.Code)
		}
	}
	if w := do("[2001:db8:1:2:ffff::3]:1", ""); w.Code != http.StatusTooManyRequests {
		t.Errorf("third address of the /64: %d", w.Code)
	}

	// A Store error is a bare 503 and the handler does not run.
	bad, _ := ratelimit.New(&failingStore{}, c.now)
	ran := false
	hb := ratelimit.PerIP(bad, ratelimit.Rule{Kind: "k", Window: time.Minute, Limit: 1}, who, func(http.ResponseWriter, *http.Request, time.Duration) {})(
		http.HandlerFunc(func(http.ResponseWriter, *http.Request) { ran = true }))
	rec := httptest.NewRecorder()
	hb.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if rec.Code != http.StatusServiceUnavailable || ran {
		t.Errorf("store error: %d, handler ran %v", rec.Code, ran)
	}
}

// A wiring mistake fails when PerIP is called, not on a request.
func TestPerIPPanicsOnBadWiring(t *testing.T) {
	l, _ := ratelimit.New(ratelimit.NewMemStore(0), nil)
	refuse := func(http.ResponseWriter, *http.Request, time.Duration) {}
	good := ratelimit.Rule{Kind: "k", Window: time.Minute, Limit: 1}
	for name, f := range map[string]func(){
		"nil limiter": func() { ratelimit.PerIP(nil, good, clientip.Resolver{}, refuse) },
		"nil refuse":  func() { ratelimit.PerIP(l, good, clientip.Resolver{}, nil) },
		"bad rule":    func() { ratelimit.PerIP(l, ratelimit.Rule{Kind: "k"}, clientip.Resolver{}, refuse) },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s: no panic", name)
				}
			}()
			f()
		}()
	}
}

// Blocked reads the window without taking a slot, so only the failures a
// product reports with Allow count.
func TestBlockedCountsOnlyFailures(t *testing.T) {
	c := &clock{t: at("2026-01-02T03:04:10Z")}
	l := newLimiter(t, ratelimit.NewMemStore(0), c)
	rule := ratelimit.Rule{Kind: "auth-fail", Window: time.Minute, Limit: 2}
	ctx := context.Background()

	// Any number of checks take nothing.
	for i := range 10 {
		if blocked, wait, err := l.Blocked(ctx, rule, "a"); blocked || wait != 0 || err != nil {
			t.Fatalf("check %d: %v %v %v", i, blocked, wait, err)
		}
	}
	// Two failures fill the window.
	for i := range 2 {
		if ok, _, err := l.Allow(ctx, rule, "a"); !ok || err != nil {
			t.Fatalf("failure %d: %v %v", i, ok, err)
		}
		blocked, _, _ := l.Blocked(ctx, rule, "a")
		if want := i == 1; blocked != want {
			t.Fatalf("after failure %d: blocked %v, want %v", i, blocked, want)
		}
	}
	// Blocked tells the time left, as Allow does, and stays blocked.
	for range 3 {
		if blocked, wait, err := l.Blocked(ctx, rule, "a"); !blocked || wait != 50*time.Second || err != nil {
			t.Fatalf("full window: %v %v %v", blocked, wait, err)
		}
	}
	// Another key and another kind are not blocked.
	if blocked, _, _ := l.Blocked(ctx, rule, "b"); blocked {
		t.Error("key b blocked by key a's failures")
	}
	if blocked, _, _ := l.Blocked(ctx, ratelimit.Rule{Kind: "other", Window: time.Minute, Limit: 2}, "a"); blocked {
		t.Error("kind other blocked by kind auth-fail")
	}
	// The next window starts empty.
	c.set(at("2026-01-02T03:05:00Z"))
	if blocked, _, err := l.Blocked(ctx, rule, "a"); blocked || err != nil {
		t.Errorf("next window: %v %v", blocked, err)
	}
}

type countingStore struct {
	failingStore
	n   int
	err error
}

func (s *countingStore) Count(context.Context, string, time.Time) (int, error) { return s.n, s.err }

func TestBlockedErrors(t *testing.T) {
	c := &clock{t: at("2026-01-02T03:04:05Z")}
	ctx := context.Background()
	rule := ratelimit.Rule{Kind: "k", Window: time.Minute, Limit: 1}

	// A Store that cannot count.
	l := newLimiter(t, &failingStore{}, c)
	if blocked, _, err := l.Blocked(ctx, rule, "a"); blocked || !errors.Is(err, ratelimit.ErrNoCount) {
		t.Errorf("no Counter: %v %v", blocked, err)
	}
	// A bad rule.
	if _, _, err := l.Blocked(ctx, ratelimit.Rule{Kind: "k", Window: time.Minute}, "a"); err == nil || errors.Is(err, ratelimit.ErrNoCount) {
		t.Errorf("a rule with no limit: %v", err)
	}
	// The Counter's error is returned, and its count is read.
	down := errors.New("store down")
	l = newLimiter(t, &countingStore{err: down}, c)
	if blocked, _, err := l.Blocked(ctx, rule, "a"); blocked || !errors.Is(err, down) {
		t.Errorf("Count error: %v %v", blocked, err)
	}
	l = newLimiter(t, &countingStore{n: 1}, c)
	if blocked, wait, err := l.Blocked(ctx, rule, "a"); !blocked || wait != 55*time.Second || err != nil {
		t.Errorf("count at the limit: %v %v %v", blocked, wait, err)
	}
}
