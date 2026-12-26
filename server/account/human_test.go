package account_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/account"
	"github.com/more-than-code/product-kit/server/account/accounttest"
	"github.com/more-than-code/product-kit/server/humancheck/humanchecktest"
	"github.com/more-than-code/product-kit/server/session/sessiontest"
)

// provider is a check that knows its good tokens, each for one form and once.
type provider struct {
	good  map[string]string // token: action
	asked int
}

func (p *provider) Check(_ context.Context, action, token string) (bool, error) {
	p.asked++
	ok := p.good[token] == action
	delete(p.good, token)
	return ok, nil
}

func withToken(token string) context.Context { return account.WithHumanToken(ctx, token) }

// form is a flow that the check guards.
type form struct {
	action          string
	places, network int // unchecked requests a day: everyone's, one network's
	call            func(e *env, ctx context.Context, email, ip string) error
}

func forms() map[string]form {
	d := account.DefaultLimits()
	signUp := func(call func(e *env, ctx context.Context, email, ip string) error) form {
		return form{account.HumanSignUp, d.SignUpUnchecked.Limit, d.SignUpUncheckedIP.Limit, call}
	}
	return map[string]form{
		"Register": signUp(func(e *env, ctx context.Context, email, ip string) error {
			_, err := e.svc.Register(ctx, email, goodPass, "", ip)
			return err
		}),
		"RegisterWithoutPassword": signUp(func(e *env, ctx context.Context, email, ip string) error {
			_, err := e.svc.RegisterWithoutPassword(ctx, email, "", ip)
			return err
		}),
		"RegisterLater": signUp(func(e *env, ctx context.Context, email, ip string) error {
			_, err := e.svc.RegisterLater(ctx, email, "", ip)
			return err
		}),
		"ResendVerification": signUp(func(e *env, ctx context.Context, email, ip string) error {
			_, err := e.svc.ResendVerification(ctx, email, ip)
			return err
		}),
		"Forgot": {account.HumanReset, d.ResetUnchecked.Limit, d.ResetUncheckedIP.Limit, func(e *env, ctx context.Context, email, ip string) error {
			_, err := e.svc.Forgot(ctx, email, ip)
			return err
		}},
	}
}

func TestBusyDayAsksForACheck(t *testing.T) {
	for name, f := range forms() {
		t.Run(name, func(t *testing.T) {
			p := &provider{good: map[string]string{"good": f.action, "good too": f.action, "other form": "demo"}}
			e := setup(t, func(c *account.Config) { c.HumanCheck = p })
			for _, n := range []account.NewUser{{Email: "confirmed@example.com", Verified: true}, {Email: "waiting@example.com"}} {
				if _, _, err := e.store.CreateUser(ctx, n); err != nil {
					t.Fatal(err)
				}
			}
			// One that passes the check takes no place.
			wantErr(t, f.call(e, withToken("good"), "early@example.com", from(400)), nil)
			for i := range f.places {
				if err := f.call(e, ctx, addr(i), from(i)); err != nil {
					t.Fatalf("request %d of %d: %v", i+1, f.places, err)
				}
			}
			hashes := e.hashes
			for i, email := range []string{"confirmed@example.com", "waiting@example.com", "nobody@example.com"} {
				wantErr(t, f.call(e, ctx, email, from(300+i)), account.ErrHumanCheckNeeded)
				wantErr(t, f.call(e, withToken("made up"), email, from(310+i)), account.ErrHumanCheckFailed)
			}
			wantErr(t, f.call(e, withToken("other form"), "nobody@example.com", from(320)), account.ErrHumanCheckFailed)
			if e.user("nobody@example.com") != nil || e.hashes != hashes {
				t.Error("a refused request stored an account or ran scrypt")
			}

			wantErr(t, f.call(e, withToken("good too"), "person@example.com", from(330)), nil)
			wantErr(t, f.call(e, withToken("good too"), "person@example.com", from(330)), account.ErrHumanCheckFailed)

			e.now = time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
			wantErr(t, f.call(e, ctx, "tomorrow@example.com", from(340)), nil)
		})
	}
}

// One network takes only its part of the places, so it cannot switch the check
// on for everybody.
func TestOneNetworkIsAskedAlone(t *testing.T) {
	for name, f := range forms() {
		e := setup(t, func(c *account.Config) {
			c.HumanCheck = humanchecktest.Passes()
			c.Limits.ForgotIP.Limit = 100
		})
		for i := range f.network {
			if err := f.call(e, ctx, addr(i), ip); err != nil {
				t.Fatalf("%s %d of %d: %v", name, i+1, f.network, err)
			}
		}
		// Asked well past everyone's places: none of these takes one.
		for i := range f.places + 5 {
			wantErr(t, f.call(e, ctx, addr(i), ip), account.ErrHumanCheckNeeded)
			e.tick()
		}
		wantErr(t, f.call(e, ctx, "neighbour@example.com", from(1)), nil)
		wantErr(t, f.call(e, withToken("t"), "person@example.com", ip), nil)
	}
}

// Being asked for the check uses up none of a person's own tries, and none of
// the day's mails.
func TestBeingAskedCostsNoTry(t *testing.T) {
	d := account.DefaultLimits()
	e := setup(t, func(c *account.Config) {
		c.HumanCheck = humanchecktest.Passes()
		c.Limits.ResetUnchecked.Limit = 1
		c.Limits.SignUpUnchecked.Limit = 1
	})
	fs := forms()
	for _, name := range []string{"Forgot", "RegisterLater"} {
		f := fs[name]
		wantErr(t, f.call(e, ctx, addr(0), from(1)), nil)
		for range d.SignUpMails.Limit {
			wantErr(t, f.call(e, ctx, addr(1), ip), account.ErrHumanCheckNeeded)
			e.now = e.now.Add(7 * time.Second)
		}
	}
	for i := range d.ForgotIP.Limit {
		if _, err := e.svc.Forgot(withToken("t"), addr(i), ip); err != nil {
			t.Errorf("reset %d with a check: %v", i+1, err)
		}
	}
	if _, err := e.svc.RegisterLater(withToken("t"), addr(1), "", ip); err != nil {
		t.Errorf("sign-up with a check: %v", err)
	}
}

// A network over its own limit does not make the product ask the provider.
func TestNetworkLimitComesBeforeTheProvider(t *testing.T) {
	d := account.DefaultLimits()
	for name, max := range map[string]int{"Forgot": d.ForgotIP.Limit, "RegisterLater": d.SignUpHour.Limit} {
		p := &provider{}
		e := setup(t, func(c *account.Config) { c.HumanCheck = p })
		f := forms()[name]
		for range max {
			wantErr(t, f.call(e, withToken("made up"), addr(1), ip), account.ErrHumanCheckFailed)
			e.now = e.now.Add(7 * time.Second)
		}
		if rl := wantLimited(t, f.call(e, withToken("made up"), addr(1), ip)); rl.Everyone {
			t.Errorf("%s: one network's limit is told as everyone's", name)
		}
		if p.asked != max {
			t.Errorf("%s: asked %d times, want %d", name, p.asked, max)
		}
	}
}

// A passed check lifts none of the totals.
func TestAPassedCheckKeepsTheTotal(t *testing.T) {
	for name, set := range map[string]func(*account.Limits){
		"RegisterLater": func(l *account.Limits) { l.SignUpMails.Limit, l.SignUpUnchecked.Limit = 2, 1 },
		"Forgot":        func(l *account.Limits) { l.ResetMails.Limit, l.ResetUnchecked.Limit = 2, 1 },
	} {
		e := setup(t, func(c *account.Config) {
			low(set)(c)
			c.HumanCheck = humanchecktest.Passes()
		})
		f := forms()[name]
		for i := range 2 {
			wantErr(t, f.call(e, withToken("t"), addr(i), from(i)), nil)
		}
		if rl := wantLimited(t, f.call(e, withToken("t"), addr(2), from(2))); !rl.Everyone {
			t.Errorf("%s: not told that it is everyone's limit", name)
		}
	}
}

// With no room between the unchecked places and the total, a person who passes
// the check would still be refused, so New says so at the start.
func TestUncheckedPlacesStayUnderTheTotal(t *testing.T) {
	d := account.DefaultLimits()
	for name, c := range map[string]struct {
		set   func(l *account.Limits, total int)
		most  int
		names []string
	}{
		"sign-up": {func(l *account.Limits, n int) { l.SignUpMails.Limit = n }, d.SignUpUnchecked.Limit, []string{"SignUpUnchecked", "SignUpMails"}},
		"reset":   {func(l *account.Limits, n int) { l.ResetMails.Limit = n }, d.ResetUnchecked.Limit, []string{"ResetUnchecked", "ResetMails"}},
	} {
		start := func(total int, on bool) error {
			store := accounttest.NewMemStore(sessiontest.NewMemStore())
			limiter, _ := account.NewLimiter(store, []byte("0123456789abcdef"), nil)
			conf := account.Config{Store: store, Limiter: limiter, LinkPrefix: "tte_"}
			c.set(&conf.Limits, total)
			if on {
				conf.HumanCheck = humanchecktest.Passes()
			}
			_, err := account.New(conf)
			return err
		}
		for _, total := range []int{c.most - 1, c.most} {
			err := start(total, true)
			if err == nil || !strings.Contains(err.Error(), c.names[0]) || !strings.Contains(err.Error(), c.names[1]) {
				t.Errorf("%s, a total of %d: %v, want an error that names %v", name, total, err, c.names)
			}
			if err := start(total, false); err != nil {
				t.Errorf("%s, a total of %d without a check: %v", name, total, err)
			}
		}
		if err := start(c.most+1, true); err != nil {
			t.Errorf("%s, a total of %d: %v", name, c.most+1, err)
		}
	}
}

func TestCheckUnavailable(t *testing.T) {
	var log bytes.Buffer
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, nil)))
	defer slog.SetDefault(before)
	for name, f := range forms() {
		log.Reset()
		e := setup(t, func(c *account.Config) { c.HumanCheck = humanchecktest.Unavailable() })
		wantErr(t, f.call(e, withToken("very-hidden-token"), "nobody@example.com", ip), account.ErrHumanCheckUnavailable)
		if e.user("nobody@example.com") != nil {
			t.Errorf("%s: stored an account", name)
		}
		if s := log.String(); !strings.Contains(s, "action="+f.action) || strings.Contains(s, "hidden") || strings.Contains(s, "nobody@") || strings.Contains(s, ip) {
			t.Errorf("%s: log = %q, want the form and nothing about the person", name, s)
		}
	}
}

func TestNoCheckerNeverAsks(t *testing.T) {
	for name, f := range forms() {
		e := setup(t, func(c *account.Config) { c.OnFull = func(account.Rule, time.Duration) {} })
		var err error
		n := 0
		for ; err == nil && n < 100; n++ {
			c := ctx
			if n%2 == 1 {
				c = withToken("a token nobody asked for")
			}
			err = f.call(e, c, addr(n), from(n))
		}
		if rl := wantLimited(t, err); !rl.Everyone || n <= f.places {
			t.Errorf("%s: %v after %d, want the day's total only", name, err, n)
		}
	}
}

// A failing limit store is an error, never an unchecked way in.
func TestCheckWithABrokenLimitStore(t *testing.T) {
	broken := errors.New("store down")
	for name, f := range forms() {
		e := setup(t, func(c *account.Config) {
			c.HumanCheck = humanchecktest.Passes()
			c.Limiter, _ = account.NewLimiter(brokenAt{"unchecked", broken}, []byte("0123456789abcdef"), nil)
		})
		if err := f.call(e, ctx, addr(1), ip); !errors.Is(err, broken) {
			t.Errorf("%s = %v, want the store's error", name, err)
		}
	}
}

// brokenAt is a limit store that fails for the buckets of some rules.
type brokenAt struct {
	kind string
	err  error
}

func (b brokenAt) Take(_ context.Context, bucket string, _ time.Time, _ int) (bool, error) {
	if strings.Contains(bucket, b.kind) {
		return false, b.err
	}
	return true, nil
}

func (b brokenAt) Prune(context.Context, time.Time) error { return nil }
