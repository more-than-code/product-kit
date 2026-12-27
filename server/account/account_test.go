package account_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/account"
	"github.com/more-than-code/product-kit/server/account/accounttest"
	"github.com/more-than-code/product-kit/server/password"
	"github.com/more-than-code/product-kit/server/session"
	"github.com/more-than-code/product-kit/server/session/sessiontest"
	"github.com/more-than-code/product-kit/server/token"
)

const (
	ip       = "203.0.113.7"
	goodPass = "a good password"
)

var ctx = context.Background()

type env struct {
	t        *testing.T
	svc      *account.Service
	store    *accounttest.MemStore
	sessions *session.Manager
	now      time.Time
	hashes   int // scrypt runs: Hash and Verify calls
}

// fakeHash stands in for scrypt: tests count the calls instead of timing.
func fakeHash(plain string) string { return "fake:" + plain }

func setup(t *testing.T, mut func(*account.Config)) *env {
	t.Helper()
	e := &env{t: t, now: time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)}
	clock := func() time.Time { return e.now }
	sessStore := sessiontest.NewMemStore()
	e.store = accounttest.NewMemStore(sessStore)
	var err error
	e.sessions, err = session.New(session.Config{Store: sessStore, Prefix: "ttk_", Now: clock})
	if err != nil {
		t.Fatal(err)
	}
	limiter, err := account.NewLimiter(e.store, []byte("0123456789abcdef-test-salt"), clock)
	if err != nil {
		t.Fatal(err)
	}
	c := account.Config{Store: e.store, Limiter: limiter, LinkPrefix: "tte_", Now: clock}
	if mut != nil {
		mut(&c)
	}
	e.svc, err = account.New(c)
	if err != nil {
		t.Fatal(err)
	}
	e.svc.SetHasher(
		func(plain string) (string, error) { e.hashes++; return fakeHash(plain), nil },
		func(plain, stored string) bool { e.hashes++; return stored != "" && stored == fakeHash(plain) },
	)
	return e
}

func (e *env) user(email string) *account.User {
	e.t.Helper()
	u, err := e.store.UserByEmail(ctx, email)
	if err != nil {
		e.t.Fatal(err)
	}
	return u
}

// verified registers an address and confirms its link.
func (e *env) verified(email string) string {
	e.t.Helper()
	reg, err := e.svc.Register(ctx, email, goodPass, "", ip)
	if err != nil || reg.Mail == nil {
		e.t.Fatalf("Register(%s) = %+v, %v", email, reg, err)
	}
	if _, err := e.svc.ConfirmRegistration(ctx, reg.Mail.Token, goodPass, ip); err != nil {
		e.t.Fatalf("ConfirmRegistration: %v", err)
	}
	e.tick()
	return reg.UserID
}

// tick moves to the next minute, so per-minute limits start over.
func (e *env) tick() { e.now = e.now.Add(time.Minute) }

func (e *env) session(userID string) (plain string) {
	e.t.Helper()
	plain, err := e.sessions.Issue(ctx, userID, session.IssueOptions{TTL: 30 * 24 * time.Hour})
	if err != nil {
		e.t.Fatal(err)
	}
	return plain
}

func (e *env) live(plain string) *session.Session {
	e.t.Helper()
	r := newBearer(plain)
	s, err := e.sessions.Resolve(ctx, r)
	if err != nil {
		e.t.Fatal(err)
	}
	return s
}

func wantErr(t *testing.T, err error, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Fatalf("error = %v, want %v", err, want)
	}
}

func wantLimited(t *testing.T, err error) *account.RateLimited {
	t.Helper()
	var rl *account.RateLimited
	if !errors.As(err, &rl) {
		t.Fatalf("error = %v, want *RateLimited", err)
	}
	return rl
}

// run takes a flow's Later, runs it as the product does after its answer,
// and returns the mail to send.
func (e *env) run(later account.Later, err error) *account.Mail {
	e.t.Helper()
	if err != nil || later == nil {
		e.t.Fatalf("flow = %v, later nil: %v", err, later == nil)
	}
	mail, err := later(ctx)
	if err != nil {
		e.t.Fatal(err)
	}
	return mail
}

func TestNewChecksConfig(t *testing.T) {
	store := accounttest.NewMemStore(sessiontest.NewMemStore())
	limiter, _ := account.NewLimiter(store, []byte("0123456789abcdef"), nil)
	for name, c := range map[string]account.Config{
		"no store":   {Limiter: limiter, LinkPrefix: "tte_"},
		"no limiter": {Store: store, LinkPrefix: "tte_"},
		"no prefix":  {Store: store, Limiter: limiter},
	} {
		if _, err := account.New(c); err == nil {
			t.Errorf("%s: New succeeded", name)
		}
	}
	if _, err := account.NewLimiter(store, []byte("short"), nil); err == nil {
		t.Error("NewLimiter accepted a short salt")
	}
	if _, err := account.NewLimiter(nil, []byte("0123456789abcdef"), nil); err == nil {
		t.Error("NewLimiter accepted a nil store")
	}
}

func TestNormalEmail(t *testing.T) {
	for raw, want := range map[string]string{
		"  Ada@Example.COM ":    "ada@example.com",
		"a.b+c@sub.example.org": "a.b+c@sub.example.org",
		// As JavaScript's trim(): U+FEFF is white space.
		"\ufeffSam@Example.com\ufeff": "sam@example.com",
		// U+212A KELVIN SIGN lower-cases to "k" in JavaScript too.
		"\u212Aate@example.com": "kate@example.com",
	} {
		if got, ok := account.NormalEmail(raw); !ok || got != want {
			t.Errorf("NormalEmail(%q) = %q, %v", raw, got, ok)
		}
	}
	for _, raw := range []string{
		"", "ada", "ada@", "@example.com", "ada@example", "ada@-example.com", "ada@example..com",
		"Ada <ada@example.com>", "a@example.com,b@example.com", "a b@example.com", "\"a\"@example.com",
		"a@example.com\nbcc:x@example.com", strings.Repeat("a", 320) + "@example.com",
		// JavaScript lower-cases "İ" to "i\u0307", which the pattern refuses,
		// and its trim() leaves U+0085 in place.
		"\u0130nfo@example.com", "\u0085ada@example.com",
	} {
		if got, ok := account.NormalEmail(raw); ok {
			t.Errorf("NormalEmail(%q) accepted as %q", raw, got)
		}
	}
}

// The stored name is Node's raw.trim().slice(0, 200) || local part, as
// node-pg sent it to Postgres (a halved surrogate pair as U+FFFD).
func TestDisplayName(t *testing.T) {
	for _, c := range []struct{ raw, want string }{
		{"\ufeff Ada \u3000", "Ada"},
		{"\u0085Ada", "\u0085Ada"},
		{"  ", "ada"},
		{strings.Repeat("a", 199) + "\U0001F600b", strings.Repeat("a", 199) + "\uFFFD"},
		{strings.Repeat("a", 198) + "\U0001F600b", strings.Repeat("a", 198) + "\U0001F600"},
		{strings.Repeat("\U0001F600", 150), strings.Repeat("\U0001F600", 100)},
		{strings.Repeat("é", 250), strings.Repeat("é", 200)},
	} {
		if got := account.DisplayName(c.raw, "ada@example.com"); got != c.want {
			t.Errorf("displayName(%q) = %q, want %q", c.raw, got, c.want)
		}
	}
}

func TestRegisterAndConfirm(t *testing.T) {
	e := setup(t, nil)
	reg, err := e.svc.Register(ctx, " Ada@Example.com ", goodPass, "  Ada L.  ", ip)
	if err != nil {
		t.Fatal(err)
	}
	if reg.Email != "ada@example.com" || reg.SignedIn || reg.Mail == nil {
		t.Fatalf("registration = %+v", reg)
	}
	if reg.Mail.Kind != account.MailVerify || reg.Mail.To != "ada@example.com" || !token.WellFormed(reg.Mail.Token, "tte_") {
		t.Fatalf("mail = %+v", reg.Mail)
	}
	u := e.user("ada@example.com")
	if u == nil || u.Verified || u.ID != reg.UserID || e.store.Name(u.ID) != "Ada L." {
		t.Fatalf("stored user = %+v, name %q", u, e.store.Name(reg.UserID))
	}
	if strings.Contains(u.PasswordHash, goodPass) && !strings.HasPrefix(u.PasswordHash, "fake:") {
		t.Fatal("the password was stored unhashed")
	}

	// Not yet: the address is unproven.
	_, err = e.svc.SignIn(ctx, "ada@example.com", goodPass, ip)
	wantErr(t, err, account.ErrEmailUnverified)

	old := e.session(reg.UserID)
	done, err := e.svc.ConfirmRegistration(ctx, reg.Mail.Token, goodPass, ip)
	if err != nil {
		t.Fatal(err)
	}
	if done.Purpose != account.PurposeVerify || done.UserID != reg.UserID || done.Email != "ada@example.com" || done.NoticeTo != "" {
		t.Fatalf("confirmed = %+v", done)
	}
	if !e.user("ada@example.com").Verified {
		t.Fatal("the account is not verified after its link")
	}
	if e.live(old) != nil {
		t.Error("a session from before the confirmation survived")
	}
	_, err = e.svc.ConfirmLink(ctx, reg.Mail.Token, ip)
	wantErr(t, err, account.ErrInvalidToken)
	_, err = e.svc.ConfirmRegistration(ctx, reg.Mail.Token, goodPass, ip)
	wantErr(t, err, account.ErrInvalidToken)

	if id, err := e.svc.SignIn(ctx, "ADA@example.com", goodPass, ip); err != nil || id != reg.UserID {
		t.Fatalf("SignIn = %q, %v", id, err)
	}
}

func TestRegisterRefusals(t *testing.T) {
	e := setup(t, nil)
	_, err := e.svc.Register(ctx, "not an address", goodPass, "", ip)
	wantErr(t, err, account.ErrInvalid)
	_, err = e.svc.Register(ctx, "ada@example.com", "too short", "", ip)
	wantErr(t, err, account.ErrWeakPassword)
	_, err = e.svc.Register(ctx, "ada@example.com", strings.Repeat("a", password.MaxLength+1), "", ip)
	wantErr(t, err, account.ErrWeakPassword)
	if e.user("ada@example.com") != nil || e.hashes != 0 {
		t.Fatal("a refused registration stored a user or ran scrypt")
	}

	e.verified("ada@example.com")
	before := e.hashes
	_, err = e.svc.Register(ctx, "ada@example.com", "another password", "", ip)
	wantErr(t, err, account.ErrEmailTaken)
	if n := e.hashes - before; n != 1 {
		t.Errorf("a taken address ran scrypt %d times, want 1 as for a free one", n)
	}

	// The name defaults to the local part and is cut to 200 characters.
	reg, err := e.svc.Register(ctx, "bob@example.com", goodPass, "", ip)
	if err != nil || e.store.Name(reg.UserID) != "bob" {
		t.Fatalf("default name %q, %v", e.store.Name(reg.UserID), err)
	}
	reg, err = e.svc.Register(ctx, "cy@example.com", goodPass, strings.Repeat("é", 300), ip)
	if err != nil || e.store.Name(reg.UserID) != strings.Repeat("é", 200) {
		t.Fatalf("long name kept as %d bytes, %v", len(e.store.Name(reg.UserID)), err)
	}
}

// Registering an unverified address again changes nothing on the account;
// each registration's name travels on its own link.
func TestReRegistrationChangesNothingUntilConfirmed(t *testing.T) {
	e := setup(t, nil)
	stranger, err := e.svc.Register(ctx, "ada@example.com", "the stranger's password", "Stranger", ip)
	if err != nil {
		t.Fatal(err)
	}
	before := *e.user("ada@example.com")
	owner, err := e.svc.Register(ctx, "ada@example.com", "the owner's password", "Ada", ip)
	if err != nil {
		t.Fatal(err)
	}
	if owner.UserID != stranger.UserID {
		t.Fatal("a second account was made for one address")
	}
	if after := *e.user("ada@example.com"); after != before || e.store.Name(after.ID) != "Stranger" {
		t.Fatalf("the second registration changed the account: %+v", after)
	}

	if _, err := e.svc.ConfirmRegistration(ctx, owner.Mail.Token, "the owner's password", ip); err != nil {
		t.Fatal(err)
	}
	if e.store.Name(owner.UserID) != "Ada" {
		t.Errorf("name after confirming = %q", e.store.Name(owner.UserID))
	}
	if _, err := e.svc.SignIn(ctx, "ada@example.com", "the owner's password", ip); err != nil {
		t.Errorf("the confirmer's own password does not sign in: %v", err)
	}
	_, err = e.svc.SignIn(ctx, "ada@example.com", "the stranger's password", ip)
	wantErr(t, err, account.ErrInvalidCredentials)
	// The stranger's link died with the confirmation.
	_, err = e.svc.ConfirmLink(ctx, stranger.Mail.Token, ip)
	wantErr(t, err, account.ErrInvalidToken)
}

// No password from a registration signs in once a link is confirmed, whoever
// registered and whichever call confirmed it.
func TestConfirmingNeverKeepsARegisteredPassword(t *testing.T) {
	const registered, chosen = "the registered password", "the confirmer's password"
	links := map[string]func(e *env) string{
		"the registration's own link": func(e *env) string {
			reg, err := e.svc.Register(ctx, "ada@example.com", registered, "Ada", ip)
			if err != nil {
				t.Fatal(err)
			}
			return reg.Mail.Token
		},
		"a resent link": func(e *env) string {
			if _, err := e.svc.Register(ctx, "ada@example.com", registered, "Ada", ip); err != nil {
				t.Fatal(err)
			}
			return e.run(e.svc.ResendVerification(ctx, "ada@example.com", ip)).Token
		},
	}
	for name, link := range links {
		t.Run(name+", with a password", func(t *testing.T) {
			e := setup(t, nil)
			tok := link(e)
			old := e.session(e.user("ada@example.com").ID)

			// A weak password does not use the link up.
			_, err := e.svc.ConfirmRegistration(ctx, tok, "too short", ip)
			wantErr(t, err, account.ErrWeakPassword)

			done, err := e.svc.ConfirmRegistration(ctx, tok, chosen, ip)
			if err != nil || done.Purpose != account.PurposeVerify || done.Email != "ada@example.com" {
				t.Fatalf("ConfirmRegistration = %+v, %v", done, err)
			}
			if e.live(old) != nil {
				t.Error("a session from before the confirmation survived")
			}
			if got := e.store.Name(done.UserID); got != "Ada" {
				t.Errorf("name = %q", got)
			}
			_, err = e.svc.SignIn(ctx, "ada@example.com", registered, ip)
			wantErr(t, err, account.ErrInvalidCredentials)
			if id, err := e.svc.SignIn(ctx, "ada@example.com", chosen, ip); err != nil || id != done.UserID {
				t.Errorf("the confirmer's password: %q, %v", id, err)
			}
		})
		t.Run(name+", without one", func(t *testing.T) {
			e := setup(t, nil)
			if _, err := e.svc.ConfirmLink(ctx, link(e), ip); err != nil {
				t.Fatal(err)
			}
			if u := e.user("ada@example.com"); !u.Verified || u.PasswordHash != "" {
				t.Fatalf("after confirming: %+v", u)
			}
			_, err := e.svc.SignIn(ctx, "ada@example.com", registered, ip)
			wantErr(t, err, account.ErrInvalidCredentials)
			// The owner then sets a password by a reset link.
			mail := e.run(e.svc.Forgot(ctx, "ada@example.com", ip))
			if _, err := e.svc.Reset(ctx, mail.Token, chosen, ip); err != nil {
				t.Fatal(err)
			}
			if _, err := e.svc.SignIn(ctx, "ada@example.com", chosen, ip); err != nil {
				t.Errorf("after the reset: %v", err)
			}
		})
	}
}

// ConfirmRegistration takes verify links only, and leaves others usable.
func TestConfirmRegistrationRefusesOtherLinks(t *testing.T) {
	e := setup(t, nil)
	id := e.verified("ada@example.com")
	change, err := e.svc.ChangeEmail(ctx, id, "new@example.com", goodPass)
	if err != nil {
		t.Fatal(err)
	}
	reset := e.run(e.svc.Forgot(ctx, "ada@example.com", ip))
	for name, tok := range map[string]string{
		"change of email": change.Mail.Token, "reset": reset.Token, "unknown": token.New("tte_"), "empty": "",
	} {
		_, err := e.svc.ConfirmRegistration(ctx, tok, "another password", ip)
		if !errors.Is(err, account.ErrInvalidToken) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if u := e.user("ada@example.com"); u == nil || u.PasswordHash != fakeHash(goodPass) {
		t.Fatalf("a refused link changed the account: %+v", u)
	}
	if _, err := e.svc.InspectReset(ctx, reset.Token, ip); err != nil {
		t.Errorf("the reset link was used up: %v", err)
	}
	if done, err := e.svc.ConfirmEmailChange(ctx, id, "", change.Mail.Token, ip); err != nil || done.Email != "new@example.com" {
		t.Errorf("the change-of-email link was used up: %+v, %v", done, err)
	}

	// It shares ConfirmLink's per-IP limit.
	e.tick()
	for range account.DefaultLimits().Verify.Limit {
		e.svc.ConfirmRegistration(ctx, "", goodPass, ip)
	}
	_, err = e.svc.ConfirmRegistration(ctx, "", goodPass, ip)
	wantLimited(t, err)
	_, err = e.svc.ConfirmLink(ctx, "", ip)
	wantLimited(t, err)
}

// A sign-up page that asks for no password: the account has none until the
// person who opens the link chooses one.
func TestRegisterWithoutPassword(t *testing.T) {
	e := setup(t, nil)
	reg, err := e.svc.RegisterWithoutPassword(ctx, " Ada@Example.com ", "  Ada L.  ", ip)
	if err != nil {
		t.Fatal(err)
	}
	if reg.Email != "ada@example.com" || reg.SignedIn || reg.Mail == nil || reg.Mail.Kind != account.MailVerify || reg.Mail.To != "ada@example.com" {
		t.Fatalf("registration = %+v", reg)
	}
	if u := e.user("ada@example.com"); u == nil || u.ID != reg.UserID || u.Verified || u.PasswordHash != "" || e.store.Name(u.ID) != "Ada L." {
		t.Fatalf("stored user = %+v", u)
	}
	if e.hashes != 0 {
		t.Errorf("scrypt ran %d times with nothing to hash", e.hashes)
	}

	// No password signs in, the empty one included, and the answer does not
	// say that the account exists.
	for _, plain := range []string{"", goodPass} {
		_, err = e.svc.SignIn(ctx, "ada@example.com", plain, ip)
		wantErr(t, err, account.ErrInvalidCredentials)
	}

	// Registering again changes nothing on the account; its name is its link's.
	again, err := e.svc.RegisterWithoutPassword(ctx, "ada@example.com", "Ada Again", ip)
	if err != nil || again.UserID != reg.UserID || e.store.Name(reg.UserID) != "Ada L." {
		t.Fatalf("again = %+v, %v, name %q", again, err, e.store.Name(reg.UserID))
	}
	_, err = e.svc.ConfirmRegistration(ctx, again.Mail.Token, "short", ip)
	wantErr(t, err, account.ErrWeakPassword)
	done, err := e.svc.ConfirmRegistration(ctx, again.Mail.Token, goodPass, ip)
	if err != nil || done.UserID != reg.UserID || e.store.Name(reg.UserID) != "Ada Again" {
		t.Fatalf("confirmed = %+v, %v, name %q", done, err, e.store.Name(reg.UserID))
	}
	if id, err := e.svc.SignIn(ctx, "ada@example.com", goodPass, ip); err != nil || id != reg.UserID {
		t.Fatalf("SignIn = %q, %v", id, err)
	}

	_, err = e.svc.RegisterWithoutPassword(ctx, "ada@example.com", "", ip)
	wantErr(t, err, account.ErrEmailTaken)
	if u := e.user("ada@example.com"); u.PasswordHash != fakeHash(goodPass) || !u.Verified {
		t.Errorf("a refused registration changed the account: %+v", u)
	}
	_, err = e.svc.RegisterWithoutPassword(ctx, "not an address", "", ip)
	wantErr(t, err, account.ErrInvalid)
}

// It never removes the password an unverified account already has.
func TestRegisterWithoutPasswordKeepsAnEarlierRegistration(t *testing.T) {
	e := setup(t, nil)
	if _, err := e.svc.Register(ctx, "ada@example.com", goodPass, "Ada", ip); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.RegisterWithoutPassword(ctx, "ada@example.com", "Other", ip); err != nil {
		t.Fatal(err)
	}
	if u := e.user("ada@example.com"); u.PasswordHash != fakeHash(goodPass) || u.Verified || e.store.Name(u.ID) != "Ada" {
		t.Errorf("the account changed before any confirmation: %+v, name %q", u, e.store.Name(u.ID))
	}
}

// Both registrations count toward the same limits, so neither is a way round
// the other's.
func TestRegisterWithoutPasswordSharesRegistersLimits(t *testing.T) {
	e := setup(t, nil)
	for i := range 4 {
		reg, err := e.svc.RegisterWithoutPassword(ctx, "ada@example.com", "", ip)
		if err != nil || (reg.Mail != nil) != (i < account.DefaultLimits().RegisterEmail.Limit) {
			t.Fatalf("registration %d = %+v, %v", i+1, reg, err)
		}
	}
	if reg, err := e.svc.Register(ctx, "ada@example.com", goodPass, "", ip); err != nil || reg.Mail != nil {
		t.Fatalf("Register mailed an address over its limit: %+v, %v", reg, err)
	}
	for range account.DefaultLimits().Register.Limit - 5 {
		e.svc.RegisterWithoutPassword(ctx, "x", "", ip)
	}
	_, err := e.svc.RegisterWithoutPassword(ctx, "bob@example.com", "", ip)
	wantLimited(t, err)
	_, err = e.svc.Register(ctx, "bob@example.com", goodPass, "", ip)
	wantLimited(t, err)
}

func TestInspectVerify(t *testing.T) {
	e := setup(t, nil)
	reg, err := e.svc.RegisterWithoutPassword(ctx, "ada@example.com", "Ada", ip)
	if err != nil {
		t.Fatal(err)
	}
	resent := e.run(e.svc.ResendVerification(ctx, "ada@example.com", ip))
	for name, tok := range map[string]string{"first": reg.Mail.Token, "resent": resent.Token} {
		if email, err := e.svc.InspectVerify(ctx, tok, ip); err != nil || email != "ada@example.com" {
			t.Errorf("%s link: InspectVerify = %q, %v", name, email, err)
		}
	}
	if u := e.user("ada@example.com"); u.Verified {
		t.Error("looking at the link proved the address")
	}
	if _, err := e.svc.ConfirmRegistration(ctx, reg.Mail.Token, goodPass, ip); err != nil {
		t.Fatalf("the link was used up by looking at it: %v", err)
	}

	late, err := e.svc.RegisterWithoutPassword(ctx, "late@example.com", "", ip)
	if err != nil {
		t.Fatal(err)
	}
	e.now = e.now.Add(account.VerifyTTL)
	change, err := e.svc.ChangeEmail(ctx, reg.UserID, "new@example.com", goodPass)
	if err != nil {
		t.Fatal(err)
	}
	reset := e.run(e.svc.Forgot(ctx, "ada@example.com", ip))
	for name, tok := range map[string]string{
		"used": reg.Mail.Token, "voided by the confirmation": resent.Token, "expired": late.Mail.Token,
		"change of email": change.Mail.Token, "reset": reset.Token, "unknown": token.New("tte_"), "empty": "",
	} {
		if email, err := e.svc.InspectVerify(ctx, tok, ip); !errors.Is(err, account.ErrInvalidToken) || email != "" {
			t.Errorf("%s link: InspectVerify = %q, %v", name, email, err)
		}
	}
	if _, err := e.svc.InspectReset(ctx, late.Mail.Token, ip); !errors.Is(err, account.ErrInvalidToken) {
		t.Errorf("InspectReset on a sign-up link: %v", err)
	}

	// It shares the confirm's per-IP limit.
	e.tick()
	for range account.DefaultLimits().Verify.Limit {
		e.svc.InspectVerify(ctx, "", ip)
	}
	_, err = e.svc.InspectVerify(ctx, "", ip)
	wantLimited(t, err)
	_, err = e.svc.ConfirmRegistration(ctx, "", goodPass, ip)
	wantLimited(t, err)
}

func TestRegisterLimits(t *testing.T) {
	e := setup(t, nil)
	// Three sign-up mails an hour to one address; then the same answer, no mail.
	for i := range 4 {
		reg, err := e.svc.Register(ctx, "ada@example.com", goodPass, "", ip)
		if err != nil {
			t.Fatalf("registration %d: %v", i+1, err)
		}
		if (reg.Mail != nil) != (i < 3) {
			t.Fatalf("registration %d: mail %v", i+1, reg.Mail != nil)
		}
	}
	// Ten registrations a minute from one IP.
	for i := range 6 {
		if _, err := e.svc.Register(ctx, "x", goodPass, "", ip); !errors.Is(err, account.ErrInvalid) {
			t.Fatalf("attempt %d: %v", i+5, err)
		}
	}
	_, err := e.svc.Register(ctx, "bob@example.com", goodPass, "", ip)
	rl := wantLimited(t, err)
	if rl.RetryAfter != time.Minute {
		t.Errorf("RetryAfter = %v, want the whole minute left", rl.RetryAfter)
	}
	if e.user("bob@example.com") != nil {
		t.Error("a rate-limited registration stored a user")
	}
	if _, err := e.svc.Register(ctx, "bob@example.com", goodPass, "", "198.51.100.1"); err != nil {
		t.Errorf("another IP is limited too: %v", err)
	}
	e.now = e.now.Add(30*time.Second + 400*time.Millisecond)
	_, err = e.svc.Register(ctx, "cy@example.com", goodPass, "", ip)
	if rl := wantLimited(t, err); rl.RetryAfter != 30*time.Second {
		t.Errorf("RetryAfter = %v, want 30s (rounded up to a whole second)", rl.RetryAfter)
	}
}

func TestSkipVerification(t *testing.T) {
	e := setup(t, func(c *account.Config) { c.SkipVerification = true })
	reg, err := e.svc.Register(ctx, "ada@example.com", goodPass, "", ip)
	if err != nil || !reg.SignedIn || reg.Mail != nil {
		t.Fatalf("registration = %+v, %v", reg, err)
	}
	if !e.user("ada@example.com").Verified {
		t.Error("the account is not verified")
	}
	_, err = e.svc.Register(ctx, "ada@example.com", goodPass, "", ip)
	wantErr(t, err, account.ErrEmailTaken)
	if id, err := e.svc.SignIn(ctx, "ada@example.com", goodPass, ip); err != nil || id != reg.UserID {
		t.Errorf("SignIn = %q, %v", id, err)
	}
}

// Without verification no link follows, so an account with no password could
// never be signed in to again.
func TestSkipVerificationNeedsAPassword(t *testing.T) {
	e := setup(t, func(c *account.Config) { c.SkipVerification = true })
	_, err := e.svc.RegisterWithoutPassword(ctx, "ada@example.com", "", ip)
	wantErr(t, err, account.ErrWeakPassword)
	if e.user("ada@example.com") != nil {
		t.Error("a refused registration stored a user")
	}
}

func TestConfirmLinkRefusesBadTokens(t *testing.T) {
	e := setup(t, nil)
	reg, _ := e.svc.Register(ctx, "ada@example.com", goodPass, "", ip)
	for name, tok := range map[string]string{
		"empty":            "",
		"unknown":          token.New("tte_"),
		"short":            "tte_abc",
		"another prefix":   strings.Replace(reg.Mail.Token, "tte_", "ttk_", 1),
		"no prefix":        strings.TrimPrefix(reg.Mail.Token, "tte_"),
		"trailing garbage": reg.Mail.Token + "x",
		"huge":             "tte_" + strings.Repeat("a", 1<<16),
	} {
		_, err := e.svc.ConfirmLink(ctx, tok, ip)
		if !errors.Is(err, account.ErrInvalidToken) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// Expired at its lifetime's end.
	e.now = e.now.Add(account.VerifyTTL)
	_, err := e.svc.ConfirmLink(ctx, reg.Mail.Token, ip)
	wantErr(t, err, account.ErrInvalidToken)

	// A reset link is not a verify link.
	e.verified("bob@example.com")
	mail := e.run(e.svc.Forgot(ctx, "bob@example.com", ip))
	_, err = e.svc.ConfirmLink(ctx, mail.Token, ip)
	wantErr(t, err, account.ErrInvalidToken)
	if _, err := e.svc.InspectReset(ctx, mail.Token, ip); err != nil {
		t.Errorf("the reset link was used up by ConfirmLink: %v", err)
	}
}

func TestResendVerification(t *testing.T) {
	e := setup(t, nil)
	e.verified("verified@example.com")
	reg, _ := e.svc.Register(ctx, "ada@example.com", "the stranger's password", "", ip)

	for _, email := range []string{"nobody@example.com", "verified@example.com", "not an address"} {
		if mail := e.run(e.svc.ResendVerification(ctx, email, ip)); mail != nil {
			t.Errorf("%s: a mail to send: %+v", email, mail)
		}
	}
	mail := e.run(e.svc.ResendVerification(ctx, "Ada@example.com", ip))
	if mail == nil || mail.Kind != account.MailVerify || mail.To != "ada@example.com" || mail.Token == reg.Mail.Token {
		t.Fatalf("mail = %+v", mail)
	}

	// A resent link carries no registration: the stored password, which may
	// be a stranger's, is cleared.
	if _, err := e.svc.ConfirmLink(ctx, mail.Token, ip); err != nil {
		t.Fatal(err)
	}
	if u := e.user("ada@example.com"); !u.Verified || u.PasswordHash != "" {
		t.Fatalf("after confirming a resent link: %+v", u)
	}
	_, err := e.svc.SignIn(ctx, "ada@example.com", "the stranger's password", ip)
	wantErr(t, err, account.ErrInvalidCredentials)

	// Three resends an hour per address, refused silently.
	e.svc.Register(ctx, "bob@example.com", goodPass, "", ip)
	for i := range 4 {
		e.tick()
		mail := e.run(e.svc.ResendVerification(ctx, "bob@example.com", ip))
		if (mail != nil) != (i < 3) {
			t.Fatalf("resend %d: mail %v", i+1, mail != nil)
		}
	}
}

func TestForgotInspectReset(t *testing.T) {
	e := setup(t, nil)
	id := e.verified("ada@example.com")
	sess := e.session(id)

	for _, email := range []string{"nobody@example.com", "not an address"} {
		if mail := e.run(e.svc.Forgot(ctx, email, "198.51.100.9")); mail != nil {
			t.Errorf("%s: a mail to send: %+v", email, mail)
		}
	}
	first := e.run(e.svc.Forgot(ctx, "ada@example.com", ip))
	if first == nil || first.Kind != account.MailReset || first.To != "ada@example.com" {
		t.Fatalf("mail = %+v", first)
	}
	second := e.run(e.svc.Forgot(ctx, "ada@example.com", ip))
	_, err := e.svc.InspectReset(ctx, first.Token, ip)
	wantErr(t, err, account.ErrInvalidToken) // voided by the newer link
	email, err := e.svc.InspectReset(ctx, second.Token, ip)
	if err != nil || email != "ada@example.com" {
		t.Fatalf("InspectReset = %q, %v", email, err)
	}

	// A pending change of email, perhaps started from a stolen session.
	change, err := e.svc.ChangeEmail(ctx, id, "thief@example.com", goodPass)
	if err != nil {
		t.Fatal(err)
	}

	// A weak password does not burn the link.
	_, err = e.svc.Reset(ctx, second.Token, "short", ip)
	wantErr(t, err, account.ErrWeakPassword)
	got, err := e.svc.Reset(ctx, second.Token, "a brand new password", ip)
	if err != nil || got != id {
		t.Fatalf("Reset = %q, %v", got, err)
	}
	if e.live(sess) != nil {
		t.Error("a session survived the reset")
	}
	_, err = e.svc.ConfirmEmailChange(ctx, id, "", change.Mail.Token, ip)
	wantErr(t, err, account.ErrInvalidToken)
	_, err = e.svc.Reset(ctx, second.Token, "yet another password", ip)
	wantErr(t, err, account.ErrInvalidToken)
	_, err = e.svc.SignIn(ctx, "ada@example.com", goodPass, ip)
	wantErr(t, err, account.ErrInvalidCredentials)
	if _, err := e.svc.SignIn(ctx, "ada@example.com", "a brand new password", ip); err != nil {
		t.Errorf("the new password does not sign in: %v", err)
	}
}

// A reset proves the address: an unverified account can use forgot password.
func TestResetVerifiesAnUnverifiedAccount(t *testing.T) {
	e := setup(t, nil)
	e.svc.Register(ctx, "ada@example.com", goodPass, "", ip)
	mail := e.run(e.svc.Forgot(ctx, "ada@example.com", ip))
	if _, err := e.svc.Reset(ctx, mail.Token, "a brand new password", ip); err != nil {
		t.Fatal(err)
	}
	if !e.user("ada@example.com").Verified {
		t.Error("the account is not verified after a reset")
	}
}

func TestResetRefusedAfterTheAccountMoved(t *testing.T) {
	e := setup(t, nil)
	id := e.verified("ada@example.com")
	// The link is issued, then the account moves to another address by a
	// change that was already confirmed elsewhere.
	mail := e.run(e.svc.Forgot(ctx, "ada@example.com", ip))
	if res, err := e.store.ConfirmEmailChange(ctx, id, "new@example.com", ""); err != nil || res != account.EmailChanged {
		t.Fatal(res, err)
	}
	_, err := e.svc.Reset(ctx, mail.Token, "a brand new password", ip)
	wantErr(t, err, account.ErrInvalidToken)
	if e.user("new@example.com").PasswordHash != fakeHash(goodPass) {
		t.Error("the password changed")
	}
}

func TestForgotLimits(t *testing.T) {
	e := setup(t, nil)
	e.verified("ada@example.com")
	// Three reset mails an hour to one address, from any IP, refused silently.
	for i := range 4 {
		mail := e.run(e.svc.Forgot(ctx, "ada@example.com", "198.51.100."+string(rune('1'+i))))
		if (mail != nil) != (i < 3) {
			t.Fatalf("forgot %d: mail %v", i+1, mail != nil)
		}
	}
	// Three an hour per IP, refused aloud, whatever the address.
	for range 3 {
		e.run(e.svc.Forgot(ctx, "nobody@example.com", ip))
	}
	_, err := e.svc.Forgot(ctx, "nobody@example.com", ip)
	wantLimited(t, err)
}

func TestChangePassword(t *testing.T) {
	e := setup(t, nil)
	id := e.verified("ada@example.com")
	current := e.session(id)
	other := e.session(id)
	keep := e.live(current).ID
	reset := e.run(e.svc.Forgot(ctx, "ada@example.com", ip))

	_, err := e.svc.ChangePassword(ctx, id, "not the password", "a brand new password", keep, true)
	wantErr(t, err, account.ErrWrongPassword)
	_, err = e.svc.ChangePassword(ctx, id, goodPass, "short", keep, true)
	wantErr(t, err, account.ErrWeakPassword)
	_, err = e.svc.ChangePassword(ctx, id, strings.Repeat("a", password.MaxLength+1), "a brand new password", keep, true)
	wantErr(t, err, account.ErrInvalid)
	_, err = e.svc.ChangePassword(ctx, "no-such-user", goodPass, "a brand new password", "", false)
	wantErr(t, err, account.ErrNoAccount)
	if e.live(other) == nil {
		t.Fatal("a refused change signed a device out")
	}

	n, err := e.svc.ChangePassword(ctx, id, goodPass, "a brand new password", keep, true)
	if err != nil || n != 1 {
		t.Fatalf("ChangePassword = %d, %v; want 1 signed out", n, err)
	}
	if e.live(current) == nil || e.live(other) != nil {
		t.Error("the current session must stay and the other go")
	}
	// An outstanding reset link would undo the change.
	_, err = e.svc.InspectReset(ctx, reset.Token, ip)
	wantErr(t, err, account.ErrInvalidToken)
	if _, err := e.svc.SignIn(ctx, "ada@example.com", "a brand new password", ip); err != nil {
		t.Errorf("the new password does not sign in: %v", err)
	}

	// An account with no password sets one by a reset link.
	g, err := e.svc.SignInWithIdentity(ctx, account.Identity{Provider: "google", Subject: "s1", Email: "g@example.com", EmailVerified: true}, true)
	if err != nil {
		t.Fatal(err)
	}
	_, err = e.svc.ChangePassword(ctx, g.UserID, "", "a brand new password", "", false)
	wantErr(t, err, account.ErrNoPassword)

	// Ten a minute per user.
	for range 9 {
		e.svc.ChangePassword(ctx, id, "wrong", "a brand new password", keep, false)
	}
	_, err = e.svc.ChangePassword(ctx, id, "a brand new password", "one more password", keep, false)
	wantLimited(t, err)
}

func TestChangeEmail(t *testing.T) {
	e := setup(t, nil)
	id := e.verified("ada@example.com")
	e.verified("taken@example.com")
	squat, _ := e.svc.Register(ctx, "new@example.com", goodPass, "", ip)
	sess, elsewhere := e.session(id), e.session(id)

	_, err := e.svc.ChangeEmail(ctx, id, "new@example.com", "not the password")
	wantErr(t, err, account.ErrWrongPassword)
	_, err = e.svc.ChangeEmail(ctx, id, "new@example.com", "")
	wantErr(t, err, account.ErrWrongPassword)
	_, err = e.svc.ChangeEmail(ctx, id, "not an address", goodPass)
	wantErr(t, err, account.ErrInvalid)
	_, err = e.svc.ChangeEmail(ctx, id, " ADA@example.com", goodPass)
	wantErr(t, err, account.ErrSameEmail)
	_, err = e.svc.ChangeEmail(ctx, "no-such-user", "new@example.com", goodPass)
	wantErr(t, err, account.ErrNoAccount)

	// Five an hour per user, refusals included.
	_, err = e.svc.ChangeEmail(ctx, id, "ada@example.com", goodPass)
	wantErr(t, err, account.ErrSameEmail)
	_, err = e.svc.ChangeEmail(ctx, id, "new@example.com", goodPass)
	wantLimited(t, err)
	e.now = e.now.Add(time.Hour)

	// A verified account holds the address: the same answer, no link sent.
	req, err := e.svc.ChangeEmail(ctx, id, "taken@example.com", goodPass)
	if err != nil || req.Mail != nil || req.PendingEmail != "taken@example.com" || req.NoticeTo != "ada@example.com" {
		t.Fatalf("change to a taken address = %+v, %v", req, err)
	}

	req, err = e.svc.ChangeEmail(ctx, id, "New@example.com", goodPass)
	if err != nil || req.Mail == nil || req.Mail.Kind != account.MailChangeEmail || req.Mail.To != "new@example.com" || req.NoticeTo != "ada@example.com" {
		t.Fatalf("ChangeEmail = %+v, %v", req, err)
	}
	if e.user("ada@example.com") == nil {
		t.Fatal("the address changed before the link was confirmed")
	}
	done, err := e.svc.ConfirmEmailChange(ctx, id, e.live(sess).ID, req.Mail.Token, ip)
	if err != nil || done.Purpose != account.PurposeChangeEmail || done.UserID != id || done.Email != "new@example.com" {
		t.Fatalf("ConfirmEmailChange = %+v, %v", done, err)
	}
	if done.NoticeTo != "ada@example.com" {
		t.Errorf("NoticeTo = %q, want the old address", done.NoticeTo)
	}
	_, err = e.svc.ConfirmEmailChange(ctx, id, "", req.Mail.Token, ip)
	wantErr(t, err, account.ErrInvalidToken) // single use
	if u := e.user("new@example.com"); u == nil || u.ID != id || !u.Verified || e.user("ada@example.com") != nil {
		t.Fatalf("after the change: %+v", u)
	}
	if u, _ := e.store.UserByID(ctx, squat.UserID); u != nil {
		t.Error("the unverified account that held the address is still there")
	}
	if e.live(sess) == nil {
		t.Error("the confirming device was signed out")
	}
	if e.live(elsewhere) != nil {
		t.Error("another device stayed signed in after the change of email")
	}
	if _, err := e.svc.SignIn(ctx, "new@example.com", goodPass, ip); err != nil {
		t.Errorf("the new address does not sign in: %v", err)
	}
}

func TestChangeEmailToAnAddressVerifiedMeanwhile(t *testing.T) {
	e := setup(t, nil)
	id := e.verified("ada@example.com")
	req, err := e.svc.ChangeEmail(ctx, id, "new@example.com", goodPass)
	if err != nil {
		t.Fatal(err)
	}
	e.verified("new@example.com")
	sess := e.session(id)
	_, err = e.svc.ConfirmEmailChange(ctx, id, "", req.Mail.Token, ip)
	wantErr(t, err, account.ErrEmailTaken)
	if e.user("ada@example.com") == nil {
		t.Error("the account moved")
	}
	if e.live(sess) == nil {
		t.Error("a change that did not happen signed a device out")
	}
}

// Only the account that asked can finish its change of address; every refusal
// leaves the link usable for that account.
func TestOnlyTheAccountItselfConfirmsAnEmailChange(t *testing.T) {
	e := setup(t, nil)
	id := e.verified("ada@example.com")
	other := e.verified("bob@example.com")
	req, err := e.svc.ChangeEmail(ctx, id, "new@example.com", goodPass)
	if err != nil {
		t.Fatal(err)
	}
	sess := e.session(id)
	_, err = e.svc.ConfirmLink(ctx, req.Mail.Token, ip)
	wantErr(t, err, account.ErrInvalidToken)
	for _, userID := range []string{other, "", "no-such-user"} {
		_, err = e.svc.ConfirmEmailChange(ctx, userID, "", req.Mail.Token, ip)
		wantErr(t, err, account.ErrWrongAccount)
	}
	if e.user("ada@example.com") == nil || e.user("new@example.com") != nil {
		t.Fatal("a refused confirmation moved the account")
	}
	if e.live(sess) == nil {
		t.Error("a refused confirmation signed the account out")
	}

	// An identity at the new address gets an account of its own.
	in, err := e.svc.SignInWithIdentity(ctx, account.Identity{Provider: "google", Subject: "s", Email: "new@example.com", EmailVerified: true}, true)
	if err != nil || !in.Created || in.UserID == id {
		t.Fatalf("SignInWithIdentity = %+v, %v", in, err)
	}
	_, err = e.svc.ConfirmEmailChange(ctx, id, "", req.Mail.Token, ip)
	wantErr(t, err, account.ErrEmailTaken) // reached the step: the link was still usable
}

func TestConfirmEmailChangeRefusesBadTokens(t *testing.T) {
	e := setup(t, nil)
	id := e.verified("ada@example.com")
	reset := e.run(e.svc.Forgot(ctx, "ada@example.com", ip))
	verify, err := e.svc.Register(ctx, "bob@example.com", goodPass, "", ip)
	if err != nil {
		t.Fatal(err)
	}
	for name, tok := range map[string]string{
		"empty": "", "unknown": token.New("tte_"), "reset": reset.Token, "sign-up": verify.Mail.Token,
	} {
		_, err := e.svc.ConfirmEmailChange(ctx, id, "", tok, ip)
		if !errors.Is(err, account.ErrInvalidToken) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := e.svc.ConfirmRegistration(ctx, verify.Mail.Token, goodPass, ip); err != nil {
		t.Errorf("the sign-up link was used up: %v", err)
	}

	req, err := e.svc.ChangeEmail(ctx, id, "new@example.com", goodPass)
	if err != nil {
		t.Fatal(err)
	}
	e.now = e.now.Add(account.ChangeEmailTTL)
	_, err = e.svc.ConfirmEmailChange(ctx, id, "", req.Mail.Token, ip)
	wantErr(t, err, account.ErrInvalidToken)

	// It shares the per-IP limit of the other confirmations.
	e.tick()
	for range account.DefaultLimits().Verify.Limit {
		e.svc.ConfirmLink(ctx, "", ip)
	}
	_, err = e.svc.ConfirmEmailChange(ctx, id, "", "", ip)
	wantLimited(t, err)
}

func TestCancelEmailChange(t *testing.T) {
	e := setup(t, nil)
	id := e.verified("ada@example.com")
	req, _ := e.svc.ChangeEmail(ctx, id, "new@example.com", goodPass)
	if err := e.svc.CancelEmailChange(ctx, id); err != nil {
		t.Fatal(err)
	}
	_, err := e.svc.ConfirmEmailChange(ctx, id, "", req.Mail.Token, ip)
	wantErr(t, err, account.ErrInvalidToken)
}

func TestConfirmOwnerWithAPassword(t *testing.T) {
	const own = "ada@example.com"
	google := account.Identity{Provider: "google", Subject: "sub-1", Email: own, EmailVerified: true, HostsMailbox: true}
	for _, tc := range []struct {
		name           string
		linked         bool // signs in with Google as well
		current, typed string
		want           error
	}{
		{"right password", false, goodPass, "", nil},
		{"right password, typed address ignored", false, goodPass, "bob@example.com", nil},
		{"wrong password", false, "not the password", "", account.ErrWrongPassword},
		{"no password", false, "", "", account.ErrWrongPassword},
		{"own address does not replace the password", false, "", own, account.ErrWrongPassword},
		{"password too long", false, strings.Repeat("a", password.MaxLength+1), "", account.ErrInvalid},
		{"with Google too, right password", true, goodPass, "", nil},
		{"with Google too, address only", true, "", own, account.ErrWrongPassword},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := setup(t, nil)
			id := e.verified(own)
			e.verified("bob@example.com")
			if tc.linked {
				if in, err := e.svc.SignInWithIdentity(ctx, google, false); err != nil || in.UserID != id || !in.Linked {
					t.Fatalf("SignInWithIdentity = %+v, %v", in, err)
				}
			}
			e.confirmOwner(id, tc.current, tc.typed, own, tc.want)
		})
	}
}

func TestConfirmOwnerWithoutAPassword(t *testing.T) {
	const own = "ada@example.com"
	for _, tc := range []struct {
		name           string
		current, typed string
		want           error
	}{
		{"own address", "", own, nil},
		{"own address, other case and spaces", "", "  ADA@Example.com ", nil},
		{"own address, password ignored", goodPass, own, nil},
		{"another account's address", "", "bob@example.com", account.ErrInvalid},
		{"not an address", "", "ada", account.ErrInvalid},
		{"nothing typed", "", "", account.ErrInvalid},
		{"a password does not replace the address", goodPass, "", account.ErrInvalid},
		{"password too long", strings.Repeat("a", password.MaxLength+1), own, account.ErrInvalid},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := setup(t, nil)
			e.verified("bob@example.com")
			in, err := e.svc.SignInWithIdentity(ctx, account.Identity{Provider: "google", Subject: "sub-1", Email: own, EmailVerified: true}, true)
			if err != nil || !in.Created {
				t.Fatalf("SignInWithIdentity = %+v, %v", in, err)
			}
			e.confirmOwner(in.UserID, tc.current, tc.typed, own, tc.want)
		})
	}
}

// confirmOwner calls the flow and checks the outcome, and that whatever it is
// the account, its session and its pending link are as they were.
func (e *env) confirmOwner(id, current, typed, own string, want error) {
	e.t.Helper()
	sess := e.session(id)
	reset := e.run(e.svc.Forgot(ctx, own, ip))
	before := *e.user(own)

	email, err := e.svc.ConfirmOwner(ctx, id, current, typed)
	if !errors.Is(err, want) {
		e.t.Fatalf("ConfirmOwner error = %v, want %v", err, want)
	}
	wantEmail := own
	if want != nil {
		wantEmail = ""
	}
	if email != wantEmail {
		e.t.Errorf("ConfirmOwner email = %q, want %q", email, wantEmail)
	}
	if after := e.user(own); after == nil || *after != before {
		e.t.Errorf("the account changed: %+v, was %+v", after, before)
	}
	if e.live(sess) == nil {
		e.t.Error("the session ended")
	}
	if _, err := e.svc.InspectReset(ctx, reset.Token, ip); err != nil {
		e.t.Errorf("the pending reset link: %v", err)
	}
}

// A row from before a product's port can hold an address as it was typed.
func TestConfirmOwnerStoredAddressNotNormal(t *testing.T) {
	e := setup(t, nil)
	id, _, err := e.store.CreateUser(ctx, account.NewUser{Email: "Ada@Example.com", Verified: true})
	if err != nil {
		t.Fatal(err)
	}
	if email, err := e.svc.ConfirmOwner(ctx, id, "", "ada@example.com"); err != nil || email != "Ada@Example.com" {
		t.Errorf("ConfirmOwner = %q, %v", email, err)
	}
	_, err = e.svc.ConfirmOwner(ctx, id, "", "bob@example.com")
	wantErr(t, err, account.ErrInvalid)
}

func TestConfirmOwnerNoAccount(t *testing.T) {
	e := setup(t, nil)
	for _, id := range []string{"no-such-user", ""} {
		email, err := e.svc.ConfirmOwner(ctx, id, goodPass, "ada@example.com")
		wantErr(t, err, account.ErrNoAccount)
		if email != "" {
			t.Errorf("email = %q", email)
		}
	}
}

func TestConfirmOwnerLimit(t *testing.T) {
	// Limits a product wrote before the flow existed: the rule is unset.
	older := account.DefaultLimits()
	older.ConfirmOwner = account.Rule{}
	own := older
	own.ConfirmOwner = account.Rule{Kind: "own", Window: time.Hour, Limit: 2}
	for _, tc := range []struct {
		name   string
		limits account.Limits
		slots  int
	}{
		{"default", account.Limits{}, 5},
		{"unset in the product's limits", older, 5},
		{"the product's own", own, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := setup(t, func(c *account.Config) { c.Limits = tc.limits })
			id := e.verified("ada@example.com")
			bob := e.verified("bob@example.com")
			for range tc.slots {
				_, err := e.svc.ConfirmOwner(ctx, id, "not the password", "")
				wantErr(t, err, account.ErrWrongPassword)
			}
			// Over the limit the right password is refused too, unchecked.
			hashes := e.hashes
			_, err := e.svc.ConfirmOwner(ctx, id, goodPass, "")
			if rl := wantLimited(t, err); rl.RetryAfter <= 0 || rl.RetryAfter > time.Hour {
				t.Errorf("RetryAfter = %s", rl.RetryAfter)
			}
			if e.hashes != hashes {
				t.Error("a limited call checked the password")
			}
			// Per user: another person is not held back.
			if _, err := e.svc.ConfirmOwner(ctx, bob, goodPass, ""); err != nil {
				t.Errorf("another user: %v", err)
			}
			e.now = e.now.Add(time.Hour)
			if _, err := e.svc.ConfirmOwner(ctx, id, goodPass, ""); err != nil {
				t.Errorf("the next hour: %v", err)
			}
		})
	}
}

// Equal work: one scrypt on every sign-in path that reaches the lookup,
// asserted by counting hash calls, and one refusal for the three ways a
// credential can be wrong.
func TestSignInRunsOneScryptWhateverTheOutcome(t *testing.T) {
	e := setup(t, nil)
	e.verified("ada@example.com")
	e.svc.Register(ctx, "unverified@example.com", goodPass, "", ip)
	if _, err := e.svc.SignInWithIdentity(ctx, account.Identity{Provider: "google", Subject: "s1", Email: "google@example.com", EmailVerified: true}, true); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name, email, pass string
		want              error
	}{
		{"right password", "ada@example.com", goodPass, nil},
		{"wrong password", "ada@example.com", "not the password", account.ErrInvalidCredentials},
		{"no account", "nobody@example.com", goodPass, account.ErrInvalidCredentials},
		{"not an address at all", "nobody", goodPass, account.ErrInvalidCredentials},
		{"an account with no password", "google@example.com", goodPass, account.ErrInvalidCredentials},
		{"an account with no password, empty password", "google@example.com", "", account.ErrInvalidCredentials},
		{"unverified, right password", "unverified@example.com", goodPass, account.ErrEmailUnverified},
		{"unverified, wrong password", "unverified@example.com", "not the password", account.ErrInvalidCredentials},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e.tick()
			before := e.hashes
			_, err := e.svc.SignIn(ctx, c.email, c.pass, ip)
			if !errors.Is(err, c.want) {
				t.Fatalf("error = %v, want %v", err, c.want)
			}
			if got := e.hashes - before; got != 1 {
				t.Fatalf("scrypt ran %d times, want 1", got)
			}
		})
	}

	// Refused before the lookup: no scrypt, and nothing about the account.
	for name, c := range map[string][2]string{
		"empty address":     {"  ", goodPass},
		"overlong address":  {strings.Repeat("a", 321), goodPass},
		"overlong password": {"ada@example.com", strings.Repeat("a", password.MaxLength+1)},
	} {
		before := e.hashes
		_, err := e.svc.SignIn(ctx, c[0], c[1], ip)
		if !errors.Is(err, account.ErrInvalid) || e.hashes != before {
			t.Errorf("%s: %v, %d scrypt runs", name, err, e.hashes-before)
		}
	}
}

func TestSignInLimitsCountEveryAddress(t *testing.T) {
	e := setup(t, nil)
	e.verified("ada@example.com")
	// Twenty an hour per address from many IPs, the same for an address with
	// an account and one without: the refusal says nothing about either.
	for _, email := range []string{"ada@example.com", "nobody@example.com"} {
		for i := range 20 {
			_, err := e.svc.SignIn(ctx, email, "a wrong guess", "198.51.100."+string(rune('0'+i%10))+string(rune('0'+i/10)))
			if !errors.Is(err, account.ErrInvalidCredentials) {
				t.Fatalf("%s attempt %d: %v", email, i+1, err)
			}
		}
		before := e.hashes
		_, err := e.svc.SignIn(ctx, email, goodPass, "192.0.2.1")
		wantLimited(t, err)
		if e.hashes != before {
			t.Errorf("%s: scrypt ran on a rate-limited sign-in", email)
		}
	}
	// Ten a minute per IP.
	e.now = e.now.Add(time.Hour)
	for i := range 10 {
		e.svc.SignIn(ctx, "user"+string(rune('a'+i))+"@example.com", goodPass, ip)
	}
	_, err := e.svc.SignIn(ctx, "ada@example.com", goodPass, ip)
	wantLimited(t, err)
}

func TestSignInWithIdentity(t *testing.T) {
	e := setup(t, nil)
	google := func(sub, email string, verified bool) account.Identity {
		return account.Identity{Provider: "google", Subject: sub, Email: email, EmailVerified: verified, Name: "Ada L.", Picture: "https://example.com/p.png"}
	}

	// No account, and the product's conditions for a new one are not met.
	_, err := e.svc.SignInWithIdentity(ctx, google("s1", "ada@example.com", true), false)
	wantErr(t, err, account.ErrNoAccount)
	// The provider does not vouch for the address.
	_, err = e.svc.SignInWithIdentity(ctx, google("s1", "ada@example.com", false), true)
	wantErr(t, err, account.ErrIdentityUnverified)
	_, err = e.svc.SignInWithIdentity(ctx, account.Identity{Provider: "google", Email: "ada@example.com", EmailVerified: true}, true)
	wantErr(t, err, account.ErrInvalid)
	_, err = e.svc.SignInWithIdentity(ctx, google("s1", "not an address", true), true)
	wantErr(t, err, account.ErrInvalid)
	if e.user("ada@example.com") != nil {
		t.Fatal("a refused sign-in created an account")
	}

	created, err := e.svc.SignInWithIdentity(ctx, google("s1", "Ada@Example.com", true), true)
	if err != nil || !created.Created || created.Linked {
		t.Fatalf("first sign-in = %+v, %v", created, err)
	}
	u := e.user("ada@example.com")
	if u == nil || u.ID != created.UserID || !u.Verified || u.PasswordHash != "" || e.store.Name(u.ID) != "Ada L." || e.store.Picture(u.ID) != "https://example.com/p.png" {
		t.Fatalf("created user = %+v", u)
	}

	// Found by subject, not by address: the address at the provider changed,
	// and the claim is no longer verified.
	again, err := e.svc.SignInWithIdentity(ctx, google("s1", "renamed@example.com", false), false)
	if err != nil || again.UserID != created.UserID || again.Created || again.Linked {
		t.Fatalf("second sign-in = %+v, %v", again, err)
	}

	// Another subject with the same address is not linked to that account.
	_, err = e.svc.SignInWithIdentity(ctx, google("s2", "ada@example.com", true), true)
	wantErr(t, err, account.ErrIdentityConflict)
}

// Whoever registered an address without proving it may not own it. The
// provider just proved who does: the stranger's password, sessions and
// pending links go.
func TestIdentityTakesOverAnUnverifiedAccount(t *testing.T) {
	e := setup(t, func(c *account.Config) { c.Limits = account.DefaultLimits() })
	stranger, _ := e.svc.Register(ctx, "ada@example.com", "the stranger's password", "", ip)
	sess := e.session(stranger.UserID)

	got, err := e.svc.SignInWithIdentity(ctx, account.Identity{Provider: "google", Subject: "s1", Email: "ada@example.com", EmailVerified: true}, false)
	if err != nil || got.UserID != stranger.UserID || !got.Linked {
		t.Fatalf("SignInWithIdentity = %+v, %v", got, err)
	}
	if u := e.user("ada@example.com"); !u.Verified || u.PasswordHash != "" {
		t.Fatalf("after the takeover: %+v", u)
	}
	if e.live(sess) != nil {
		t.Error("the stranger's session survived")
	}
	_, err = e.svc.ConfirmLink(ctx, stranger.Mail.Token, ip)
	wantErr(t, err, account.ErrInvalidToken)
	_, err = e.svc.SignIn(ctx, "ada@example.com", "the stranger's password", ip)
	wantErr(t, err, account.ErrInvalidCredentials)
}

// Addresses and IPs reach the limit table only as an HMAC.
func TestLimitBucketsHoldNoAddressOrIP(t *testing.T) {
	e := setup(t, nil)
	e.svc.SignIn(ctx, "ada@example.com", goodPass, ip)
	e.svc.SignIn(ctx, "ada@example.com", goodPass, "2001:db8:1:2:aaaa::1")
	e.svc.SignIn(ctx, "ada@example.com", goodPass, "2001:db8:1:2:bbbb::2") // the same /64
	e.svc.SignIn(ctx, "ada@example.com", goodPass, "::ffff:203.0.113.7")   // the IPv4, mapped
	e.svc.SignIn(ctx, "ada@example.com", goodPass, " 203.0.113.7 ")
	buckets := e.store.Buckets()
	// One per-address bucket, and one per-IP bucket for the IPv4 and one for the /64.
	if len(buckets) != 3 {
		t.Fatalf("buckets = %q", buckets)
	}
	for _, b := range buckets {
		if strings.Contains(b, "ada") || strings.Contains(b, "example.com") || strings.Contains(b, "203.0.113") || strings.Contains(b, "2001") {
			t.Errorf("bucket %q holds an address or IP in the clear", b)
		}
		if !strings.HasPrefix(b, "auth-login:ip:") && !strings.HasPrefix(b, "auth-login-email:email:") {
			t.Errorf("bucket %q has an unexpected shape", b)
		}
	}
}

func TestLimiterPrunesOldWindows(t *testing.T) {
	e := setup(t, nil)
	e.svc.SignIn(ctx, "ada@example.com", goodPass, ip)
	if len(e.store.Buckets()) != 2 {
		t.Fatalf("buckets = %q", e.store.Buckets())
	}
	e.now = e.now.Add(25*time.Hour + time.Minute)
	e.svc.SignIn(ctx, "bob@example.com", goodPass, "198.51.100.1")
	if got := e.store.Buckets(); len(got) != 2 {
		t.Fatalf("the day-old windows were not pruned: %q", got)
	}
}

// The real hasher, end to end: no fake in between.
func TestRealScrypt(t *testing.T) {
	store := accounttest.NewMemStore(sessiontest.NewMemStore())
	limiter, _ := account.NewLimiter(store, []byte("0123456789abcdef"), nil)
	svc, err := account.New(account.Config{Store: store, Limiter: limiter, LinkPrefix: "tte_"})
	if err != nil {
		t.Fatal(err)
	}
	reg, err := svc.Register(ctx, "ada@example.com", goodPass, "", ip)
	if err != nil {
		t.Fatal(err)
	}
	u, _ := store.UserByEmail(ctx, "ada@example.com")
	if !password.Verify(goodPass, u.PasswordHash) {
		t.Fatal("the stored hash is not package password's")
	}
	if _, err := svc.ConfirmRegistration(ctx, reg.Mail.Token, goodPass, ip); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SignIn(ctx, "ada@example.com", goodPass, ip); err != nil {
		t.Fatalf("SignIn: %v", err)
	}
	if _, err := svc.SignIn(ctx, "ada@example.com", "not the password", ip); !errors.Is(err, account.ErrInvalidCredentials) {
		t.Fatalf("wrong password: %v", err)
	}
	if _, err := svc.SignIn(ctx, "nobody@example.com", goodPass, ip); !errors.Is(err, account.ErrInvalidCredentials) {
		t.Fatalf("no account: %v", err)
	}
}

// racingStore loses the create to another request that registered the same
// address in between.
type racingStore struct {
	account.Store
	verified bool
}

func (s *racingStore) CreateUser(ctx context.Context, n account.NewUser) (string, bool, error) {
	if _, _, err := s.Store.CreateUser(ctx, account.NewUser{Email: n.Email, PasswordHash: "theirs", Verified: s.verified}); err != nil {
		return "", false, err
	}
	return "", false, nil
}

func TestLostCreateRaces(t *testing.T) {
	racing := &racingStore{}
	e2 := setup(t, func(c *account.Config) { racing.Store = c.Store; c.Store = racing })

	// Register: the address was taken in between.
	_, err := e2.svc.Register(ctx, "ada@example.com", goodPass, "", ip)
	wantErr(t, err, account.ErrEmailTaken)

	// Identity: the account another request made is linked, and since it is
	// unverified, taken over.
	got, err := e2.svc.SignInWithIdentity(ctx, account.Identity{Provider: "google", Subject: "s1", Email: "bob@example.com", EmailVerified: true}, true)
	if err != nil || !got.Linked || got.Created {
		t.Fatalf("SignInWithIdentity = %+v, %v", got, err)
	}
	if u := e2.user("bob@example.com"); u.ID != got.UserID || u.PasswordHash != "" || !u.Verified {
		t.Fatalf("after the race: %+v", u)
	}
}

// failingStore fails every call: a store failure is an error, never a
// refusal, and never a silent "nothing to send".
type failingStore struct{ account.Store }

var errStore = errors.New("store down")

func (failingStore) UserByEmail(context.Context, string) (*account.User, error) { return nil, errStore }
func (failingStore) UserByID(context.Context, string) (*account.User, error)    { return nil, errStore }
func (failingStore) UserByIdentity(context.Context, string, string) (*account.User, error) {
	return nil, errStore
}
func (failingStore) LinkIdentity(context.Context, account.Join) (account.IdentityLink, error) {
	return 0, errStore
}
func (failingStore) ConsumeLink(context.Context, []byte, []account.Purpose, time.Time) (*account.Link, error) {
	return nil, errStore
}
func (failingStore) PeekLink(context.Context, []byte, account.Purpose, time.Time) (*account.Link, error) {
	return nil, errStore
}

func TestStoreFailuresAreErrorsNotRefusals(t *testing.T) {
	e := setup(t, func(c *account.Config) { c.Store = failingStore{c.Store} })
	tok := token.New("tte_")
	var refusal account.Refusal
	check := func(name string, err error) {
		t.Helper()
		if !errors.Is(err, errStore) || errors.As(err, &refusal) {
			t.Errorf("%s: %v", name, err)
		}
	}
	_, err := e.svc.Register(ctx, "ada@example.com", goodPass, "", ip)
	check("Register", err)
	_, err = e.svc.RegisterWithoutPassword(ctx, "ada@example.com", "", ip)
	check("RegisterWithoutPassword", err)
	_, err = e.svc.InspectVerify(ctx, tok, ip)
	check("InspectVerify", err)
	_, err = e.svc.SignIn(ctx, "ada@example.com", goodPass, ip)
	check("SignIn", err)
	_, err = e.svc.ConfirmLink(ctx, tok, ip)
	check("ConfirmLink", err)
	_, err = e.svc.ConfirmEmailChange(ctx, "1", "", tok, ip)
	check("ConfirmEmailChange", err)
	_, err = e.svc.ConfirmRegistration(ctx, tok, goodPass, ip)
	check("ConfirmRegistration", err)
	_, err = e.svc.InspectReset(ctx, tok, ip)
	check("InspectReset", err)
	_, err = e.svc.Reset(ctx, tok, goodPass, ip)
	check("Reset", err)
	_, err = e.svc.ChangePassword(ctx, "1", goodPass, goodPass, "", false)
	check("ChangePassword", err)
	_, err = e.svc.ChangeEmail(ctx, "1", "new@example.com", goodPass)
	check("ChangeEmail", err)
	_, err = e.svc.ConfirmOwner(ctx, "1", goodPass, "ada@example.com")
	check("ConfirmOwner", err)
	_, err = e.svc.SignInWithIdentity(ctx, account.Identity{Provider: "google", Subject: "s"}, true)
	check("SignInWithIdentity", err)
	_, err = e.svc.Methods(ctx, "1", e.now)
	check("Methods", err)
	check("ProveOwner", e.svc.ProveOwner(ctx, "1", account.Proof{SignedInAt: e.now}))
	_, err = e.svc.AddIdentity(ctx, "1", account.AddData("1"), account.Identity{Provider: "google", Subject: "s"})
	check("AddIdentity", err)
	_, err = e.svc.RemoveIdentity(ctx, "1", "google", "", account.Proof{SignedInAt: e.now})
	check("RemoveIdentity", err)
	_, err = e.svc.AddEmailSignIn(ctx, "1", "new@example.com", account.Proof{SignedInAt: e.now})
	check("AddEmailSignIn", err)
	_, err = e.svc.InspectEmailSignIn(ctx, "1", tok, ip)
	check("InspectEmailSignIn", err)
	_, err = e.svc.ConfirmEmailSignIn(ctx, "1", "", tok, goodPass, ip)
	check("ConfirmEmailSignIn", err)
	later, err := e.svc.Forgot(ctx, "ada@example.com", ip)
	if err != nil {
		t.Fatal(err)
	}
	_, err = later(ctx)
	check("Forgot, later", err)
	later, err = e.svc.ResendVerification(ctx, "ada@example.com", ip)
	if err != nil {
		t.Fatal(err)
	}
	_, err = later(ctx)
	check("ResendVerification, later", err)

	if got := account.ErrInvalidToken.Error(); got != "account: invalid_token" {
		t.Errorf("Refusal.Error() = %q", got)
	}
	if got := (&account.RateLimited{RetryAfter: time.Minute}).Error(); !strings.Contains(got, "rate_limited") {
		t.Errorf("RateLimited.Error() = %q", got)
	}
}

// A verify link issued a moment after the owner confirmed (the registration
// read the account as unverified first) must not touch the verified account.
func TestVerifyLinkIssuedAfterConfirmationDoesNothing(t *testing.T) {
	e := setup(t, nil)
	id := e.verified("ada@example.com")
	sess := e.session(id)
	for name, pending := range map[string]*account.Pending{
		"a stranger's registration": {PasswordHash: fakeHash("the stranger's password"), Name: "Stranger"},
		"a resent link":             nil,
	} {
		plain, hash := token.NewHashed("tte_")
		err := e.store.IssueLink(ctx, account.NewLink{
			UserID: id, Purpose: account.PurposeVerify, TokenHash: hash, Email: "ada@example.com",
			Pending: pending, CreatedAt: e.now, ExpiresAt: e.now.Add(account.VerifyTTL),
		})
		if err != nil {
			t.Fatal(err)
		}
		_, err = e.svc.ConfirmLink(ctx, plain, ip)
		if !errors.Is(err, account.ErrInvalidToken) {
			t.Fatalf("%s: %v", name, err)
		}
		plain, hash = token.NewHashed("tte_")
		err = e.store.IssueLink(ctx, account.NewLink{
			UserID: id, Purpose: account.PurposeVerify, TokenHash: hash, Email: "ada@example.com",
			Pending: pending, CreatedAt: e.now, ExpiresAt: e.now.Add(account.VerifyTTL),
		})
		if err != nil {
			t.Fatal(err)
		}
		_, err = e.svc.ConfirmRegistration(ctx, plain, "another password", ip)
		if !errors.Is(err, account.ErrInvalidToken) {
			t.Fatalf("%s, with a password: %v", name, err)
		}
		if u := e.user("ada@example.com"); u.PasswordHash != fakeHash(goodPass) || !u.Verified || e.live(sess) == nil {
			t.Fatalf("%s changed the verified account: %+v", name, u)
		}
	}
}
