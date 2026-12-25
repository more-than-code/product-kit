package account_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/account"
)

func gmail(subject, email string) account.Identity {
	return account.Identity{Provider: "google", Subject: subject, Email: email, EmailVerified: true, HostsMailbox: true, Label: email}
}

func octocat(subject, email string) account.Identity {
	return account.Identity{Provider: "github", Subject: subject, Email: email, EmailVerified: true, Label: "octocat"}
}

func (e *env) methods(id string, signedInAt time.Time) *account.Methods {
	e.t.Helper()
	m, err := e.svc.Methods(ctx, id, signedInAt)
	if err != nil {
		e.t.Fatal(err)
	}
	return m
}

func (e *env) add(userID string, id account.Identity) {
	e.t.Helper()
	if _, err := e.svc.AddIdentity(ctx, userID, account.AddData(userID), id); err != nil {
		e.t.Fatal(err)
	}
}

func TestIdentityJoinsAProvenAccountOnlyFromTheMailboxHost(t *testing.T) {
	e := setup(t, nil)
	id := e.verified("ada@example.com")
	sess := e.session(id)

	// An unverified claim never joins, whoever makes it.
	unverified := gmail("s1", "ada@example.com")
	unverified.EmailVerified = false
	_, err := e.svc.SignInWithIdentity(ctx, unverified, true)
	wantErr(t, err, account.ErrIdentityUnverified)

	// A provider that verified the address but does not run the mailbox.
	for range 2 {
		_, err = e.svc.SignInWithIdentity(ctx, octocat("7", "ada@example.com"), true)
		wantErr(t, err, account.ErrSignInFirst)
	}
	if m := e.methods(id, e.now); len(m.Identities) != 0 || !m.Password {
		t.Fatalf("a refused sign-in changed the methods: %+v", m)
	}

	got, err := e.svc.SignInWithIdentity(ctx, gmail("s1", "Ada@Example.com"), false)
	if err != nil || got.UserID != id || !got.Linked || got.Created || got.NoticeTo != "ada@example.com" {
		t.Fatalf("SignInWithIdentity = %+v, %v", got, err)
	}
	if e.live(sess) == nil {
		t.Error("joining signed a proven account's device out")
	}
	if _, err := e.svc.SignIn(ctx, "ada@example.com", goodPass, ip); err != nil {
		t.Errorf("the password stopped working: %v", err)
	}
	// The second time it is known by its number: nothing to tell.
	again, err := e.svc.SignInWithIdentity(ctx, gmail("s1", "ada@example.com"), false)
	if err != nil || again.UserID != id || again.Linked || again.NoticeTo != "" {
		t.Fatalf("second sign-in = %+v, %v", again, err)
	}
	// Another number with that address: the address may have passed on.
	_, err = e.svc.SignInWithIdentity(ctx, gmail("s2", "ada@example.com"), false)
	wantErr(t, err, account.ErrIdentityConflict)
}

// An account nobody proved is no reason to refuse: any provider that checked
// the address takes it over, and the stranger who registered it hears nothing.
func TestAnyVerifiedIdentityTakesAnUnprovenAccountOver(t *testing.T) {
	e := setup(t, nil)
	reg, err := e.svc.Register(ctx, "ada@example.com", goodPass, "", ip)
	if err != nil {
		t.Fatal(err)
	}
	got, err := e.svc.SignInWithIdentity(ctx, octocat("7", "ada@example.com"), false)
	if err != nil || got.UserID != reg.UserID || !got.Linked || got.NoticeTo != "" {
		t.Fatalf("SignInWithIdentity = %+v, %v", got, err)
	}
	if u := e.user("ada@example.com"); !u.Verified || u.PasswordHash != "" {
		t.Errorf("after the takeover: %+v", u)
	}
}

func TestSignInKeepsTheLabelCurrent(t *testing.T) {
	e := setup(t, nil)
	in, err := e.svc.SignInWithIdentity(ctx, octocat("7", "ada@example.com"), true)
	if err != nil {
		t.Fatal(err)
	}
	label := func(want string) {
		t.Helper()
		if ids := e.methods(in.UserID, e.now).Identities; len(ids) != 1 || ids[0] != (account.LinkedIdentity{Provider: "github", Label: want}) {
			t.Errorf("Identities = %+v, want label %q", ids, want)
		}
	}
	label("octocat")
	renamed := octocat("7", "")
	renamed.Label = " octocat-2 "
	for _, id := range []account.Identity{renamed, {Provider: "github", Subject: "7"}} { // the second has nothing to show
		if _, err := e.svc.SignInWithIdentity(ctx, id, false); err != nil {
			t.Fatal(err)
		}
		label("octocat-2")
	}
	// With no label the address is shown, bounded.
	long := octocat("7", strings.Repeat("a", 400))
	long.Label = ""
	if _, err := e.svc.SignInWithIdentity(ctx, long, false); err != nil {
		t.Fatal(err)
	}
	label(strings.Repeat("a", 320))
}

// provenMeanwhile answers UserByEmail as it was before the owner confirmed
// the address in another request, once.
type provenMeanwhile struct {
	account.Store
	stale bool
}

func (s *provenMeanwhile) UserByEmail(ctx context.Context, email string) (*account.User, error) {
	u, err := s.Store.UserByEmail(ctx, email)
	if u != nil && s.stale {
		s.stale = false
		u.Verified = false
	}
	return u, err
}

func TestAccountProvenDuringTheSignIn(t *testing.T) {
	racing := &provenMeanwhile{}
	e := setup(t, func(c *account.Config) { racing.Store = c.Store; c.Store = racing })
	id := e.verified("ada@example.com")

	racing.stale = true
	_, err := e.svc.SignInWithIdentity(ctx, octocat("7", "ada@example.com"), true)
	wantErr(t, err, account.ErrSignInFirst)

	racing.stale = true
	in, err := e.svc.SignInWithIdentity(ctx, gmail("s1", "ada@example.com"), true)
	if err != nil || in.UserID != id || in.NoticeTo != "ada@example.com" {
		t.Fatalf("SignInWithIdentity = %+v, %v; the owner must be told", in, err)
	}
	if u := e.user("ada@example.com"); u.PasswordHash == "" {
		t.Error("a proven account was taken over")
	}
}

func TestMethods(t *testing.T) {
	e := setup(t, nil)
	id := e.verified("ada@example.com")
	b, err := json.Marshal(e.methods(id, e.now.Add(-account.ProofTTL)))
	if err != nil || string(b) != `{"password":true,"identities":[],"fresh":true}` {
		t.Errorf("Methods as JSON = %s, %v", b, err)
	}
	e.add(id, octocat("7", ""))
	b, _ = json.Marshal(e.methods(id, e.now.Add(-account.ProofTTL-time.Second)))
	if string(b) != `{"password":true,"identities":[{"provider":"github","label":"octocat"}],"fresh":false}` {
		t.Errorf("Methods as JSON = %s", b)
	}
	if e.methods(id, time.Time{}).Fresh {
		t.Error("a session with no sign-in time counts as fresh")
	}
	_, err = e.svc.Methods(ctx, "nobody", e.now)
	wantErr(t, err, account.ErrNoAccount)
}

func TestProveOwner(t *testing.T) {
	e := setup(t, nil)
	withPassword := e.verified("ada@example.com")
	in, err := e.svc.SignInWithIdentity(ctx, gmail("s1", "bob@example.com"), true)
	if err != nil {
		t.Fatal(err)
	}
	old := e.now.Add(-time.Hour)
	for name, c := range map[string]struct {
		user  string
		proof account.Proof
		want  error
	}{
		"just signed in":                        {in.UserID, account.Proof{SignedInAt: e.now}, nil},
		"the password":                          {withPassword, account.Proof{SignedInAt: old, Password: goodPass}, nil},
		"an old session":                        {withPassword, account.Proof{SignedInAt: old}, account.ErrProofNeeded},
		"a wrong password":                      {withPassword, account.Proof{SignedInAt: old, Password: "wrong"}, account.ErrWrongPassword},
		"a password too long":                   {withPassword, account.Proof{SignedInAt: e.now, Password: strings.Repeat("a", 5000)}, account.ErrInvalid},
		"a password for an account without one": {in.UserID, account.Proof{SignedInAt: old, Password: goodPass}, account.ErrProofNeeded},
		"no account":                            {"nobody", account.Proof{SignedInAt: e.now}, account.ErrNoAccount},
	} {
		if err := e.svc.ProveOwner(ctx, c.user, c.proof); err != c.want {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
}

// Limits written before the flows existed still bound the password guesses.
func TestProofsAreLimited(t *testing.T) {
	e := setup(t, func(c *account.Config) {
		c.Limits = account.DefaultLimits()
		c.Limits.Methods = account.Rule{}
	})
	id := e.verified("ada@example.com")
	add := func() error { return e.svc.ProveOwner(ctx, id, account.Proof{Password: "wrong"}) }
	for range 10 {
		wantErr(t, add(), account.ErrWrongPassword)
	}
	wantLimited(t, add())
	_, err := e.svc.RemoveIdentity(ctx, id, "google", "", account.Proof{Password: goodPass})
	wantLimited(t, err)
	e.now = e.now.Add(time.Hour)
	if err := e.svc.ProveOwner(ctx, id, account.Proof{Password: goodPass}); err != nil {
		t.Errorf("the next hour: %v", err)
	}
}

func TestAddIdentity(t *testing.T) {
	e := setup(t, nil)
	ada, bob := e.verified("ada@example.com"), e.verified("bob@example.com")
	device := e.session(ada)

	// The provider's address is another one, and not even verified.
	id := account.Identity{Provider: "github", Subject: "7", Email: "work@corp.example", Label: "octocat"}
	for name, data := range map[string]string{
		"another account's handshake": account.AddData(bob),
		"a sign-in":                   "age=1",
		"no note":                     "",
	} {
		_, err := e.svc.AddIdentity(ctx, ada, data, id)
		if err != account.ErrWrongAccount {
			t.Errorf("%s: %v, want ErrWrongAccount", name, err)
		}
	}
	// Signed out meanwhile.
	_, err := e.svc.AddIdentity(ctx, "", account.AddData(""), id)
	wantErr(t, err, account.ErrWrongAccount)
	_, err = e.svc.AddIdentity(ctx, "nobody", account.AddData("nobody"), id)
	wantErr(t, err, account.ErrNoAccount)
	_, err = e.svc.AddIdentity(ctx, ada, account.AddData(ada), account.Identity{Provider: "github"})
	wantErr(t, err, account.ErrInvalid)
	if n := len(e.methods(ada, e.now).Identities); n != 0 {
		t.Fatalf("refused adds stored %d identities", n)
	}

	notice, err := e.svc.AddIdentity(ctx, ada, account.AddData(ada), id)
	if err != nil || notice != "ada@example.com" {
		t.Fatalf("AddIdentity = %q, %v", notice, err)
	}
	if e.live(device) == nil {
		t.Error("adding a method signed a device out")
	}
	if u := e.user("ada@example.com"); u == nil || u.PasswordHash == "" {
		t.Error("adding a method changed the address or the password")
	}
	if in, err := e.svc.SignInWithIdentity(ctx, id, false); err != nil || in.UserID != ada {
		t.Errorf("signing in with it = %+v, %v", in, err)
	}
	// Again: nothing new, so nothing to tell.
	if notice, err := e.svc.AddIdentity(ctx, ada, account.AddData(ada), id); err != nil || notice != "" {
		t.Errorf("adding it again = %q, %v", notice, err)
	}
	_, err = e.svc.AddIdentity(ctx, bob, account.AddData(bob), id)
	wantErr(t, err, account.ErrIdentityTaken)
	_, err = e.svc.AddIdentity(ctx, ada, account.AddData(ada), octocat("8", ""))
	wantErr(t, err, account.ErrIdentityConflict)
}

// Whoever opened an account without confirming its address may not own the
// address. A method they added would outlive the owner's takeover, which
// clears the password, the sessions and the links, and still sign them in.
func TestAddIdentityNeedsAProvenAddress(t *testing.T) {
	e := setup(t, nil)
	if _, err := e.svc.Register(ctx, "ada@example.com", goodPass, "", ip); err != nil {
		t.Fatal(err)
	}
	id := e.user("ada@example.com").ID
	theirs := octocat("7", "someone@example.com")
	_, err := e.svc.AddIdentity(ctx, id, account.AddData(id), theirs)
	wantErr(t, err, account.ErrEmailUnverified)
	if n := len(e.methods(id, e.now).Identities); n != 0 {
		t.Fatalf("the refused add stored %d identities", n)
	}

	// The owner proves the address. The other sign-in still opens nothing.
	if in, err := e.svc.SignInWithIdentity(ctx, gmail("1", "ada@example.com"), false); err != nil || in.UserID != id {
		t.Fatalf("the owner's sign-in = %+v, %v", in, err)
	}
	if u, err := e.store.UserByIdentity(ctx, "github", "7"); err != nil || u != nil {
		t.Errorf("the other sign-in belongs to %+v, %v", u, err)
	}
	// Proven now, so the owner can add their own.
	e.add(id, octocat("8", "ada@example.com"))
}

func TestIsAdd(t *testing.T) {
	if !account.IsAdd(account.AddData("42")) || !account.IsAdd(account.AddData("")) || account.IsAdd("age=1") || account.IsAdd("") {
		t.Error("IsAdd does not tell an add from a sign-in")
	}
}

func TestRemoveIdentity(t *testing.T) {
	e := setup(t, nil)
	in, err := e.svc.SignInWithIdentity(ctx, gmail("s1", "ada@example.com"), true)
	if err != nil {
		t.Fatal(err)
	}
	id := in.UserID
	here, there := e.session(id), e.session(id)
	keep := e.live(here).ID
	fresh := account.Proof{SignedInAt: e.now}

	_, err = e.svc.RemoveIdentity(ctx, id, "google", keep, account.Proof{})
	wantErr(t, err, account.ErrProofNeeded)
	_, err = e.svc.RemoveIdentity(ctx, id, "google", keep, fresh)
	wantErr(t, err, account.ErrLastMethod)
	if notice, err := e.svc.RemoveIdentity(ctx, id, "github", keep, fresh); err != nil || notice != "" {
		t.Errorf("removing what is not there = %q, %v", notice, err)
	}
	if e.live(there) == nil {
		t.Fatal("a refused removal signed a device out")
	}

	e.add(id, octocat("7", ""))
	notice, err := e.svc.RemoveIdentity(ctx, id, "google", keep, fresh)
	if err != nil || notice != "ada@example.com" {
		t.Fatalf("RemoveIdentity = %q, %v", notice, err)
	}
	if e.live(here) == nil || e.live(there) != nil {
		t.Error("only this device must stay signed in")
	}
	// The address is still the account's: Google, which runs the mailbox,
	// joins again; the owner is told.
	back, err := e.svc.SignInWithIdentity(ctx, gmail("s1", "ada@example.com"), true)
	if err != nil || back.UserID != id || back.NoticeTo == "" {
		t.Errorf("signing in with the removed method = %+v, %v", back, err)
	}
}
