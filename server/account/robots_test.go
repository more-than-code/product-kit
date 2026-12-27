package account_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/account"
	"github.com/more-than-code/product-kit/server/account/accounttest"
)

// from is the nth of many client addresses.
func from(n int) string { return fmt.Sprintf("198.51.%d.%d", n/250, n%250+1) }

func addr(n int) string { return fmt.Sprintf("robot%d@example.com", n) }

// low sets one limit under its default, as a product would.
func low(set func(*account.Limits)) func(*account.Config) {
	return func(c *account.Config) {
		set(&c.Limits)
		c.OnFull = func(account.Rule, time.Duration) {}
	}
}

func TestLimitsTakeTheirDefaults(t *testing.T) {
	// One number changed leaves the rest of its rule, and every other rule.
	e := setup(t, low(func(l *account.Limits) { l.SignUpMails.Limit = 2 }))
	for i := range 2 {
		if _, err := e.svc.RegisterWithoutPassword(ctx, addr(i), "", ip); err != nil {
			t.Fatal(err)
		}
	}
	_, err := e.svc.RegisterWithoutPassword(ctx, addr(2), "", ip)
	if rl := wantLimited(t, err); !rl.Everyone || rl.RetryAfter != 15*time.Hour {
		t.Errorf("limited = %+v, want the product's day, 15 hours from its end", rl)
	}

	for name, r := range map[string]account.Rule{
		"negative": {Limit: -1}, "two days": {Window: 48 * time.Hour}, "backwards": {Window: -time.Hour},
	} {
		c := account.Config{Store: e.store, LinkPrefix: "tte_", Limits: account.Limits{ResetMails: r}}
		c.Limiter, _ = account.NewLimiter(e.store, []byte("0123456789abcdef"), nil)
		if _, err := account.New(c); err == nil || !strings.Contains(err.Error(), "auth-reset-mails") {
			t.Errorf("%s: New = %v, want a refusal that names the limit", name, err)
		}
	}
}

// Two rules with one kind would use up each other's window.
func TestLimitKindsDiffer(t *testing.T) {
	seen := map[string]bool{}
	d := account.DefaultLimits()
	for _, r := range d.Rules() {
		if r.Kind == "" || r.Limit <= 0 || r.Window <= 0 || r.Window > 24*time.Hour || seen[r.Kind] {
			t.Errorf("rule %+v is incomplete or has another's kind", *r)
		}
		seen[r.Kind] = true
	}
	if n := len(d.Rules()); n != account.LimitCount() {
		t.Errorf("Rules has %d of the %d limits", n, account.LimitCount())
	}
}

// Sign-ups stop at the product's total for a taken address and a free one
// alike, store nothing, and leave password resets alone.
func TestSignUpsStopAtTheProductsTotal(t *testing.T) {
	var told []string
	e := setup(t, func(c *account.Config) {
		c.OnFull = func(r account.Rule, wait time.Duration) { told = append(told, fmt.Sprint(r.Kind, " ", wait)) }
	})
	e.verified("ada@example.com") // the day's first
	e.svc.RegisterWithoutPassword(ctx, "bob@example.com", "", from(0))
	max := account.DefaultLimits().SignUpMails.Limit
	for i := 2; i < max; i++ {
		if reg, err := e.svc.RegisterWithoutPassword(ctx, addr(i), "", from(i)); err != nil || reg.Mail == nil {
			t.Fatalf("sign-up %d of %d = %+v, %v", i+1, max, reg, err)
		}
	}
	hashes := e.hashes
	for _, email := range []string{"ada@example.com", "bob@example.com", "free@example.com"} {
		for name, call := range map[string]func() error{
			"Register":                func() error { _, err := e.svc.Register(ctx, email, goodPass, "", from(300)); return err },
			"RegisterWithoutPassword": func() error { _, err := e.svc.RegisterWithoutPassword(ctx, email, "", from(301)); return err },
			"RegisterLater":           func() error { _, err := e.svc.RegisterLater(ctx, email, "", from(302)); return err },
			"ResendVerification":      func() error { _, err := e.svc.ResendVerification(ctx, email, from(303)); return err },
		} {
			if rl := wantLimited(t, call()); !rl.Everyone {
				t.Errorf("%s(%s): not told that it is everyone's limit", name, email)
			}
		}
	}
	if e.user("free@example.com") != nil || e.hashes != hashes {
		t.Error("a full product stored an account or ran scrypt")
	}
	if want := []string{"auth-signup-mails 14h59m0s"}; !slices.Equal(told, want) {
		t.Errorf("OnFull = %q, want %q once", told, want)
	}
	if m := e.run(e.svc.Forgot(ctx, "ada@example.com", ip)); m == nil {
		t.Error("a flood of sign-ups stopped a password reset")
	}

	e.now = time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	if _, err := e.svc.RegisterWithoutPassword(ctx, "free@example.com", "", ip); err != nil {
		t.Errorf("the next day: %v", err)
	}
}

func TestSignUpsPerCaller(t *testing.T) {
	d := account.DefaultLimits()
	e := setup(t, nil)
	// Resends count with registrations. A bad address costs nothing.
	n := 0
	next := func() error {
		n++
		var err error
		if n%2 == 0 {
			_, err = e.svc.RegisterWithoutPassword(ctx, addr(n), "", ip)
		} else {
			_, err = e.svc.ResendVerification(ctx, addr(n), ip)
		}
		return err
	}
	for h := range 3 {
		for range d.SignUpHour.Limit {
			if err := next(); err != nil {
				t.Fatalf("hour %d, sign-up %d: %v", h+1, n, err)
			}
			e.tick()
		}
		if h == 0 {
			if _, err := e.svc.RegisterWithoutPassword(ctx, "not an address", "", ip); err != account.ErrInvalid {
				t.Errorf("a bad address: %v", err)
			}
			if rl := wantLimited(t, next()); rl.Everyone {
				t.Error("one caller's limit is told as everyone's")
			}
			if _, err := e.svc.RegisterWithoutPassword(ctx, "neighbour@example.com", "", from(1)); err != nil {
				t.Errorf("another caller: %v", err)
			}
		}
		e.now = e.now.Add(time.Hour)
	}
	if rl := wantLimited(t, next()); rl.RetryAfter < time.Hour {
		t.Errorf("after %d in a day: again in %v, want tomorrow", d.SignUpDay.Limit, rl.RetryAfter)
	}
}

// One address gets five sign-up mails a day, first and resent together, and
// past that no link is made that nobody receives.
func TestSignUpMailsToOneAddress(t *testing.T) {
	e := setup(t, nil)
	var mails int
	for i := range 8 {
		if i%2 == 0 {
			reg, err := e.svc.RegisterWithoutPassword(ctx, "ada@example.com", "", from(i))
			if err != nil {
				t.Fatal(err)
			}
			if reg.Mail != nil {
				mails++
			}
		} else if e.run(e.svc.ResendVerification(ctx, "ada@example.com", from(i))) != nil {
			mails++
		}
		e.now = e.now.Add(time.Hour)
	}
	if want := account.DefaultLimits().SignUpEmailDay.Limit; mails != want {
		t.Errorf("%d mails to one address, want %d", mails, want)
	}
}

// What a stranger can see of a total must not depend on whether an address has
// an account: each of them takes one, and a full one refuses them alike.
func TestTotalsSayNothingAboutAnAddress(t *testing.T) {
	d := account.DefaultLimits()
	for name, flow := range map[string]struct {
		max  int
		call func(e *env, email, ip string) error
	}{
		"Forgot": {d.ResetMails.Limit, func(e *env, email, ip string) error {
			later, err := e.svc.Forgot(ctx, email, ip)
			if err == nil {
				e.run(later, nil)
			}
			return err
		}},
		"ResendVerification": {d.SignUpMails.Limit, func(e *env, email, ip string) error {
			later, err := e.svc.ResendVerification(ctx, email, ip)
			if err == nil {
				e.run(later, nil)
			}
			return err
		}},
		"RegisterLater": {d.SignUpMails.Limit, func(e *env, email, ip string) error {
			later, err := e.svc.RegisterLater(ctx, email, "", ip)
			if err == nil {
				e.run(later, nil)
			}
			return err
		}},
	} {
		for _, email := range []string{"confirmed@example.com", "waiting@example.com", "nobody@example.com"} {
			e := setup(t, func(c *account.Config) { c.TellOwner = true })
			for _, n := range []account.NewUser{{Email: "confirmed@example.com", Verified: true}, {Email: "waiting@example.com"}} {
				if _, _, err := e.store.CreateUser(ctx, n); err != nil {
					t.Fatal(err)
				}
			}
			for i := range flow.max - 1 {
				if err := flow.call(e, addr(i), from(i)); err != nil {
					t.Fatalf("%s %d of %d: %v", name, i+1, flow.max, err)
				}
			}
			if err := flow.call(e, email, from(200)); err != nil {
				t.Errorf("%s(%s), the last of the day: %v", name, email, err)
			}
			for _, next := range []string{"confirmed@example.com", "nobody2@example.com"} {
				if rl := wantLimited(t, flow.call(e, next, from(201))); !rl.Everyone {
					t.Errorf("%s(%s) after %s: not told that it is everyone's limit", name, next, email)
				}
			}
		}
	}
}

func TestResetsLeaveSignUpsAlone(t *testing.T) {
	e := setup(t, low(func(l *account.Limits) { l.ResetMails.Limit = 1 }))
	e.verified("ada@example.com")
	if e.run(e.svc.Forgot(ctx, "ada@example.com", ip)) == nil {
		t.Fatal("no reset mail")
	}
	_, err := e.svc.Forgot(ctx, "ada@example.com", ip)
	wantLimited(t, err)
	if _, err := e.svc.RegisterWithoutPassword(ctx, "new@example.com", "", ip); err != nil {
		t.Errorf("full resets stopped a sign-up: %v", err)
	}
}

func TestResetsOverADay(t *testing.T) {
	d := account.DefaultLimits()
	e := setup(t, nil)
	e.verified("ada@example.com")
	var toAda int
	for i := range d.ForgotEmailDay.Limit + 3 {
		if e.run(e.svc.Forgot(ctx, "ada@example.com", from(i))) != nil {
			toAda++
		}
		e.now = e.now.Add(time.Hour)
	}
	if toAda != d.ForgotEmailDay.Limit {
		t.Errorf("%d resets to one address in a day, want %d", toAda, d.ForgotEmailDay.Limit)
	}

	e = setup(t, nil)
	for i := range d.ForgotDay.Limit {
		if _, err := e.svc.Forgot(ctx, addr(i), ip); err != nil {
			t.Fatalf("reset %d: %v", i+1, err)
		}
		e.now = e.now.Add(30 * time.Minute)
	}
	_, err := e.svc.Forgot(ctx, "ada@example.com", ip)
	wantLimited(t, err)
}

func TestRegisterLater(t *testing.T) {
	for _, tell := range []bool{false, true} {
		e := setup(t, func(c *account.Config) { c.TellOwner = tell })
		id := e.verified("ada@example.com")
		e.add(id, gmail("s1", "ada@example.com"))
		e.add(id, octocat("7", ""))

		later, err := e.svc.RegisterLater(ctx, " New@example.com ", " Newt ", ip)
		if err != nil {
			t.Fatal(err)
		}
		if e.user("new@example.com") != nil {
			t.Error("the account was made before the answer")
		}
		m := e.run(later, nil)
		if m == nil || m.Kind != account.MailVerify || m.To != "new@example.com" || m.Token == "" || m.Ways != nil {
			t.Fatalf("a free address: %+v", m)
		}
		if u := e.user("new@example.com"); u == nil || u.Verified || u.PasswordHash != "" || e.store.Name(u.ID) != "Newt" {
			t.Errorf("stored %+v", u)
		}

		m = e.run(e.svc.RegisterLater(ctx, "ada@example.com", "", ip))
		if !tell {
			if m != nil {
				t.Errorf("TellOwner off: %+v", m)
			}
			continue
		}
		if m == nil || m.Kind != account.MailAlreadyRegistered || m.To != "ada@example.com" || m.Token != "" ||
			!m.Ways.Password || !slices.Equal(slices.Sorted(slices.Values(m.Ways.Providers)), []string{"github", "google"}) {
			t.Fatalf("a taken address: %+v", m)
		}
	}

	e := setup(t, nil)
	_, err := e.svc.RegisterLater(ctx, "not an address", "", ip)
	wantErr(t, err, account.ErrInvalid)
	e = setup(t, func(c *account.Config) { c.SkipVerification = true })
	_, err = e.svc.RegisterLater(ctx, "ada@example.com", "", ip)
	wantErr(t, err, account.ErrWeakPassword)
}

// The owner of a taken address hears at most three times a day, however it is
// asked and from wherever, and the caller sees no difference.
func TestTakenAddressMails(t *testing.T) {
	e := setup(t, func(c *account.Config) { c.TellOwner = true })
	in, err := e.svc.SignInWithIdentity(ctx, gmail("s1", "ada@example.com"), true)
	if err != nil {
		t.Fatal(err)
	}
	var mails int
	for i := range 5 {
		later, err := e.svc.RegisterLater(ctx, "ada@example.com", "", from(i))
		if i%2 == 1 {
			later, err = e.svc.ResendVerification(ctx, "ada@example.com", from(i))
		}
		if m := e.run(later, err); m != nil {
			mails++
			if m.Kind != account.MailAlreadyRegistered || m.Token != "" || m.Ways.Password || !slices.Equal(m.Ways.Providers, []string{"google"}) {
				t.Errorf("mail %d = %+v, ways %+v", i+1, m, m.Ways)
			}
		}
		e.now = e.now.Add(time.Hour)
	}
	if mails != account.DefaultLimits().TakenEmailDay.Limit {
		t.Errorf("%d mails to the owner, want %d", mails, account.DefaultLimits().TakenEmailDay.Limit)
	}
	if u := e.user("ada@example.com"); u.ID != in.UserID || u.PasswordHash != "" {
		t.Error("signing up with a taken address changed the account")
	}
}

func TestTellOwnerOffSendsNoNewKind(t *testing.T) {
	e := setup(t, nil)
	e.verified("ada@example.com")
	if m := e.run(e.svc.ResendVerification(ctx, "ada@example.com", ip)); m != nil {
		t.Errorf("mail = %+v", m)
	}
}

// A change past a limit is refused before it happens, so each one that
// happens has its notice. A taken address counts as a free one does.
func TestChangesStopAtTheProductsTotal(t *testing.T) {
	e := setup(t, low(func(l *account.Limits) { l.ChangeMails.Limit = 2 }))
	ada, bob := e.verified("ada@example.com"), e.verified("bob@example.com")
	e.add(bob, octocat("7", "")) // the first of the two

	if req, err := e.svc.ChangeEmail(ctx, ada, "bob@example.com", goodPass); err != nil || req.Mail != nil {
		t.Fatalf("a taken address = %+v, %v", req, err)
	}
	for _, email := range []string{"bob@example.com", "new@example.com"} {
		_, err := e.svc.ChangeEmail(ctx, ada, email, goodPass)
		if rl := wantLimited(t, err); !rl.Everyone {
			t.Errorf("%s: not told that it is everyone's limit", email)
		}
	}
	noticeTo, err := e.svc.AddIdentity(ctx, ada, account.AddData(ada), gmail("s1", "ada@example.com"))
	if rl := wantLimited(t, err); !rl.Everyone || noticeTo != "" {
		t.Errorf("AddIdentity = %q, %+v", noticeTo, rl)
	}
	if n := len(e.methods(ada, e.now).Identities); n != 0 {
		t.Error("a refused method is on the account")
	}
	// What is there already, an owner putting a thief out, and signing in go on.
	if _, err := e.svc.AddIdentity(ctx, bob, account.AddData(bob), octocat("7", "")); err != nil {
		t.Errorf("a method that is there: %v", err)
	}
	if to, err := e.svc.RemoveIdentity(ctx, bob, "github", "", account.Proof{SignedInAt: e.now}); err != nil || to != "bob@example.com" {
		t.Errorf("RemoveIdentity = %q, %v", to, err)
	}
	if in, err := e.svc.SignInWithIdentity(ctx, gmail("s1", "ada@example.com"), false); err != nil || in.NoticeTo != "ada@example.com" {
		t.Errorf("SignInWithIdentity = %+v, %v", in, err)
	}
}

func TestChangesPerPerson(t *testing.T) {
	d := account.DefaultLimits()
	e := setup(t, nil)
	id := e.verified("ada@example.com")
	proof := func() account.Proof { return account.Proof{SignedInAt: e.now} }
	for i := range d.ChangeDay.Limit {
		e.add(id, octocat("7", ""))
		if _, err := e.svc.RemoveIdentity(ctx, id, "github", "", proof()); err != nil {
			t.Fatalf("round %d: %v", i+1, err)
		}
		e.now = e.now.Add(time.Hour)
	}
	_, err := e.svc.AddIdentity(ctx, id, account.AddData(id), octocat("7", ""))
	if rl := wantLimited(t, err); rl.Everyone {
		t.Error("one person's limit is told as everyone's")
	}
	// Changes of address come out of the same few, and leave some to others.
	_, err = e.svc.ChangeEmail(ctx, id, "new@example.com", goodPass)
	wantLimited(t, err)
	if d.ChangeDay.Limit*2 > d.ChangeMails.Limit {
		t.Errorf("one person takes %d of the product's %d changes", d.ChangeDay.Limit, d.ChangeMails.Limit)
	}
	other := e.verified("bob@example.com")
	if _, err := e.svc.ChangeEmail(ctx, other, "new@example.com", goodPass); err != nil {
		t.Errorf("another person's change: %v", err)
	}
	// Removing a method and one that joins at a sign-in are never refused.
	// Their notices end after some of them on one day.
	e.now = time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	var told int
	for range d.MethodNoticeDay.Limit {
		in, err := e.svc.SignInWithIdentity(ctx, gmail("s1", "ada@example.com"), false)
		if err != nil {
			t.Fatal(err)
		}
		to, err := e.svc.RemoveIdentity(ctx, id, "google", "", proof())
		if err != nil {
			t.Fatal(err)
		}
		for _, to := range []string{in.NoticeTo, to} {
			if to != "" {
				told++
			}
		}
	}
	if told != d.MethodNoticeDay.Limit {
		t.Errorf("%d notices in a day, want %d", told, d.MethodNoticeDay.Limit)
	}
	if len(e.methods(id, e.now).Identities) != 0 {
		t.Error("a method past the notices was not removed")
	}

	e = setup(t, nil)
	id = e.verified("ada@example.com")
	for i := range d.ChangeDay.Limit {
		if _, err := e.svc.ChangeEmail(ctx, id, addr(i), goodPass); err != nil {
			t.Fatalf("change %d: %v", i+1, err)
		}
		e.now = e.now.Add(time.Hour)
	}
	_, err = e.svc.ChangeEmail(ctx, id, "new@example.com", goodPass)
	wantLimited(t, err)

	e = setup(t, nil)
	id = e.verified("ada@example.com")
	for i := range d.ConfirmOwnerDay.Limit {
		if _, err := e.svc.ConfirmOwner(ctx, id, goodPass, ""); err != nil {
			t.Fatalf("confirmation %d: %v", i+1, err)
		}
		e.now = e.now.Add(time.Hour)
	}
	_, err = e.svc.ConfirmOwner(ctx, id, goodPass, "")
	wantLimited(t, err)
}

// Someone else registered the address a moment ago: it is not confirmed, so
// nobody is told that they have an account there.
func TestRegisterLaterLosesARace(t *testing.T) {
	racing := &racingStore{}
	e := setup(t, func(c *account.Config) { racing.Store = c.Store; c.Store = racing; c.TellOwner = true })
	if m := e.run(e.svc.RegisterLater(ctx, "ada@example.com", "", ip)); m != nil {
		t.Errorf("mail = %+v", m)
	}
}

// downLimits is a limit table that fails for one kind.
type downLimits struct {
	account.LimitStore
	kind string
}

func (s downLimits) Take(ctx context.Context, bucket string, start time.Time, limit int) (bool, error) {
	if strings.HasPrefix(bucket, s.kind+":") {
		return false, errStore
	}
	return s.LimitStore.Take(ctx, bucket, start, limit)
}

func TestNoticesGoOutWhenTheyCannotBeCounted(t *testing.T) {
	now := time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)
	e := setup(t, func(c *account.Config) {
		c.Limiter, _ = account.NewLimiter(downLimits{c.Store.(*accounttest.MemStore), "auth-method-notice-day"},
			[]byte("0123456789abcdef"), func() time.Time { return now })
	})
	id := e.verified("ada@example.com")
	in, err := e.svc.SignInWithIdentity(ctx, gmail("s1", "ada@example.com"), false)
	if err != nil || in.NoticeTo != "ada@example.com" {
		t.Errorf("SignInWithIdentity = %+v, %v", in, err)
	}
	to, err := e.svc.RemoveIdentity(ctx, id, "google", "", account.Proof{SignedInAt: e.now})
	if err != nil || to != "ada@example.com" {
		t.Errorf("RemoveIdentity = %q, %v", to, err)
	}
}

// A full total refuses also an address that is over its own limit: a quiet
// answer there would tell that somebody asked for that address before.
func TestTotalComesBeforeTheAddressesOwnLimit(t *testing.T) {
	d := account.DefaultLimits()
	for name, flow := range map[string]struct {
		max  int
		set  func(*account.Limits, int)
		call func(e *env, ip string) error
	}{
		"Forgot": {d.ForgotEmail.Limit, func(l *account.Limits, n int) { l.ResetMails.Limit = n }, func(e *env, ip string) error {
			_, err := e.svc.Forgot(ctx, "ada@example.com", ip)
			return err
		}},
		"ResendVerification": {d.VerifyResendEmail.Limit, func(l *account.Limits, n int) { l.SignUpMails.Limit = n }, func(e *env, ip string) error {
			_, err := e.svc.ResendVerification(ctx, "ada@example.com", ip)
			return err
		}},
	} {
		e := setup(t, low(func(l *account.Limits) { flow.set(l, flow.max) }))
		for i := range flow.max {
			if err := flow.call(e, from(i)); err != nil {
				t.Fatal(err)
			}
		}
		if rl := wantLimited(t, flow.call(e, from(200))); !rl.Everyone {
			t.Errorf("%s: not told that it is everyone's limit", name)
		}
	}
}

// noIdentities is a store that can't list how an account signs in.
type noIdentities struct{ account.Store }

func (noIdentities) Identities(context.Context, string) ([]account.LinkedIdentity, error) {
	return nil, errStore
}

// The reset mail says how the account signs in (Product Kit lyjq): a person
// with only Google took "reset your password" for their address being refused.
func TestResetMailSaysHowTheAccountSignsIn(t *testing.T) {
	e := setup(t, nil)
	google := e.viaGoogle("s1", "ada@example.com")
	e.add(google, octocat("7", ""))
	e.verified("bob@example.com")
	e.withAdded("s2", "cy@example.com", "cy@work.example")
	if _, err := e.svc.RegisterWithoutPassword(ctx, "dee@example.com", "", ip); err != nil {
		t.Fatal(err)
	}
	n := 0
	for email, want := range map[string]account.Ways{
		"ada@example.com": {Providers: []string{"github", "google"}},
		"bob@example.com": {Password: true},
		"cy@work.example": {Providers: []string{"google"}, Password: true},
		"dee@example.com": {}, // never confirmed: no way in yet
	} {
		n++
		m := e.run(e.svc.Forgot(ctx, email, from(n)))
		if m == nil || m.Kind != account.MailReset || m.To != email || m.Token == "" || m.Ways == nil {
			t.Errorf("%s: mail = %+v", email, m)
			continue
		}
		if got := slices.Sorted(slices.Values(m.Ways.Providers)); m.Ways.Password != want.Password || !slices.Equal(got, want.Providers) {
			t.Errorf("%s: ways = %+v, want %+v", email, m.Ways, want)
		}
	}
	if m := e.run(e.svc.Forgot(ctx, "nobody@example.com", ip)); m != nil {
		t.Errorf("an unknown address: %+v", m)
	}
	// Adding one's own address sends the same mail.
	if _, m := e.addEmail(google, "ada@example.com"); m == nil || m.Kind != account.MailReset || m.Ways == nil || m.Ways.Password || len(m.Ways.Providers) != 2 {
		t.Errorf("adding the account's own address: %+v", m)
	}
}

func TestResetMailGoesOutWithoutItsWays(t *testing.T) {
	e := setup(t, func(c *account.Config) { c.Store = noIdentities{c.Store} })
	e.verified("ada@example.com")
	if m := e.run(e.svc.Forgot(ctx, "ada@example.com", ip)); m == nil || m.Kind != account.MailReset || m.Token == "" || m.Ways != nil {
		t.Errorf("mail = %+v", m)
	}
}
