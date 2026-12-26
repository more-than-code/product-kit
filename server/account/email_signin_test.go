package account_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/account"
	"github.com/more-than-code/product-kit/server/token"
)

// viaGoogle makes an account that signs in with Google and has no password.
func (e *env) viaGoogle(subject, email string) string {
	e.t.Helper()
	in, err := e.svc.SignInWithIdentity(ctx, gmail(subject, email), true)
	if err != nil || !in.Created {
		e.t.Fatalf("SignInWithIdentity(%s) = %+v, %v", email, in, err)
	}
	return in.UserID
}

// addEmail asks to add email and returns the answer and the mail that follows.
func (e *env) addEmail(userID, email string) (*account.EmailSignInRequest, *account.Mail) {
	e.t.Helper()
	req, err := e.svc.AddEmailSignIn(ctx, userID, email, account.Proof{SignedInAt: e.now})
	if err != nil {
		e.t.Fatalf("AddEmailSignIn(%s): %v", email, err)
	}
	return req, e.run(req.Later, nil)
}

func TestAddEmailSignIn(t *testing.T) {
	e := setup(t, nil)
	id := e.viaGoogle("s1", "ada@gmail.com")
	sess, elsewhere := e.session(id), e.session(id)

	req, mail := e.addEmail(id, " Ada@Work.example ")
	if req.Email != "ada@work.example" || req.NoticeTo != "ada@gmail.com" {
		t.Fatalf("request = %+v", req)
	}
	if mail == nil || mail.Kind != account.MailAddEmail || mail.To != "ada@work.example" || mail.Token == "" || mail.Ways != nil {
		t.Fatalf("mail = %+v", mail)
	}
	if u := e.user("ada@gmail.com"); u == nil || u.PasswordHash != "" || e.user("ada@work.example") != nil {
		t.Fatal("something changed before the link was confirmed")
	}
	if email, err := e.svc.InspectEmailSignIn(ctx, id, mail.Token, ip); err != nil || email != "ada@work.example" {
		t.Fatalf("InspectEmailSignIn = %q, %v", email, err)
	}
	_, err := e.svc.ConfirmEmailSignIn(ctx, id, e.live(sess).ID, mail.Token, "short", ip)
	wantErr(t, err, account.ErrWeakPassword)

	done, err := e.svc.ConfirmEmailSignIn(ctx, id, e.live(sess).ID, mail.Token, goodPass, ip)
	if err != nil || done.UserID != id || done.Email != "ada@work.example" || done.NoticeTo != "ada@gmail.com" {
		t.Fatalf("ConfirmEmailSignIn = %+v, %v", done, err)
	}
	if e.live(sess) == nil || e.live(elsewhere) != nil {
		t.Error("only the confirming device must stay signed in")
	}
	// Both ways open the same account.
	if got, err := e.svc.SignIn(ctx, "ada@work.example", goodPass, ip); err != nil || got != id {
		t.Errorf("SignIn = %q, %v", got, err)
	}
	if in, err := e.svc.SignInWithIdentity(ctx, gmail("s1", "ada@gmail.com"), true); err != nil || in.UserID != id || in.Created {
		t.Errorf("SignInWithIdentity = %+v, %v", in, err)
	}
	if m := e.methods(id, e.now); !m.Password || len(m.Identities) != 1 {
		t.Errorf("methods = %+v", m)
	}
	// A reset goes to the one address the account has now.
	if m := e.run(e.svc.Forgot(ctx, "ada@gmail.com", ip)); m != nil {
		t.Errorf("the old address still gets a reset link: %+v", m)
	}
	if m := e.run(e.svc.Forgot(ctx, "ada@work.example", ip)); m == nil || m.Kind != account.MailReset {
		t.Errorf("reset for the new address = %+v", m)
	}
	_, err = e.svc.ConfirmEmailSignIn(ctx, id, "", mail.Token, goodPass, ip)
	wantErr(t, err, account.ErrInvalidToken) // single use
}

// The account's own address is proven, so a reset link sets its first password.
func TestAddEmailSignInWithTheOwnAddress(t *testing.T) {
	e := setup(t, nil)
	id := e.viaGoogle("s1", "ada@gmail.com")
	req, mail := e.addEmail(id, "ADA@gmail.com")
	if req.NoticeTo != "" || mail == nil || mail.Kind != account.MailReset || mail.To != "ada@gmail.com" {
		t.Fatalf("own address = %+v, %+v", req, mail)
	}
	if got, err := e.svc.Reset(ctx, mail.Token, goodPass, ip); err != nil || got != id {
		t.Fatalf("Reset = %q, %v", got, err)
	}
	if got, err := e.svc.SignIn(ctx, "ada@gmail.com", goodPass, ip); err != nil || got != id {
		t.Errorf("SignIn = %q, %v", got, err)
	}
}

// A taken address is told by a mail to it alone; the person who asked sees
// what they would see for a free one, on every path that is open to them.
func TestAddEmailSignInWithATakenAddress(t *testing.T) {
	e := setup(t, nil)
	id, owner := e.viaGoogle("s1", "ada@gmail.com"), e.verified("bob@example.com")
	e.add(owner, octocat("7", ""))

	_, older := e.addEmail(id, "free@example.com")
	req, mail := e.addEmail(id, "bob@example.com")
	if req.Email != "bob@example.com" || req.NoticeTo != "ada@gmail.com" {
		t.Errorf("the answer differs from a free address's: %+v", req)
	}
	if mail == nil || mail.Kind != account.MailAddressTaken || mail.To != "bob@example.com" || mail.Token != "" ||
		mail.Ways == nil || !mail.Ways.Password || !slices.Equal(mail.Ways.Providers, []string{"github"}) {
		t.Fatalf("mail = %+v", mail)
	}
	// As after a request for a free address: an older link that still worked
	// would say that this one is taken.
	_, err := e.svc.InspectEmailSignIn(ctx, id, older.Token, ip)
	wantErr(t, err, account.ErrInvalidToken)
	if u := e.user("bob@example.com"); u.ID != owner || u.PasswordHash != fakeHash(goodPass) || e.user("ada@gmail.com") == nil {
		t.Error("an account changed")
	}
}

// Its mails share the day's few with the sign-up mail to a taken address.
func TestAddressTakenMailsToOneAddress(t *testing.T) {
	limit := account.DefaultLimits().TakenEmailDay.Limit
	e := setup(t, func(c *account.Config) { c.TellOwner = true })
	id := e.viaGoogle("s1", "ada@gmail.com")
	e.verified("bob@example.com")
	if m := e.run(e.svc.RegisterLater(ctx, "bob@example.com", "", ip)); m == nil {
		t.Fatal("no sign-up mail to the owner")
	}
	for i := range limit {
		_, m := e.addEmail(id, "bob@example.com")
		if (m != nil) != (i < limit-1) {
			t.Errorf("mail %d = %+v", i+2, m)
		}
	}
}

// An address that was registered and never confirmed is free to add.
func TestAddEmailSignInOverAnUnconfirmedRegistration(t *testing.T) {
	e := setup(t, nil)
	id := e.viaGoogle("s1", "ada@gmail.com")
	squat, err := e.svc.Register(ctx, "new@example.com", "the squatter's password", "", ip)
	if err != nil {
		t.Fatal(err)
	}
	_, mail := e.addEmail(id, "new@example.com")
	if mail == nil || mail.Kind != account.MailAddEmail {
		t.Fatalf("mail = %+v", mail)
	}
	if _, err := e.svc.ConfirmEmailSignIn(ctx, id, "", mail.Token, goodPass, ip); err != nil {
		t.Fatal(err)
	}
	if u, _ := e.store.UserByID(ctx, squat.UserID); u != nil {
		t.Error("the unconfirmed registration is still stored")
	}
	if u := e.user("new@example.com"); u.ID != id || u.PasswordHash != fakeHash(goodPass) {
		t.Errorf("after the confirmation: %+v", u)
	}
}

func TestAddEmailSignInRefusals(t *testing.T) {
	e := setup(t, nil)
	id, withPassword := e.viaGoogle("s1", "ada@gmail.com"), e.verified("bob@example.com")
	fresh, old := account.Proof{SignedInAt: e.now}, account.Proof{SignedInAt: e.now.Add(-account.ProofTTL - time.Second)}
	unproven, _, err := e.store.CreateUser(ctx, account.NewUser{Email: "eve@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		userID, email string
		proof         account.Proof
		want          error
	}{
		"old session":         {id, "new@example.com", old, account.ErrProofNeeded},
		"no address":          {id, "Ada <new@example.com>", fresh, account.ErrInvalid},
		"no account":          {"no-such-user", "new@example.com", fresh, account.ErrNoAccount},
		"has a password":      {withPassword, "new@example.com", fresh, account.ErrHasPassword},
		"wrong password":      {withPassword, "new@example.com", account.Proof{Password: "not the password"}, account.ErrWrongPassword},
		"unproven":            {unproven, "new@example.com", fresh, account.ErrEmailUnverified},
		"unproven, its own":   {unproven, "eve@example.com", fresh, account.ErrEmailUnverified},
		"password, its own":   {withPassword, "bob@example.com", fresh, account.ErrHasPassword},
		"password, too long":  {id, "new@example.com", account.Proof{SignedInAt: e.now, Password: string(make([]byte, 2000))}, account.ErrInvalid},
		"old session, no one": {"", "new@example.com", old, account.ErrNoAccount},
	} {
		if req, err := e.svc.AddEmailSignIn(ctx, c.userID, c.email, c.proof); !errors.Is(err, c.want) || req != nil {
			t.Errorf("%s: %+v, %v, want %v", name, req, err, c.want)
		}
	}
}

func TestAddEmailSignInLimits(t *testing.T) {
	d := account.DefaultLimits()
	e := setup(t, nil)
	id := e.viaGoogle("s1", "ada@gmail.com")
	for i := range d.ChangeDay.Limit {
		e.addEmail(id, addr(i))
		e.now = e.now.Add(time.Hour)
	}
	_, err := e.svc.AddEmailSignIn(ctx, id, "new@example.com", account.Proof{SignedInAt: e.now})
	if rl := wantLimited(t, err); rl.Everyone {
		t.Error("one person's limit is told as everyone's")
	}

	// The product's total refuses every address alike, before a lookup.
	e = setup(t, low(func(l *account.Limits) { l.ChangeMails.Limit = 1 }))
	id = e.viaGoogle("s1", "ada@gmail.com")
	e.verified("bob@example.com")
	e.addEmail(id, "new@example.com")
	for _, email := range []string{"bob@example.com", "other@example.com", "ada@gmail.com"} {
		_, err := e.svc.AddEmailSignIn(ctx, id, email, account.Proof{SignedInAt: e.now})
		if rl := wantLimited(t, err); !rl.Everyone {
			t.Errorf("%s: not told that it is everyone's limit", email)
		}
	}
}

// Only the account that asked can finish, and only while it has no password;
// each refusal leaves the link usable.
func TestConfirmEmailSignInRefusals(t *testing.T) {
	e := setup(t, nil)
	id, other := e.viaGoogle("s1", "ada@gmail.com"), e.verified("bob@example.com")
	_, mail := e.addEmail(id, "new@example.com")
	reset := e.run(e.svc.Forgot(ctx, "bob@example.com", ip))

	both := func(userID, tok string, want error) {
		t.Helper()
		_, err := e.svc.InspectEmailSignIn(ctx, userID, tok, ip)
		wantErr(t, err, want)
		_, err = e.svc.ConfirmEmailSignIn(ctx, userID, "", tok, goodPass, ip)
		wantErr(t, err, want)
		e.tick()
	}
	both(other, mail.Token, account.ErrWrongAccount)
	both("", mail.Token, account.ErrWrongAccount)
	both(id, "", account.ErrInvalidToken)
	both(id, token.New("tte_"), account.ErrInvalidToken)
	both(other, reset.Token, account.ErrInvalidToken)

	// A password set meanwhile is never replaced without asking for it.
	if _, err := e.store.ChangePassword(ctx, id, fakeHash("set meanwhile"), "", false); err != nil {
		t.Fatal(err)
	}
	both(id, mail.Token, account.ErrHasPassword)
	if u := e.user("ada@gmail.com"); u == nil || u.PasswordHash != fakeHash("set meanwhile") {
		t.Fatalf("a refused confirmation changed the account: %+v", u)
	}
	if _, err := e.store.ChangePassword(ctx, id, "", "", false); err != nil {
		t.Fatal(err)
	}

	// The address gets an account of its own before the link is used.
	e.verified("new@example.com")
	_, err := e.svc.ConfirmEmailSignIn(ctx, id, "", mail.Token, goodPass, ip)
	wantErr(t, err, account.ErrEmailTaken) // reached the step: the link was still usable
	if u := e.user("ada@gmail.com"); u == nil || u.PasswordHash != "" {
		t.Errorf("a taken address changed the account: %+v", u)
	}

	_, mail = e.addEmail(id, "third@example.com")
	if err := e.svc.CancelEmailChange(ctx, id); err != nil {
		t.Fatal(err)
	}
	both(id, mail.Token, account.ErrInvalidToken)
	_, mail = e.addEmail(id, "third@example.com")
	e.now = e.now.Add(account.ChangeEmailTTL)
	both(id, mail.Token, account.ErrInvalidToken)

	for range account.DefaultLimits().Verify.Limit {
		e.svc.InspectEmailSignIn(ctx, id, "", ip)
	}
	_, err = e.svc.ConfirmEmailSignIn(ctx, id, "", "", goodPass, ip)
	wantLimited(t, err)
}

// noPassword fails the second step of ConfirmEmailSignIn.
type noPassword struct{ account.Store }

func (noPassword) ChangePassword(context.Context, string, string, string, bool) (int, error) {
	return 0, errStore
}

// The address has moved all the same, so its old one is still to be told, and
// "forgot password" with the new one finishes it.
func TestConfirmEmailSignInWhenThePasswordFails(t *testing.T) {
	e := setup(t, func(c *account.Config) { c.Store = noPassword{c.Store} })
	id := e.viaGoogle("s1", "ada@gmail.com")
	_, mail := e.addEmail(id, "new@example.com")
	done, err := e.svc.ConfirmEmailSignIn(ctx, id, "", mail.Token, goodPass, ip)
	wantErr(t, err, errStore)
	if done == nil || done.NoticeTo != "ada@gmail.com" || done.Email != "new@example.com" {
		t.Fatalf("Confirmed = %+v", done)
	}
	reset := e.run(e.svc.Forgot(ctx, "new@example.com", ip))
	if got, err := e.svc.Reset(ctx, reset.Token, goodPass, ip); err != nil || got != id {
		t.Errorf("Reset = %q, %v", got, err)
	}
}
