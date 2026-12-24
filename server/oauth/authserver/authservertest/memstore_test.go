package authservertest

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"

	"github.com/more-than-code/product-kit/server/oauth/authserver"
)

// storeOnly hides MemStore's RevokeToken: a Store that is not a Revoker, as
// a product's store is before it adds one.
type storeOnly struct{ authserver.Store[string] }

// noRotate fails if the suite rotates: a single-token store never has to.
type noRotate struct{ *MemStore[string] }

func (noRotate) Rotate(context.Context, []byte, string, authserver.NewPair) (authserver.Result, error) {
	return authserver.Result{}, errors.New("Rotate called with a single token")
}

func memFixture(t *testing.T, revoker bool) Fixture[string] {
	var mu sync.Mutex
	members := map[string]bool{"usr_1/org_1": true}
	m := NewMemStore[string]()
	m.Access = func(user, org string) bool { mu.Lock(); defer mu.Unlock(); return members[user+"/"+org] }
	var s authserver.Store[string] = storeOnly{m}
	if revoker {
		s = m
	}
	return Fixture[string]{
		Store: s, UserID: "usr_1", Reach: "org_1",
		RemoveAccess: func(*testing.T) { mu.Lock(); delete(members, "usr_1/org_1"); mu.Unlock() },
		AccessLive: func(_ *testing.T, h []byte) bool {
			_, ok := m.Lookup(h)
			return ok
		},
	}
}

// The in-memory store meets the contract it ships with: as a plain Store,
// with one fixed scope and no reach to lose, as a Revoker, and with a single token.
func TestMemStoreContract(t *testing.T) {
	t.Run("default", func(t *testing.T) {
		Run(t, func(t *testing.T) Fixture[string] { return memFixture(t, false) })
	})
	t.Run("one scope, no reach", func(t *testing.T) {
		Run(t, func(t *testing.T) Fixture[string] {
			f := memFixture(t, false)
			f.Scopes, f.NoReach, f.RemoveAccess = []string{"tutored"}, true, nil
			return f
		})
	})
	t.Run("revoker", func(t *testing.T) {
		Run(t, func(t *testing.T) Fixture[string] { return memFixture(t, true) })
	})
	t.Run("single token", func(t *testing.T) {
		Run(t, func(t *testing.T) Fixture[string] {
			f := memFixture(t, true)
			f.SingleToken, f.Store = true, noRotate{f.Store.(*MemStore[string])}
			return f
		})
	})
	t.Run("single token that expires", func(t *testing.T) {
		Run(t, func(t *testing.T) Fixture[string] {
			f := memFixture(t, true)
			f.SingleToken, f.TokenExpires, f.Store = true, true, noRotate{f.Store.(*MemStore[string])}
			return f
		})
	})
}

// ignoresTTL is a store written before Config.TokenTTL: it reads every single
// token as one with no expiry.
type ignoresTTL struct{ noRotate }

func (s ignoresTTL) RedeemCode(ctx context.Context, h []byte, p authserver.NewPair) (authserver.Result, error) {
	p.AccessTTL = 0
	return s.noRotate.RedeemCode(ctx, h, p)
}

// Run fails for a store that ignores a single token's lifetime, and for
// TokenExpires without SingleToken. Each runs in a child process.
func TestTokenExpiresFailures(t *testing.T) {
	const child = "AUTHSERVERTEST_TOKEN_EXPIRES"
	if kind := os.Getenv(child); kind != "" {
		Run(t, func(t *testing.T) Fixture[string] {
			f := memFixture(t, true)
			f.TokenExpires = true
			if kind == "ignored" {
				f.SingleToken, f.Store = true, ignoresTTL{noRotate{f.Store.(*MemStore[string])}}
			}
			return f
		})
		return
	}
	for kind, want := range map[string]string{"ignored": "--- FAIL: TestTokenExpiresFailures/single_token_expires", "pair": needsSingleToken} {
		cmd := exec.Command(os.Args[0], "-test.run=^TestTokenExpiresFailures$")
		cmd.Env = append(os.Environ(), child+"="+kind)
		if out, err := cmd.CombinedOutput(); err == nil || !strings.Contains(string(out), want) {
			t.Errorf("%s: Run = %v, want a failure with %q\n%s", kind, err, want, out)
		}
	}
}

// Run fails, and does not only leave "revoke" out, for a single-token store
// that cannot revoke. It runs in a child process, because Run ends its test.
func TestSingleTokenNeedsRevoker(t *testing.T) {
	const child = "AUTHSERVERTEST_NO_REVOKER"
	if os.Getenv(child) != "" {
		Run(t, func(t *testing.T) Fixture[string] {
			f := memFixture(t, false)
			f.SingleToken = true
			return f
		})
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestSingleTokenNeedsRevoker$")
	cmd.Env = append(os.Environ(), child+"=1")
	if out, err := cmd.CombinedOutput(); err == nil || !strings.Contains(string(out), needsRevoker) {
		t.Fatalf("Run with no Revoker: %v\n%s", err, out)
	}
}
