// Package authservertest has an in-memory authserver.Store for tests, and
// Run, the Store contract as a reusable test suite: a product runs it against
// its real store (each database driver it supports) to show that every
// method is the atomic step the kit relies on.
package authservertest

import (
	"context"
	"encoding/hex"
	"errors"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/more-than-code/product-kit/server/oauth/authserver"
)

// ErrNoAccess is MemStore.IssueCode's refusal of a user without access.
var ErrNoAccess = errors.New("authservertest: the user may not have that reach")

// MemStore is an in-memory authserver.Store. It is for tests only.
type MemStore[R any] struct {
	// Access reports whether userID may still have reach. nil allows every
	// user everything. Set it before first use.
	Access func(userID string, reach R) bool
	// Extra, when set, is Result.Extra for a grant's reach. Set it before
	// first use.
	Extra func(reach R) map[string]string

	mu      sync.Mutex
	now     func() time.Time
	seq     int
	clients map[string]memClient
	codes   map[string]*memCode[R]
	tokens  map[string]*memToken
	grants  map[string]*memGrant[R]
}

type memClient struct {
	c       authserver.Client
	created time.Time
}

type memCode[R any] struct {
	authserver.NewCode
	reach   R
	expires time.Time
	used    bool
	grant   string
}

type memGrant[R any] struct {
	id       string
	clientID string
	userID   string
	scopes   []string
	reach    R
}

type memToken struct {
	refresh bool
	grant   string
	expires time.Time // zero: no expiry (a single token with no lifetime)
	used    bool
	revoked bool
}

func (t *memToken) expired(now time.Time) bool { return !t.expires.IsZero() && !t.expires.After(now) }

// NewMemStore returns an empty store on the real clock.
func NewMemStore[R any]() *MemStore[R] {
	return &MemStore[R]{
		now:     time.Now,
		clients: map[string]memClient{},
		codes:   map[string]*memCode[R]{},
		tokens:  map[string]*memToken{},
		grants:  map[string]*memGrant[R]{},
	}
}

// SetClock replaces time.Now.
func (m *MemStore[R]) SetClock(now func() time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.now = now
}

func key(h []byte) string { return hex.EncodeToString(h) }

func (m *MemStore[R]) allowed(userID string, reach R) bool {
	return m.Access == nil || m.Access(userID, reach)
}

// RegisterClient implements authserver.Store.
func (m *MemStore[R]) RegisterClient(_ context.Context, c authserver.Client, maxPerHour int) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.now()
	for k, cd := range m.codes {
		if !cd.expires.After(now) {
			delete(m.codes, k)
		}
	}
	for k, t := range m.tokens {
		if t.expired(now) {
			delete(m.tokens, k)
		}
	}
	n := 0
	for _, x := range m.clients {
		if !x.created.Before(now.Add(-time.Hour)) {
			n++
		}
	}
	if n >= maxPerHour {
		return false, nil
	}
	c.RedirectURIs = slices.Clone(c.RedirectURIs)
	m.clients[c.ID] = memClient{c: c, created: now}
	return true, nil
}

// Client implements authserver.Store.
func (m *MemStore[R]) Client(_ context.Context, id string) (*authserver.Client, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	x, ok := m.clients[id]
	if !ok {
		return nil, nil
	}
	c := x.c
	c.RedirectURIs = slices.Clone(c.RedirectURIs)
	return &c, nil
}

// IssueCode implements authserver.Store.
func (m *MemStore[R]) IssueCode(_ context.Context, c authserver.NewCode, reach R) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.allowed(c.UserID, reach) {
		return ErrNoAccess
	}
	m.seq++
	g := &memGrant[R]{id: "grant_" + strconv.Itoa(m.seq), clientID: c.ClientID, userID: c.UserID, scopes: slices.Clone(c.Scopes), reach: reach}
	m.grants[g.id] = g
	c.Scopes = slices.Clone(c.Scopes)
	m.codes[key(c.Hash)] = &memCode[R]{NewCode: c, reach: reach, expires: m.now().Add(c.TTL), grant: g.id}
	return nil
}

// Code implements authserver.Store.
func (m *MemStore[R]) Code(_ context.Context, codeHash []byte) (*authserver.Code, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.codes[key(codeHash)]
	if !ok {
		return nil, nil
	}
	return &authserver.Code{
		ClientID: c.ClientID, RedirectURI: c.RedirectURI, Challenge: c.Challenge, Scopes: slices.Clone(c.Scopes),
		Expired: !c.expires.After(m.now()), Used: c.used,
	}, nil
}

// RedeemCode implements authserver.Store.
func (m *MemStore[R]) RedeemCode(_ context.Context, codeHash []byte, p authserver.NewPair) (authserver.Result, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.codes[key(codeHash)]
	if !ok {
		return authserver.Result{}, nil
	}
	res := authserver.Result{UserID: c.UserID, GrantID: c.grant}
	switch {
	case c.used:
		m.revoke(c.grant)
		res.Outcome = authserver.Reused
	case !c.expires.After(m.now()):
		res.Outcome = authserver.Expired
	case !m.allowed(c.UserID, c.reach):
		m.revoke(c.grant)
		res.Outcome = authserver.Gone
	default:
		c.used = true
		m.issue(c.grant, p)
		res.Outcome = authserver.OK
		res.Scopes = slices.Clone(c.Scopes)
		res.Extra = m.extra(c.reach)
	}
	return res, nil
}

// Rotate implements authserver.Store.
func (m *MemStore[R]) Rotate(_ context.Context, refreshHash []byte, clientID string, p authserver.NewPair) (authserver.Result, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.tokens[key(refreshHash)]
	if !ok || !t.refresh {
		return authserver.Result{}, nil
	}
	g := m.grants[t.grant]
	if g.clientID != clientID {
		return authserver.Result{}, nil
	}
	res := authserver.Result{UserID: g.userID, GrantID: g.id}
	switch {
	case t.used:
		m.revoke(g.id)
		res.Outcome = authserver.Reused
	case t.revoked || t.expired(m.now()):
		res.Outcome = authserver.Invalid
	case !m.allowed(g.userID, g.reach):
		m.revoke(g.id)
		res.Outcome = authserver.Gone
	default:
		t.used = true
		m.issue(g.id, p)
		res.Outcome = authserver.OK
		res.Scopes = slices.Clone(g.scopes)
		res.Extra = m.extra(g.reach)
	}
	return res, nil
}

// RevokeToken implements authserver.Revoker.
func (m *MemStore[R]) RevokeToken(_ context.Context, tokenHash []byte, clientID string) (authserver.Result, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.tokens[key(tokenHash)]
	if !ok {
		return authserver.Result{}, nil
	}
	g := m.grants[t.grant]
	if clientID != "" && g.clientID != clientID {
		return authserver.Result{}, nil
	}
	m.revoke(g.id)
	return authserver.Result{Outcome: authserver.OK, UserID: g.userID, GrantID: g.id}, nil
}

func (m *MemStore[R]) extra(reach R) map[string]string {
	if m.Extra == nil {
		return nil
	}
	return m.Extra(reach)
}

func (m *MemStore[R]) issue(grant string, p authserver.NewPair) {
	now := m.now()
	if p.RefreshHash == nil {
		t := &memToken{grant: grant}
		if p.AccessTTL > 0 {
			t.expires = now.Add(p.AccessTTL)
		}
		m.tokens[key(p.AccessHash)] = t
		return
	}
	m.tokens[key(p.AccessHash)] = &memToken{grant: grant, expires: now.Add(p.AccessTTL)}
	m.tokens[key(p.RefreshHash)] = &memToken{refresh: true, grant: grant, expires: now.Add(p.RefreshTTL)}
}

func (m *MemStore[R]) revoke(grant string) {
	for _, t := range m.tokens {
		if t.grant == grant {
			t.revoked = true
		}
	}
}

// Grant is what a live access token carries, as Lookup returns it.
type Grant[R any] struct {
	ClientID, UserID, GrantID string
	Scopes                    []string
	Reach                     R
}

// Lookup is a minimal Verify for tests: the grant of a live, unrevoked,
// unexpired access token whose user still has access, or false.
func (m *MemStore[R]) Lookup(accessHash []byte) (Grant[R], bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.tokens[key(accessHash)]
	if !ok || t.refresh || t.revoked || t.expired(m.now()) {
		return Grant[R]{}, false
	}
	g := m.grants[t.grant]
	reach := g.reach
	if !m.allowed(g.userID, reach) {
		return Grant[R]{}, false
	}
	return Grant[R]{ClientID: g.clientID, UserID: g.userID, GrantID: g.id, Scopes: slices.Clone(g.scopes), Reach: reach}, true
}

var (
	_ authserver.Store[string] = (*MemStore[string])(nil)
	_ authserver.Revoker       = (*MemStore[string])(nil)
)
