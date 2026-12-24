package accounttest

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/account"
	"github.com/more-than-code/product-kit/server/session"
	"github.com/more-than-code/product-kit/server/token"
)

// Fixture is one fresh store for one contract test.
type Fixture struct {
	// Store holds no user or link yet.
	Store account.Store
	// Sessions is the product's session store over the same database, so
	// Run can check that the steps that sign devices out delete from it.
	Sessions session.Store
	// Limits is the product's rate-limit store; nil skips its checks.
	Limits account.LimitStore
	// WithoutPassword says that the product calls RegisterWithoutPassword:
	// the suite also checks that an unverified account with no password can be
	// stored, and that a verify link without one keeps its registration's name.
	WithoutPassword bool
}

// Run is the account.Store contract (and the account.LimitStore contract
// when Fixture.Limits is set). newFixture is called once per subtest and
// must return fresh, isolated stores.
//
// It checks: users are created once per address and once per identity, and
// found by id, address and identity; a link is consumed once, of two
// concurrent consumes exactly one wins, an expired link or one of another
// purpose is not consumed, and a peek uses nothing up; a new reset or
// change-email link voids the older one while verify links are kept;
// confirming a registration sets its own password, proves the address,
// voids the other verify links and deletes every session, and changes
// nothing once the account moved to another address or is already verified; an email change
// deletes an unverified holder, stops at a verified one, and signs every
// device but the kept one out; a reset deletes
// every session and link; a password change voids reset links and signs the
// other devices out only when asked; linking an identity takes an
// unverified account over, leaves a verified one alone, and refuses a
// second subject of one provider; and the limit counts to its limit, per
// bucket and window, also under concurrency.
//
// With Fixture.WithoutPassword one more subtest runs, on a registration that
// has no password.
func Run(t *testing.T, newFixture func(t *testing.T) Fixture) {
	t.Helper()
	ctx := context.Background()
	// Whole seconds: a store may keep less precision than the clock.
	t0 := time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)

	mkUser := func(t *testing.T, f Fixture, email string, verified bool) string {
		t.Helper()
		id, created, err := f.Store.CreateUser(ctx, account.NewUser{Email: email, Name: "Name", PasswordHash: "hash-of-" + email, Verified: verified})
		if err != nil || !created || id == "" {
			t.Fatalf("CreateUser(%s) = %q, %v, %v", email, id, created, err)
		}
		return id
	}
	user := func(t *testing.T, f Fixture, id string) *account.User {
		t.Helper()
		u, err := f.Store.UserByID(ctx, id)
		if err != nil {
			t.Fatalf("UserByID: %v", err)
		}
		return u
	}
	mkLink := func(t *testing.T, f Fixture, userID string, p account.Purpose, email string, pending *account.Pending) []byte {
		t.Helper()
		hash := token.Hash(token.New("tst_"))
		err := f.Store.IssueLink(ctx, account.NewLink{UserID: userID, Purpose: p, TokenHash: hash, Email: email, Pending: pending, CreatedAt: t0, ExpiresAt: t0.Add(time.Hour)})
		if err != nil {
			t.Fatalf("IssueLink: %v", err)
		}
		return hash
	}
	all := []account.Purpose{account.PurposeVerify, account.PurposeReset, account.PurposeChangeEmail}
	// liveLink reports whether the link is still usable, without using it.
	liveLink := func(t *testing.T, f Fixture, hash []byte) bool {
		t.Helper()
		for _, p := range all {
			l, err := f.Store.PeekLink(ctx, hash, p, t0)
			if err != nil {
				t.Fatalf("PeekLink: %v", err)
			}
			if l != nil {
				return true
			}
		}
		return false
	}
	mkSession := func(t *testing.T, f Fixture, userID string) (id string, hash []byte) {
		t.Helper()
		hash = token.Hash(token.New("tss_"))
		id, err := f.Sessions.Create(ctx, session.Create{UserID: userID, TokenHash: hash, CreatedAt: t0, ExpiresAt: t0.Add(time.Hour)})
		if err != nil {
			t.Fatalf("Sessions.Create: %v", err)
		}
		return id, hash
	}
	liveSession := func(t *testing.T, f Fixture, hash []byte) bool {
		t.Helper()
		s, err := f.Sessions.ByTokenHash(ctx, hash)
		if err != nil {
			t.Fatalf("Sessions.ByTokenHash: %v", err)
		}
		return s != nil
	}

	// Asked once outside the subtests: one that does not apply is not run,
	// rather than skipped.
	withoutPassword := newFixture(t).WithoutPassword

	t.Run("users", func(t *testing.T) {
		f := newFixture(t)
		id := mkUser(t, f, "a@example.com", false)
		u := user(t, f, id)
		if u == nil || u.ID != id || u.Email != "a@example.com" || u.PasswordHash != "hash-of-a@example.com" || u.Verified {
			t.Fatalf("read back %+v", u)
		}
		if byEmail, err := f.Store.UserByEmail(ctx, "a@example.com"); err != nil || byEmail == nil || byEmail.ID != id {
			t.Errorf("UserByEmail = %+v, %v", byEmail, err)
		}
		if none, err := f.Store.UserByEmail(ctx, "nobody@example.com"); err != nil || none != nil {
			t.Errorf("UserByEmail for no account = %+v, %v", none, err)
		}
		if _, created, err := f.Store.CreateUser(ctx, account.NewUser{Email: "a@example.com", PasswordHash: "other"}); err != nil || created {
			t.Errorf("a second account for one address: created %v, %v", created, err)
		}
		if got := user(t, f, id); got.PasswordHash != "hash-of-a@example.com" {
			t.Error("the refused registration changed the account")
		}

		gid, created, err := f.Store.CreateUser(ctx, account.NewUser{Email: "g@example.com", Name: "G", Verified: true, Identity: &account.Identity{Provider: "google", Subject: "sub-1"}})
		if err != nil || !created {
			t.Fatalf("CreateUser with an identity: %v, %v", created, err)
		}
		if g := user(t, f, gid); g == nil || g.PasswordHash != "" || !g.Verified {
			t.Errorf("identity account read back %+v", g)
		}
		if byID, err := f.Store.UserByIdentity(ctx, "google", "sub-1"); err != nil || byID == nil || byID.ID != gid {
			t.Errorf("UserByIdentity = %+v, %v", byID, err)
		}
		if none, err := f.Store.UserByIdentity(ctx, "google", "sub-2"); err != nil || none != nil {
			t.Errorf("UserByIdentity for an unknown subject = %+v, %v", none, err)
		}
		if _, created, err := f.Store.CreateUser(ctx, account.NewUser{Email: "h@example.com", Verified: true, Identity: &account.Identity{Provider: "google", Subject: "sub-1"}}); err != nil || created {
			t.Errorf("a second account for one identity: created %v, %v", created, err)
		}
		if none, _ := f.Store.UserByEmail(ctx, "h@example.com"); none != nil {
			t.Error("the refused identity account was stored")
		}
	})

	t.Run("a link is consumed once", func(t *testing.T) {
		f := newFixture(t)
		id := mkUser(t, f, "a@example.com", false)
		pending := &account.Pending{PasswordHash: "pending-hash", Name: "Pending Name"}
		hash := mkLink(t, f, id, account.PurposeVerify, "a@example.com", pending)

		if l, err := f.Store.ConsumeLink(ctx, hash, []account.Purpose{account.PurposeReset}, t0); err != nil || l != nil {
			t.Fatalf("consumed for another purpose: %+v, %v", l, err)
		}
		if l, err := f.Store.ConsumeLink(ctx, hash, all, t0.Add(time.Hour)); err != nil || l != nil {
			t.Fatalf("consumed at its expiry: %+v, %v", l, err)
		}
		if l, err := f.Store.ConsumeLink(ctx, token.Hash("tst_unknown"), all, t0); err != nil || l != nil {
			t.Fatalf("consumed an unknown link: %+v, %v", l, err)
		}
		l, err := f.Store.PeekLink(ctx, hash, account.PurposeVerify, t0)
		if err != nil || l == nil {
			t.Fatalf("PeekLink = %+v, %v", l, err)
		}
		if l.UserID != id || l.Purpose != account.PurposeVerify || l.Email != "a@example.com" {
			t.Errorf("peeked link read back %+v", l)
		}
		l, err = f.Store.ConsumeLink(ctx, hash, all, t0)
		if err != nil || l == nil {
			t.Fatalf("ConsumeLink = %+v, %v", l, err)
		}
		if l.UserID != id || l.Purpose != account.PurposeVerify || l.Email != "a@example.com" || l.Pending == nil || *l.Pending != *pending {
			t.Errorf("link read back %+v (pending %+v)", l, l.Pending)
		}
		if again, err := f.Store.ConsumeLink(ctx, hash, all, t0); err != nil || again != nil {
			t.Errorf("consumed twice: %+v, %v", again, err)
		}
		if peek, _ := f.Store.PeekLink(ctx, hash, account.PurposeVerify, t0); peek != nil {
			t.Error("a used link still peeks")
		}

		plain := mkLink(t, f, id, account.PurposeReset, "a@example.com", nil)
		if l, _ := f.Store.ConsumeLink(ctx, plain, all, t0); l == nil || l.Pending != nil {
			t.Errorf("a link with no registration read back %+v", l)
		}
	})

	t.Run("of two concurrent consumes one wins", func(t *testing.T) {
		f := newFixture(t)
		id := mkUser(t, f, "a@example.com", true)
		for range 20 {
			hash := mkLink(t, f, id, account.PurposeReset, "a@example.com", nil)
			var wg sync.WaitGroup
			got := make([]bool, 2)
			for i := range got {
				wg.Add(1)
				go func() {
					defer wg.Done()
					l, err := f.Store.ConsumeLink(ctx, hash, all, t0)
					got[i] = err == nil && l != nil
				}()
			}
			wg.Wait()
			if got[0] == got[1] {
				t.Fatalf("concurrent consumes: %v", got)
			}
		}
	})

	t.Run("a newer reset or change-email link voids the older", func(t *testing.T) {
		f := newFixture(t)
		id := mkUser(t, f, "a@example.com", true)
		other := mkUser(t, f, "b@example.com", true)
		v1 := mkLink(t, f, id, account.PurposeVerify, "a@example.com", nil)
		r1 := mkLink(t, f, id, account.PurposeReset, "a@example.com", nil)
		c1 := mkLink(t, f, id, account.PurposeChangeEmail, "new@example.com", nil)
		otherReset := mkLink(t, f, other, account.PurposeReset, "b@example.com", nil)
		v2 := mkLink(t, f, id, account.PurposeVerify, "a@example.com", nil)
		r2 := mkLink(t, f, id, account.PurposeReset, "a@example.com", nil)
		if liveLink(t, f, r1) || !liveLink(t, f, r2) {
			t.Error("the older reset link survived, or the newer did not")
		}
		if !liveLink(t, f, c1) || !liveLink(t, f, otherReset) {
			t.Error("a new reset link voided another purpose's or another user's link")
		}
		c2 := mkLink(t, f, id, account.PurposeChangeEmail, "newer@example.com", nil)
		if liveLink(t, f, c1) || !liveLink(t, f, c2) {
			t.Error("the older change-email link survived, or the newer did not")
		}
		if !liveLink(t, f, v1) || !liveLink(t, f, v2) {
			t.Error("a verify link was voided: each carries its own registration")
		}

		if err := f.Store.VoidLinks(ctx, id, account.PurposeChangeEmail); err != nil {
			t.Fatal(err)
		}
		if liveLink(t, f, c2) || !liveLink(t, f, r2) || !liveLink(t, f, v1) {
			t.Error("VoidLinks for one purpose removed the wrong links")
		}
		if err := f.Store.VoidLinks(ctx, id); err != nil {
			t.Fatal(err)
		}
		if liveLink(t, f, r2) || liveLink(t, f, v1) || liveLink(t, f, v2) || !liveLink(t, f, otherReset) {
			t.Error("VoidLinks for all purposes left a link, or removed another user's")
		}
	})

	t.Run("confirm a registration", func(t *testing.T) {
		f := newFixture(t)
		id := mkUser(t, f, "a@example.com", false)
		mine := &account.Pending{PasswordHash: "my-hash", Name: "Me"}
		otherVerify := mkLink(t, f, id, account.PurposeVerify, "a@example.com", &account.Pending{PasswordHash: "stranger", Name: "Stranger"})
		reset := mkLink(t, f, id, account.PurposeReset, "a@example.com", nil)
		_, sess := mkSession(t, f, id)
		otherUser := mkUser(t, f, "b@example.com", true)
		_, otherSess := mkSession(t, f, otherUser)

		if ok, err := f.Store.ConfirmRegistration(ctx, id, "moved@example.com", mine); err != nil || ok {
			t.Fatalf("confirmed for an address the account does not have: %v, %v", ok, err)
		}
		if u := user(t, f, id); u.Verified || u.PasswordHash != "hash-of-a@example.com" || !liveSession(t, f, sess) || !liveLink(t, f, otherVerify) {
			t.Fatal("the refused confirmation changed something")
		}

		if ok, err := f.Store.ConfirmRegistration(ctx, id, "a@example.com", mine); err != nil || !ok {
			t.Fatalf("ConfirmRegistration = %v, %v", ok, err)
		}
		if u := user(t, f, id); !u.Verified || u.PasswordHash != "my-hash" {
			t.Errorf("after confirming: %+v", u)
		}
		if liveLink(t, f, otherVerify) {
			t.Error("another registration's verify link survived")
		}
		if !liveLink(t, f, reset) {
			t.Error("a reset link was voided by a confirmation")
		}
		if liveSession(t, f, sess) || !liveSession(t, f, otherSess) {
			t.Error("the account's session survived, or another user's went")
		}
	})

	if withoutPassword {
		t.Run("a registration without a password", func(t *testing.T) {
			f := newFixture(t)
			id, created, err := f.Store.CreateUser(ctx, account.NewUser{Email: "a@example.com", Name: "Name"})
			if err != nil || !created {
				t.Fatalf("CreateUser = %v, %v", created, err)
			}
			if u := user(t, f, id); u == nil || u.PasswordHash != "" || u.Verified {
				t.Fatalf("account read back %+v", u)
			}
			hash := mkLink(t, f, id, account.PurposeVerify, "a@example.com", &account.Pending{Name: "Me"})
			peeked, err := f.Store.PeekLink(ctx, hash, account.PurposeVerify, t0)
			if err != nil {
				t.Fatalf("PeekLink: %v", err)
			}
			used, err := f.Store.ConsumeLink(ctx, hash, all, t0)
			if err != nil {
				t.Fatalf("ConsumeLink: %v", err)
			}
			for name, l := range map[string]*account.Link{"peeked": peeked, "consumed": used} {
				if l == nil || l.Pending == nil || *l.Pending != (account.Pending{Name: "Me"}) {
					t.Errorf("%s link lost its registration: %+v", name, l)
				}
			}
			if ok, err := f.Store.ConfirmRegistration(ctx, id, "a@example.com", &account.Pending{PasswordHash: "chosen", Name: "Me"}); err != nil || !ok {
				t.Fatalf("ConfirmRegistration = %v, %v", ok, err)
			}
			if u := user(t, f, id); u.PasswordHash != "chosen" || !u.Verified {
				t.Errorf("after the confirmation %+v", u)
			}
		})
	}

	t.Run("confirming changes nothing on a verified account", func(t *testing.T) {
		f := newFixture(t)
		id := mkUser(t, f, "a@example.com", true)
		_, sess := mkSession(t, f, id)
		reset := mkLink(t, f, id, account.PurposeReset, "a@example.com", nil)
		for name, pending := range map[string]*account.Pending{
			"a stranger's registration": {PasswordHash: "stranger", Name: "Stranger"},
			"a resent link":             nil,
		} {
			if ok, err := f.Store.ConfirmRegistration(ctx, id, "a@example.com", pending); err != nil || ok {
				t.Fatalf("%s confirmed on a verified account: %v, %v", name, ok, err)
			}
			if u := user(t, f, id); !u.Verified || u.PasswordHash != "hash-of-a@example.com" || !liveSession(t, f, sess) || !liveLink(t, f, reset) {
				t.Fatalf("%s changed a verified account: %+v", name, u)
			}
		}
	})

	t.Run("confirm a resent link clears the password", func(t *testing.T) {
		f := newFixture(t)
		id := mkUser(t, f, "a@example.com", false)
		if ok, err := f.Store.ConfirmRegistration(ctx, id, "a@example.com", nil); err != nil || !ok {
			t.Fatalf("ConfirmRegistration = %v, %v", ok, err)
		}
		if u := user(t, f, id); !u.Verified || u.PasswordHash != "" {
			t.Errorf("after confirming with no registration: %+v", u)
		}
	})

	t.Run("confirm an email change", func(t *testing.T) {
		f := newFixture(t)
		id := mkUser(t, f, "old@example.com", false)
		verified := mkUser(t, f, "taken@example.com", true)
		squatter := mkUser(t, f, "new@example.com", false)
		change := mkLink(t, f, id, account.PurposeChangeEmail, "other@example.com", nil)
		verify := mkLink(t, f, id, account.PurposeVerify, "old@example.com", nil)
		reset := mkLink(t, f, id, account.PurposeReset, "old@example.com", nil)

		keep, keepHash := mkSession(t, f, id)
		_, otherDevice := mkSession(t, f, id)
		_, otherUser := mkSession(t, f, verified)

		res, err := f.Store.ConfirmEmailChange(ctx, id, "taken@example.com", keep)
		if err != nil || res != account.EmailTaken {
			t.Fatalf("change to a verified account's address = %v, %v", res, err)
		}
		if u := user(t, f, id); u.Email != "old@example.com" || u.Verified || user(t, f, verified) == nil || !liveLink(t, f, change) {
			t.Fatal("the refused change changed something")
		}
		if !liveSession(t, f, keepHash) || !liveSession(t, f, otherDevice) {
			t.Fatal("the refused change signed a device out")
		}

		res, err = f.Store.ConfirmEmailChange(ctx, id, "new@example.com", keep)
		if err != nil || res != account.EmailChanged {
			t.Fatalf("ConfirmEmailChange = %v, %v", res, err)
		}
		if u := user(t, f, id); u.Email != "new@example.com" || !u.Verified || u.PasswordHash != "hash-of-old@example.com" {
			t.Errorf("after the change: %+v", u)
		}
		if user(t, f, squatter) != nil {
			t.Error("the unverified account that held the address is still stored")
		}
		if holder, _ := f.Store.UserByEmail(ctx, "new@example.com"); holder == nil || holder.ID != id {
			t.Errorf("the address belongs to %+v", holder)
		}
		if old, _ := f.Store.UserByEmail(ctx, "old@example.com"); old != nil {
			t.Error("the old address still finds an account")
		}
		if liveLink(t, f, change) || liveLink(t, f, verify) || !liveLink(t, f, reset) {
			t.Error("change-email and verify links must go, the reset link stay")
		}
		if !liveSession(t, f, keepHash) || liveSession(t, f, otherDevice) || !liveSession(t, f, otherUser) {
			t.Error("only the user's sessions other than the kept one must go")
		}

		res, err = f.Store.ConfirmEmailChange(ctx, id, "third@example.com", "")
		if err != nil || res != account.EmailChanged {
			t.Fatalf("ConfirmEmailChange keeping no session = %v, %v", res, err)
		}
		if liveSession(t, f, keepHash) || !liveSession(t, f, otherUser) {
			t.Error("with no session to keep, every session of the user must go and no one else's")
		}
	})

	t.Run("reset a password", func(t *testing.T) {
		f := newFixture(t)
		id := mkUser(t, f, "a@example.com", false)
		change := mkLink(t, f, id, account.PurposeChangeEmail, "new@example.com", nil)
		verify := mkLink(t, f, id, account.PurposeVerify, "a@example.com", nil)
		_, s1 := mkSession(t, f, id)
		_, s2 := mkSession(t, f, id)
		other := mkUser(t, f, "b@example.com", true)
		_, otherSess := mkSession(t, f, other)
		otherLink := mkLink(t, f, other, account.PurposeReset, "b@example.com", nil)

		if ok, err := f.Store.ResetPassword(ctx, id, "moved@example.com", "new-hash"); err != nil || ok {
			t.Fatalf("reset for an address the account does not have: %v, %v", ok, err)
		}
		if u := user(t, f, id); u.PasswordHash != "hash-of-a@example.com" || !liveSession(t, f, s1) || !liveLink(t, f, change) {
			t.Fatal("the refused reset changed something")
		}

		if ok, err := f.Store.ResetPassword(ctx, id, "a@example.com", "new-hash"); err != nil || !ok {
			t.Fatalf("ResetPassword = %v, %v", ok, err)
		}
		if u := user(t, f, id); u.PasswordHash != "new-hash" || !u.Verified {
			t.Errorf("after the reset: %+v", u)
		}
		if liveSession(t, f, s1) || liveSession(t, f, s2) || liveLink(t, f, change) || liveLink(t, f, verify) {
			t.Error("a session or pending link survived the reset")
		}
		if !liveSession(t, f, otherSess) || !liveLink(t, f, otherLink) {
			t.Error("another user's session or link went")
		}
	})

	t.Run("change a password", func(t *testing.T) {
		f := newFixture(t)
		id := mkUser(t, f, "a@example.com", true)
		reset := mkLink(t, f, id, account.PurposeReset, "a@example.com", nil)
		change := mkLink(t, f, id, account.PurposeChangeEmail, "new@example.com", nil)
		keep, keepHash := mkSession(t, f, id)
		_, s2 := mkSession(t, f, id)
		_, s3 := mkSession(t, f, id)

		n, err := f.Store.ChangePassword(ctx, id, "hash-2", keep, false)
		if err != nil || n != 0 {
			t.Fatalf("ChangePassword = %d, %v", n, err)
		}
		if user(t, f, id).PasswordHash != "hash-2" || liveLink(t, f, reset) || !liveLink(t, f, change) {
			t.Error("the password must change, the reset link go and the change-email link stay")
		}
		if !liveSession(t, f, keepHash) || !liveSession(t, f, s2) || !liveSession(t, f, s3) {
			t.Error("a session went though the others were not signed out")
		}

		n, err = f.Store.ChangePassword(ctx, id, "hash-3", keep, true)
		if err != nil || n != 2 {
			t.Fatalf("ChangePassword signing others out = %d, %v; want 2", n, err)
		}
		if user(t, f, id).PasswordHash != "hash-3" || !liveSession(t, f, keepHash) || liveSession(t, f, s2) || liveSession(t, f, s3) {
			t.Error("only the kept session must remain")
		}
	})

	t.Run("link an identity", func(t *testing.T) {
		f := newFixture(t)

		// A verified account keeps its password, sessions and links.
		v := mkUser(t, f, "v@example.com", true)
		_, vSess := mkSession(t, f, v)
		vLink := mkLink(t, f, v, account.PurposeChangeEmail, "new@example.com", nil)
		res, err := f.Store.LinkIdentity(ctx, v, "google", "sub-v")
		if err != nil || res != account.IdentityLinked {
			t.Fatalf("LinkIdentity = %v, %v", res, err)
		}
		if u := user(t, f, v); u.PasswordHash == "" || !liveSession(t, f, vSess) || !liveLink(t, f, vLink) {
			t.Error("linking changed a verified account")
		}
		if by, _ := f.Store.UserByIdentity(ctx, "google", "sub-v"); by == nil || by.ID != v {
			t.Errorf("the linked identity finds %+v", by)
		}
		if res, err := f.Store.LinkIdentity(ctx, v, "google", "sub-v"); err != nil || res != account.IdentityLinked {
			t.Errorf("linking the same identity again = %v, %v", res, err)
		}
		if res, err := f.Store.LinkIdentity(ctx, v, "google", "sub-other"); err != nil || res != account.IdentityConflict {
			t.Errorf("a second subject of one provider = %v, %v; want IdentityConflict", res, err)
		}
		if by, _ := f.Store.UserByIdentity(ctx, "google", "sub-other"); by != nil {
			t.Error("the conflicting identity was linked")
		}

		// An unverified account is taken over.
		u := mkUser(t, f, "u@example.com", false)
		_, uSess := mkSession(t, f, u)
		uLink := mkLink(t, f, u, account.PurposeVerify, "u@example.com", &account.Pending{PasswordHash: "stranger"})
		res, err = f.Store.LinkIdentity(ctx, u, "google", "sub-u")
		if err != nil || res != account.IdentityLinked {
			t.Fatalf("LinkIdentity = %v, %v", res, err)
		}
		if got := user(t, f, u); got.PasswordHash != "" || !got.Verified {
			t.Errorf("after the takeover: %+v", got)
		}
		if liveSession(t, f, uSess) || liveLink(t, f, uLink) {
			t.Error("a session or pending link of the unverified account survived")
		}
		if !liveSession(t, f, vSess) {
			t.Error("another user's session went")
		}
	})

	t.Run("limits", func(t *testing.T) {
		f := newFixture(t)
		if f.Limits == nil {
			t.Skip("Fixture.Limits is nil")
		}
		take := func(bucket string, start time.Time, limit int) bool {
			t.Helper()
			ok, err := f.Limits.Take(ctx, bucket, start, limit)
			if err != nil {
				t.Fatalf("Take: %v", err)
			}
			return ok
		}
		for i := range 3 {
			if !take("kind:ip:abc", t0, 3) {
				t.Fatalf("take %d of 3 refused", i+1)
			}
		}
		if take("kind:ip:abc", t0, 3) {
			t.Error("a fourth take of 3 allowed")
		}
		if !take("kind:ip:other", t0, 3) || !take("kind:ip:abc", t0.Add(time.Minute), 3) {
			t.Error("another bucket or the next window was refused")
		}

		const limit, tries = 5, 40
		var wg sync.WaitGroup
		var mu sync.Mutex
		allowed := 0
		for range tries {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if ok, err := f.Limits.Take(ctx, "kind:ip:burst", t0, limit); err == nil && ok {
					mu.Lock()
					allowed++
					mu.Unlock()
				}
			}()
		}
		wg.Wait()
		if allowed != limit {
			t.Errorf("%d concurrent takes allowed %d, want %d", tries, allowed, limit)
		}

		if err := f.Limits.Prune(ctx, t0.Add(30*time.Second)); err != nil {
			t.Fatalf("Prune: %v", err)
		}
		if !take("kind:ip:abc", t0, 3) {
			t.Error("a pruned window still counts")
		}
		if !take("kind:ip:abc", t0.Add(time.Minute), 3) || !take("kind:ip:abc", t0.Add(time.Minute), 3) || take("kind:ip:abc", t0.Add(time.Minute), 3) {
			t.Error("Prune touched a window that started after its bound")
		}
	})
}
