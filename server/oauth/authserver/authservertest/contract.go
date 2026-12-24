package authservertest

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/oauth/authserver"
	"github.com/more-than-code/product-kit/server/token"
)

// Fixture is one fresh store for one contract test, with a user who has
// access to Reach.
type Fixture[R any] struct {
	// Store is empty: no client, code or token yet.
	Store authserver.Store[R]
	// UserID is a user who may have Reach (the product's foreign keys
	// satisfied).
	UserID string
	Reach  R
	// RemoveAccess takes UserID's access to Reach away, as the product does
	// when a member leaves. Not needed with NoReach.
	RemoveAccess func(t *testing.T)
	// AccessLive reports whether an access token (by hash) still passes the
	// product's Verify, so Run checks that revoking a grant stops its access
	// tokens. Required.
	AccessLive func(t *testing.T, accessHash []byte) bool
	// Scopes are the scopes the suite's codes carry; nil means {"a:read",
	// "b:write"}. A product with one fixed scope sets it, and its store may
	// ignore NewCode.Scopes.
	Scopes []string
	// NoReach says a grant reaches only the user's own account, so there is
	// no access to lose: the "lost access" subtest does not run and
	// RemoveAccess is not needed.
	NoReach bool
	// SingleToken says the store serves a Config.SingleToken server: the
	// suite redeems codes for one token with no refresh hash and no lifetime,
	// checks that it does not expire, and never calls Rotate. The Store must
	// be an authserver.Revoker, or Run fails.
	SingleToken bool
	// TokenExpires says that server sets Config.TokenTTL: the single tokens
	// have a lifetime, and the suite checks that they end with it. Run fails
	// without SingleToken. A store that serves both kinds runs the suite
	// twice.
	TokenExpires bool
}

const needsRevoker = "authservertest: Fixture.SingleToken needs a Store that is an authserver.Revoker"

const needsSingleToken = "authservertest: Fixture.TokenExpires is only for Fixture.SingleToken"

// Run is the Store contract. newFixture is called once per subtest and must
// return a fresh, isolated store, with every Fixture field set.
//
// It checks: a client is stored and read back, and the registration cap
// holds; a code is read without being spent; a code is redeemed once, and a
// second redemption revokes the grant; of two concurrent redemptions exactly
// one is OK; a spent code presented again after its lifetime is still
// Reused; refresh rotation, and of two concurrent rotations exactly one is
// OK; and a spent refresh token revoking the grant;
// another client's refresh token is Invalid and spends nothing; a zero
// lifetime is Expired (a refresh token: Expired or Invalid); a user who lost
// access gets Gone; IssueCode refuses a user without access (not run with
// NoReach). When the Store is an authserver.Revoker, it also checks
// revocation: by access or refresh hash the grant stops working, another
// client's id changes nothing, an unknown hash is no error, and two
// concurrent revokes both succeed.
//
// With Fixture.SingleToken the subtests about refresh tokens are not run, and
// one more is: the token has no expiry, and neither it nor its client is
// pruned by a later registration; with Fixture.TokenExpires as well, it works
// until its lifetime ends and not after, and a longer one is kept. Whether
// that token outlives its approver's access is the product's choice, so it is
// not checked.
func Run[R any](t *testing.T, newFixture func(t *testing.T) Fixture[R]) {
	newFixture = required(newFixture)
	// Run calls newFixture once outside the subtests, to see which of them
	// apply; a subtest that does not apply is not run (CI refuses skipped
	// tests).
	probe := newFixture(t)
	_, isRevoker := probe.Store.(authserver.Revoker)
	if probe.TokenExpires && !probe.SingleToken {
		t.Fatal(needsSingleToken)
	}
	if probe.SingleToken && !isRevoker {
		t.Fatal(needsRevoker)
	}

	t.Run("client", func(t *testing.T) {
		f := newFixture(t)
		ctx := context.Background()
		c := register(t, f)
		got, err := f.Store.Client(ctx, c.ID)
		if err != nil || got == nil || got.ID != c.ID || got.Name != c.Name || !slices.Equal(got.RedirectURIs, c.RedirectURIs) {
			t.Fatalf("Client(%s) = %+v, %v; want %+v", c.ID, got, err, c)
		}
		if got, err := f.Store.Client(ctx, token.New(authserver.ClientPrefix)); err != nil || got != nil {
			t.Fatalf("unknown client = %+v, %v; want nil", got, err)
		}
	})

	t.Run("registration cap", func(t *testing.T) {
		f := newFixture(t)
		ctx := context.Background()
		for i := range 3 {
			c := newClient()
			stored, err := f.Store.RegisterClient(ctx, c, 2)
			if err != nil || stored != (i < 2) {
				t.Fatalf("registration %d: stored %v, %v", i+1, stored, err)
			}
			if got, _ := f.Store.Client(ctx, c.ID); (got != nil) != (i < 2) {
				t.Fatalf("registration %d: Client = %+v", i+1, got)
			}
		}
	})

	t.Run("code is read without being spent", func(t *testing.T) {
		f := newFixture(t)
		ctx := context.Background()
		c := register(t, f)
		nc := issue(t, f, c, authserver.CodeTTL)
		for range 2 {
			got, err := f.Store.Code(ctx, nc.Hash)
			if err != nil || got == nil || got.ClientID != c.ID || got.RedirectURI != nc.RedirectURI ||
				got.Challenge != nc.Challenge || !slices.Equal(got.Scopes, nc.Scopes) || got.Expired || got.Used {
				t.Fatalf("Code = %+v, %v; want %+v unspent", got, err, nc)
			}
		}
		if got, err := f.Store.Code(ctx, hash()); err != nil || got != nil {
			t.Fatalf("unknown code = %+v, %v; want nil", got, err)
		}
		if res, err := f.Store.RedeemCode(ctx, hash(), f.pair(time.Hour)); err != nil || res.Outcome != authserver.Invalid {
			t.Fatalf("redeem unknown code = %v, %v; want invalid", res.Outcome, err)
		}
	})

	t.Run("code is redeemed once", func(t *testing.T) {
		f := newFixture(t)
		ctx := context.Background()
		c := register(t, f)
		nc := issue(t, f, c, authserver.CodeTTL)
		p1 := f.pair(time.Hour)
		res := redeem(t, f, nc.Hash, p1, authserver.OK)
		if res.UserID != "" && res.UserID != f.UserID {
			t.Errorf("RedeemCode UserID = %q, want %q", res.UserID, f.UserID)
		}
		accessLive(t, f, p1.AccessHash, true)
		if got, err := f.Store.Code(ctx, nc.Hash); err != nil || got == nil || !got.Used {
			t.Fatalf("Code after redeem = %+v, %v; want used", got, err)
		}
		redeem(t, f, nc.Hash, f.pair(time.Hour), authserver.Reused)
		accessLive(t, f, p1.AccessHash, false)
		refreshDead(t, f, p1.RefreshHash, c.ID)
	})

	t.Run("concurrent redemptions", func(t *testing.T) {
		f := newFixture(t)
		c := register(t, f)
		nc := issue(t, f, c, authserver.CodeTTL)
		var wg sync.WaitGroup
		out := make([]authserver.Outcome, 2)
		errs := make([]error, 2)
		start := make(chan struct{})
		for i := range out {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				res, err := f.Store.RedeemCode(context.Background(), nc.Hash, f.pair(time.Hour))
				out[i], errs[i] = res.Outcome, err
			}()
		}
		close(start)
		wg.Wait()
		for _, err := range errs {
			if err != nil {
				t.Fatalf("RedeemCode: %v", err)
			}
		}
		slices.Sort(out)
		if !slices.Equal(out, []authserver.Outcome{authserver.OK, authserver.Reused}) {
			t.Fatalf("outcomes = %v, want one ok and one reused", out)
		}
	})

	t.Run("late replay of a spent code", func(t *testing.T) {
		f := newFixture(t)
		c := register(t, f)
		nc := issue(t, f, c, 50*time.Millisecond)
		p1 := f.pair(time.Hour)
		redeem(t, f, nc.Hash, p1, authserver.OK)
		time.Sleep(100 * time.Millisecond)
		// No RegisterClient in between: it may prune the expired code.
		redeem(t, f, nc.Hash, f.pair(time.Hour), authserver.Reused)
		accessLive(t, f, p1.AccessHash, false)
	})

	if probe.SingleToken {
		t.Log(`refresh token subtests not run: Fixture.SingleToken`)
		if probe.TokenExpires {
			runExpiry(t, newFixture)
		} else {
			runNoExpiry(t, newFixture)
		}
	} else {
		runRotation(t, newFixture)
	}

	t.Run("zero lifetime", func(t *testing.T) {
		f := newFixture(t)
		ctx := context.Background()
		c := register(t, f)
		nc := issue(t, f, c, 0)
		time.Sleep(2 * time.Millisecond)
		if got, err := f.Store.Code(ctx, nc.Hash); err != nil || got == nil || !got.Expired || got.Used {
			t.Fatalf("Code with zero TTL = %+v, %v; want expired", got, err)
		}
		redeem(t, f, nc.Hash, f.pair(time.Hour), authserver.Expired)
		if f.SingleToken {
			return // a single token with no lifetime has no expiry
		}

		nc = issue(t, f, c, authserver.CodeTTL)
		p := authserver.NewPair{AccessHash: hash(), RefreshHash: hash()} // both lifetimes zero
		redeem(t, f, nc.Hash, p, authserver.OK)
		time.Sleep(2 * time.Millisecond)
		accessLive(t, f, p.AccessHash, false)
		res, err := f.Store.Rotate(ctx, p.RefreshHash, c.ID, f.pair(time.Hour))
		if err != nil || (res.Outcome != authserver.Expired && res.Outcome != authserver.Invalid) {
			t.Fatalf("Rotate with zero TTL = %v, %v; want expired or invalid", res.Outcome, err)
		}
	})

	if probe.NoReach {
		t.Log(`"lost access" not run: Fixture.NoReach`)
	} else {
		t.Run("lost access", func(t *testing.T) {
			f := newFixture(t)
			c := register(t, f)
			pending := issue(t, f, c, authserver.CodeTTL)
			redeemed := issue(t, f, c, authserver.CodeTTL)
			p1 := f.pair(time.Hour)
			redeem(t, f, redeemed.Hash, p1, authserver.OK)
			f.RemoveAccess(t)
			redeem(t, f, pending.Hash, f.pair(time.Hour), authserver.Gone)
			if !f.SingleToken {
				rotate(t, f, p1.RefreshHash, c.ID, f.pair(time.Hour), authserver.Gone)
				accessLive(t, f, p1.AccessHash, false)
			}
			nc := newCode(c, f.UserID, f.Scopes, authserver.CodeTTL)
			if err := f.Store.IssueCode(context.Background(), nc, f.Reach); err == nil {
				t.Fatal("IssueCode for a user without access: no error")
			}
		})
	}

	if !isRevoker {
		t.Log(`"revoke" not run: the Store is not an authserver.Revoker`)
		return
	}
	t.Run("revoke", func(t *testing.T) {
		for _, byRefresh := range []bool{false, true} {
			if byRefresh && probe.SingleToken {
				continue
			}
			f := newFixture(t)
			rv := f.Store.(authserver.Revoker)
			ctx := context.Background()
			a, b := register(t, f), register(t, f)
			p1 := f.pair(time.Hour)
			redeem(t, f, issue(t, f, a, authserver.CodeTTL).Hash, p1, authserver.OK)
			h := p1.AccessHash
			if byRefresh {
				h = p1.RefreshHash
			}
			if res, err := rv.RevokeToken(ctx, hash(), ""); err != nil || res.Outcome == authserver.OK {
				t.Fatalf("revoke unknown = %v, %v; want invalid, no error", res.Outcome, err)
			}
			if res, err := rv.RevokeToken(ctx, h, b.ID); err != nil || res.Outcome == authserver.OK {
				t.Fatalf("revoke as another client = %v, %v; want invalid, no error", res.Outcome, err)
			}
			accessLive(t, f, p1.AccessHash, true)
			res, err := rv.RevokeToken(ctx, h, a.ID)
			if err != nil || res.Outcome != authserver.OK {
				t.Fatalf("revoke (refresh %v) = %v, %v; want ok", byRefresh, res.Outcome, err)
			}
			accessLive(t, f, p1.AccessHash, false)
			refreshDead(t, f, p1.RefreshHash, a.ID)
		}

		if !probe.SingleToken {
			// A spent refresh token still names its grant, and an empty client id
			// revokes for any client.
			f := newFixture(t)
			rv := f.Store.(authserver.Revoker)
			c := register(t, f)
			p1, p2 := f.pair(time.Hour), f.pair(time.Hour)
			redeem(t, f, issue(t, f, c, authserver.CodeTTL).Hash, p1, authserver.OK)
			rotate(t, f, p1.RefreshHash, c.ID, p2, authserver.OK)
			if res, err := rv.RevokeToken(context.Background(), p1.RefreshHash, ""); err != nil || res.Outcome != authserver.OK {
				t.Fatalf("revoke by a spent refresh token = %v, %v; want ok", res.Outcome, err)
			}
			accessLive(t, f, p2.AccessHash, false)
			rotate(t, f, p2.RefreshHash, c.ID, f.pair(time.Hour), authserver.Invalid)
		}

		// Two concurrent revokes of one grant both succeed.
		f := newFixture(t)
		rv := f.Store.(authserver.Revoker)
		c := register(t, f)
		p1 := f.pair(time.Hour)
		redeem(t, f, issue(t, f, c, authserver.CodeTTL).Hash, p1, authserver.OK)
		var wg sync.WaitGroup
		errs := make([]error, 2)
		start := make(chan struct{})
		hashes := [][]byte{p1.AccessHash, p1.RefreshHash}
		if f.SingleToken {
			hashes[1] = p1.AccessHash
		}
		for i, h := range hashes {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				_, errs[i] = rv.RevokeToken(context.Background(), h, c.ID)
			}()
		}
		close(start)
		wg.Wait()
		for _, err := range errs {
			if err != nil {
				t.Fatalf("concurrent RevokeToken: %v", err)
			}
		}
		accessLive(t, f, p1.AccessHash, false)
		refreshDead(t, f, p1.RefreshHash, c.ID)
	})
}

// runRotation is the part of the contract about refresh tokens.
func runRotation[R any](t *testing.T, newFixture func(t *testing.T) Fixture[R]) {
	t.Run("concurrent rotations", func(t *testing.T) {
		f := newFixture(t)
		c := register(t, f)
		nc := issue(t, f, c, authserver.CodeTTL)
		p1 := f.pair(time.Hour)
		redeem(t, f, nc.Hash, p1, authserver.OK)
		pairs := []authserver.NewPair{f.pair(time.Hour), f.pair(time.Hour)}
		out := make([]authserver.Outcome, 2)
		errs := make([]error, 2)
		var wg sync.WaitGroup
		start := make(chan struct{})
		for i := range out {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				res, err := f.Store.Rotate(context.Background(), p1.RefreshHash, c.ID, pairs[i])
				out[i], errs[i] = res.Outcome, err
			}()
		}
		close(start)
		wg.Wait()
		for _, err := range errs {
			if err != nil {
				t.Fatalf("Rotate: %v", err)
			}
		}
		win := slices.Index(out, authserver.OK)
		sorted := slices.Clone(out)
		slices.Sort(sorted)
		if win < 0 || !slices.Equal(sorted, []authserver.Outcome{authserver.OK, authserver.Reused}) {
			t.Fatalf("outcomes = %v, want one ok and one reused", out)
		}
		// The loser's reuse revoked the grant, the winner's new pair included.
		accessLive(t, f, pairs[win].AccessHash, false)
		rotate(t, f, pairs[win].RefreshHash, c.ID, f.pair(time.Hour), authserver.Invalid)
	})

	t.Run("refresh rotation", func(t *testing.T) {
		f := newFixture(t)
		c := register(t, f)
		nc := issue(t, f, c, authserver.CodeTTL)
		p1, p2, p3 := f.pair(time.Hour), f.pair(time.Hour), f.pair(time.Hour)
		redeem(t, f, nc.Hash, p1, authserver.OK)
		res := rotate(t, f, p1.RefreshHash, c.ID, p2, authserver.OK)
		if !slices.Equal(res.Scopes, nc.Scopes) {
			t.Errorf("Rotate scopes = %v, want %v", res.Scopes, nc.Scopes)
		}
		accessLive(t, f, p2.AccessHash, true)
		rotate(t, f, p2.RefreshHash, c.ID, p3, authserver.OK)
		rotate(t, f, p1.RefreshHash, c.ID, f.pair(time.Hour), authserver.Reused)
		accessLive(t, f, p3.AccessHash, false)
		rotate(t, f, p3.RefreshHash, c.ID, f.pair(time.Hour), authserver.Invalid)
		rotate(t, f, hash(), c.ID, f.pair(time.Hour), authserver.Invalid)
	})

	t.Run("another client's refresh token", func(t *testing.T) {
		f := newFixture(t)
		a, b := register(t, f), register(t, f)
		nc := issue(t, f, a, authserver.CodeTTL)
		p1 := f.pair(time.Hour)
		redeem(t, f, nc.Hash, p1, authserver.OK)
		rotate(t, f, p1.RefreshHash, b.ID, f.pair(time.Hour), authserver.Invalid)
		rotate(t, f, p1.RefreshHash, a.ID, f.pair(time.Hour), authserver.OK)
	})
}

// runNoExpiry is the part of the contract about a single token.
func runNoExpiry[R any](t *testing.T, newFixture func(t *testing.T) Fixture[R]) {
	t.Run("single token has no expiry", func(t *testing.T) {
		f := newFixture(t)
		c := register(t, f)
		p := f.pair(0)
		redeem(t, f, issue(t, f, c, authserver.CodeTTL).Hash, p, authserver.OK)
		time.Sleep(2 * time.Millisecond) // a zero lifetime would have passed
		accessLive(t, f, p.AccessHash, true)
		register(t, f) // prunes expired tokens and idle clients
		accessLive(t, f, p.AccessHash, true)
		if got, err := f.Store.Client(context.Background(), c.ID); err != nil || got == nil {
			t.Fatalf("client with a live token = %+v, %v; want kept", got, err)
		}
	})
}

// runExpiry is runNoExpiry's counterpart for Fixture.TokenExpires.
func runExpiry[R any](t *testing.T, newFixture func(t *testing.T) Fixture[R]) {
	t.Run("single token expires", func(t *testing.T) {
		f := newFixture(t)
		c := register(t, f)
		short, long := f.pair(50*time.Millisecond), f.pair(time.Hour)
		redeem(t, f, issue(t, f, c, authserver.CodeTTL).Hash, long, authserver.OK)
		redeem(t, f, issue(t, f, c, authserver.CodeTTL).Hash, short, authserver.OK)
		time.Sleep(100 * time.Millisecond)
		accessLive(t, f, short.AccessHash, false)
		accessLive(t, f, long.AccessHash, true)
		register(t, f) // prunes expired tokens and idle clients
		accessLive(t, f, short.AccessHash, false)
		accessLive(t, f, long.AccessHash, true)
		if got, err := f.Store.Client(context.Background(), c.ID); err != nil || got == nil {
			t.Fatalf("client with a live token = %+v, %v; want kept", got, err)
		}
	})
}

func newClient() authserver.Client {
	return authserver.Client{
		ID: token.New(authserver.ClientPrefix), Name: "Contract test",
		RedirectURIs: []string{"http://127.0.0.1:33418/callback"}, CreatedAt: time.Now(),
	}
}

func register[R any](t *testing.T, f Fixture[R]) authserver.Client {
	t.Helper()
	c := newClient()
	if stored, err := f.Store.RegisterClient(context.Background(), c, authserver.MaxRegistrationsPerHour); err != nil || !stored {
		t.Fatalf("RegisterClient: stored %v, %v", stored, err)
	}
	return c
}

func newCode(c authserver.Client, userID string, scopes []string, ttl time.Duration) authserver.NewCode {
	if scopes == nil {
		scopes = []string{"a:read", "b:write"}
	}
	return authserver.NewCode{
		Hash: hash(), ClientID: c.ID, UserID: userID, Scopes: slices.Clone(scopes),
		RedirectURI: c.RedirectURIs[0], Challenge: "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM", TTL: ttl,
	}
}

func issue[R any](t *testing.T, f Fixture[R], c authserver.Client, ttl time.Duration) authserver.NewCode {
	t.Helper()
	nc := newCode(c, f.UserID, f.Scopes, ttl)
	if err := f.Store.IssueCode(context.Background(), nc, f.Reach); err != nil {
		t.Fatalf("IssueCode: %v", err)
	}
	return nc
}

func redeem[R any](t *testing.T, f Fixture[R], codeHash []byte, p authserver.NewPair, want authserver.Outcome) authserver.Result {
	t.Helper()
	res, err := f.Store.RedeemCode(context.Background(), codeHash, p)
	if err != nil || res.Outcome != want {
		t.Fatalf("RedeemCode = %v, %v; want %v", res.Outcome, err, want)
	}
	return res
}

// refreshDead checks that a revoked grant's refresh token is Invalid; with
// SingleToken there is none.
func refreshDead[R any](t *testing.T, f Fixture[R], refreshHash []byte, clientID string) {
	t.Helper()
	if !f.SingleToken {
		rotate(t, f, refreshHash, clientID, f.pair(time.Hour), authserver.Invalid)
	}
}

func rotate[R any](t *testing.T, f Fixture[R], refreshHash []byte, clientID string, p authserver.NewPair, want authserver.Outcome) authserver.Result {
	t.Helper()
	res, err := f.Store.Rotate(context.Background(), refreshHash, clientID, p)
	if err != nil || res.Outcome != want {
		t.Fatalf("Rotate = %v, %v; want %v", res.Outcome, err, want)
	}
	return res
}

// required fails a subtest whose fixture leaves a field unset.
func required[R any](newFixture func(t *testing.T) Fixture[R]) func(t *testing.T) Fixture[R] {
	return func(t *testing.T) Fixture[R] {
		t.Helper()
		f := newFixture(t)
		if f.Store == nil || f.UserID == "" || (f.RemoveAccess == nil && !f.NoReach) || f.AccessLive == nil {
			t.Fatal("authservertest: Fixture needs Store, UserID, AccessLive and, without NoReach, RemoveAccess")
		}
		return f
	}
}

func accessLive[R any](t *testing.T, f Fixture[R], accessHash []byte, want bool) {
	t.Helper()
	if got := f.AccessLive(t, accessHash); got != want {
		t.Fatalf("access token live = %v, want %v", got, want)
	}
}

func hash() []byte { return token.Hash(token.New("contract_")) }

// pair is what the server gives the store: a token pair, or with SingleToken
// one token, whose lifetime is ttl with TokenExpires and none without.
func (f Fixture[R]) pair(ttl time.Duration) authserver.NewPair {
	if f.SingleToken {
		p := authserver.NewPair{AccessHash: hash()}
		if f.TokenExpires {
			p.AccessTTL = ttl
		}
		return p
	}
	return authserver.NewPair{AccessHash: hash(), RefreshHash: hash(), AccessTTL: ttl, RefreshTTL: ttl}
}
