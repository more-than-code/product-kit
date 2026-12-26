package account_test

import (
	"context"
	"errors"
	"slices"
	"strings"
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

// withAdded is viaGoogle with one more address added, and goodPass.
func (e *env) withAdded(subject, email, added string) string {
	e.t.Helper()
	id := e.viaGoogle(subject, email)
	_, mail := e.addEmail(id, added)
	if _, err := e.svc.ConfirmEmailSignIn(ctx, id, "", mail.Token, goodPass, ip); err != nil {
		e.t.Fatalf("ConfirmEmailSignIn(%s): %v", added, err)
	}
	return id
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
	if err != nil || done.Email != "ada@work.example" || done.NoticeTo != "ada@gmail.com" {
		t.Fatalf("ConfirmEmailSignIn = %+v, %v", done, err)
	}
	if u := e.user("ada@gmail.com"); u == nil || u.ID != id || e.user("ada@work.example") != nil {
		t.Error("the account's own address moved")
	}
	if e.live(sess) == nil || e.live(elsewhere) != nil {
		t.Error("only the confirming device must stay signed in")
	}
	// Every way opens the same account.
	for _, email := range []string{"Ada@work.example", "ada@gmail.com"} {
		if got, err := e.svc.SignIn(ctx, email, goodPass, ip); err != nil || got != id {
			t.Errorf("SignIn(%s) = %q, %v", email, got, err)
		}
		_, err := e.svc.SignIn(ctx, email, "not the password", ip)
		wantErr(t, err, account.ErrInvalidCredentials)
	}
	if in, err := e.svc.SignInWithIdentity(ctx, gmail("s1", "ada@gmail.com"), true); err != nil || in.UserID != id || in.Created {
		t.Errorf("SignInWithIdentity = %+v, %v", in, err)
	}
	if m := e.methods(id, e.now); !m.Password || m.AddedEmail != "ada@work.example" || len(m.Identities) != 1 || m.Identities[0].Provider != "google" {
		t.Errorf("methods = %+v", m)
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
	squatReset := e.run(e.svc.Forgot(ctx, "new@example.com", ip))
	_, mail := e.addEmail(id, "new@example.com")
	if mail == nil || mail.Kind != account.MailAddEmail {
		t.Fatalf("mail = %+v", mail)
	}
	if _, err := e.svc.ConfirmEmailSignIn(ctx, id, "", mail.Token, goodPass, ip); err != nil {
		t.Fatal(err)
	}
	// The registration proves nothing, so it takes nothing: not the sign-in, not
	// a reset, and its own links no longer confirm it.
	if got, err := e.svc.SignIn(ctx, "new@example.com", goodPass, ip); err != nil || got != id {
		t.Errorf("SignIn = %q, %v", got, err)
	}
	_, err = e.svc.SignIn(ctx, "new@example.com", "the squatter's password", ip)
	wantErr(t, err, account.ErrInvalidCredentials)
	_, err = e.svc.ConfirmRegistration(ctx, squat.Mail.Token, goodPass, ip)
	wantErr(t, err, account.ErrInvalidToken)
	_, err = e.svc.Reset(ctx, squatReset.Token, goodPass, ip)
	wantErr(t, err, account.ErrInvalidToken)
	if u, _ := e.store.UserByID(ctx, squat.UserID); u == nil || u.Verified {
		t.Errorf("the registration = %+v", u)
	}
}

// The added address counts as the account's wherever an address is asked for.
func TestAnAddedAddressIsTaken(t *testing.T) {
	e := setup(t, func(c *account.Config) { c.TellOwner = true })
	id := e.withAdded("s1", "ada@gmail.com", "ada@work.example")
	other := e.verified("bob@example.com")

	_, err := e.svc.Register(ctx, "ada@work.example", goodPass, "", ip)
	wantErr(t, err, account.ErrEmailTaken)
	told := func(m *account.Mail, kind account.MailKind) {
		t.Helper()
		if m == nil || m.Kind != kind || m.To != "ada@work.example" || m.Token != "" ||
			m.Ways == nil || !m.Ways.Password || !slices.Equal(m.Ways.Providers, []string{"google"}) {
			t.Errorf("mail = %+v, want %s to the address itself", m, kind)
		}
	}
	told(e.run(e.svc.RegisterLater(ctx, "ada@work.example", "", ip)), account.MailAlreadyRegistered)
	told(e.run(e.svc.ResendVerification(ctx, "ada@work.example", ip)), account.MailAlreadyRegistered)
	carol := e.viaGoogle("s3", "carol@gmail.com")
	_, m := e.addEmail(carol, "ada@work.example")
	told(m, account.MailAddressTaken)

	if req, err := e.svc.ChangeEmail(ctx, other, "ada@work.example", goodPass); err != nil || req.Mail != nil {
		t.Errorf("ChangeEmail = %+v, %v, want no link", req, err)
	}
	// Google for Ada's work address is not a new account: hers has it.
	_, err = e.svc.SignInWithIdentity(ctx, account.Identity{Provider: "github", Subject: "7", Email: "ada@work.example", EmailVerified: true}, true)
	wantErr(t, err, account.ErrSignInFirst)
	in, err := e.svc.SignInWithIdentity(ctx, account.Identity{Provider: "apple", Subject: "8", Email: "ada@work.example", EmailVerified: true, HostsMailbox: true}, true)
	if err != nil || in.UserID != id || in.Created || !in.Linked || in.NoticeTo != "ada@gmail.com" {
		t.Errorf("a provider that runs the mailbox = %+v, %v", in, err)
	}
	_, err = e.svc.SignInWithIdentity(ctx, account.Identity{Provider: "google", Subject: "s9", Email: "ada@work.example", EmailVerified: true, HostsMailbox: true}, true)
	wantErr(t, err, account.ErrIdentityConflict)
}

// A change of address asked for before another account added that address.
func TestConfirmEmailChangeToAnAddedAddress(t *testing.T) {
	e := setup(t, nil)
	bob := e.verified("bob@example.com")
	req, err := e.svc.ChangeEmail(ctx, bob, "ada@work.example", goodPass)
	if err != nil || req.Mail == nil {
		t.Fatalf("ChangeEmail = %+v, %v", req, err)
	}
	ada := e.withAdded("s1", "ada@gmail.com", "ada@work.example")
	_, err = e.svc.ConfirmEmailChange(ctx, bob, "", req.Mail.Token, ip)
	wantErr(t, err, account.ErrEmailTaken)

	// Ada herself may make it her account's own address.
	req, err = e.svc.ChangeEmail(ctx, ada, "ada@work.example", goodPass)
	if err != nil || req.Mail == nil {
		t.Fatalf("ChangeEmail to the own added address = %+v, %v", req, err)
	}
	if done, err := e.svc.ConfirmEmailChange(ctx, ada, "", req.Mail.Token, ip); err != nil || done.Email != "ada@work.example" {
		t.Errorf("ConfirmEmailChange = %+v, %v", done, err)
	}
}

// "Forgot password" works with either address, and the link goes to the one
// that was typed.
func TestForgotWithTheAddedAddress(t *testing.T) {
	e := setup(t, nil)
	id := e.withAdded("s1", "ada@gmail.com", "ada@work.example")
	for i, email := range []string{"ada@work.example", "ada@gmail.com"} {
		m := e.run(e.svc.Forgot(ctx, email, ip))
		if m == nil || m.Kind != account.MailReset || m.To != email {
			t.Fatalf("Forgot(%s) = %+v", email, m)
		}
		if got, err := e.svc.InspectReset(ctx, m.Token, ip); err != nil || got != email {
			t.Errorf("InspectReset = %q, %v", got, err)
		}
		plain := goodPass + string(rune('a'+i))
		if got, err := e.svc.Reset(ctx, m.Token, plain, ip); err != nil || got != id {
			t.Fatalf("Reset = %q, %v", got, err)
		}
		if got, err := e.svc.SignIn(ctx, "ada@work.example", plain, ip); err != nil || got != id {
			t.Errorf("SignIn = %q, %v", got, err)
		}
	}
	// Taken off the account, it signs in no more, and its open link is void.
	m := e.run(e.svc.Forgot(ctx, "ada@work.example", ip))
	if to, err := e.svc.RemoveIdentity(ctx, id, account.EmailProvider, "", account.Proof{SignedInAt: e.now}); err != nil || to != "ada@gmail.com" {
		t.Fatalf("RemoveIdentity = %q, %v", to, err)
	}
	_, err := e.svc.Reset(ctx, m.Token, goodPass, ip)
	wantErr(t, err, account.ErrInvalidToken)
	_, err = e.svc.SignIn(ctx, "ada@work.example", goodPass+"b", ip)
	wantErr(t, err, account.ErrInvalidCredentials)
}

// The two kinds of link share a purpose. Neither page takes the other's, or a
// link to add an address could move the account's own.
func TestAddAndChangeLinksDoNotMix(t *testing.T) {
	e := setup(t, nil)
	id := e.viaGoogle("s1", "ada@gmail.com")
	_, mail := e.addEmail(id, "new@example.com")
	_, err := e.svc.ConfirmEmailChange(ctx, id, "", mail.Token, ip)
	wantErr(t, err, account.ErrInvalidToken)
	if _, err := e.svc.InspectEmailSignIn(ctx, id, mail.Token, ip); err != nil {
		t.Errorf("the refused page used the link up: %v", err)
	}
	req, err := e.svc.ChangeEmail(ctx, id, "new@example.com", "")
	if err != nil {
		t.Fatal(err)
	}
	_, err = e.svc.ConfirmEmailSignIn(ctx, id, "", req.Mail.Token, goodPass, ip)
	wantErr(t, err, account.ErrInvalidToken)
	if e.user("ada@gmail.com").PasswordHash != "" {
		t.Error("a password was set")
	}
}

// Nothing from outside may speak for an address.
func TestNoProviderIsNamedEmail(t *testing.T) {
	e := setup(t, nil)
	id := e.viaGoogle("s1", "ada@gmail.com")
	fake := account.Identity{Provider: account.EmailProvider, Subject: "bob@example.com", Email: "bob@example.com", EmailVerified: true, HostsMailbox: true}
	_, err := e.svc.SignInWithIdentity(ctx, fake, true)
	wantErr(t, err, account.ErrInvalid)
	_, err = e.svc.AddIdentity(ctx, id, account.AddData(id), fake)
	wantErr(t, err, account.ErrInvalid)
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
		"too long to store":   {id, strings.Repeat("a", 250) + "@example.com", fresh, account.ErrInvalid},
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

// The address is on the account all the same, so its owner is still to be told;
// "forgot password" with it, or adding it again, finishes it.
func TestConfirmEmailSignInWhenThePasswordFails(t *testing.T) {
	e := setup(t, func(c *account.Config) { c.Store = noPassword{c.Store} })
	id := e.viaGoogle("s1", "ada@gmail.com")
	_, mail := e.addEmail(id, "new@example.com")
	done, err := e.svc.ConfirmEmailSignIn(ctx, id, "", mail.Token, goodPass, ip)
	wantErr(t, err, errStore)
	if done == nil || done.NoticeTo != "ada@gmail.com" || done.Email != "new@example.com" {
		t.Fatalf("ConfirmEmailSignIn = %+v", done)
	}
	if _, m := e.addEmail(id, "new@example.com"); m == nil || m.Kind != account.MailReset || m.To != "new@example.com" {
		t.Errorf("adding it again = %+v", m)
	}
	_, mail = e.addEmail(id, "third@example.com")
	_, err = e.svc.ConfirmEmailSignIn(ctx, id, "", mail.Token, goodPass, ip)
	wantErr(t, err, account.ErrIdentityConflict)
	reset := e.run(e.svc.Forgot(ctx, "new@example.com", ip))
	if got, err := e.svc.Reset(ctx, reset.Token, goodPass, ip); err != nil || got != id {
		t.Errorf("Reset = %q, %v", got, err)
	}
}
