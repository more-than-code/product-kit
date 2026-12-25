// Package accounttest has an in-memory account.Store and account.LimitStore
// for tests, and Run, the contract every product's Store must pass.
package accounttest

import (
	"context"
	"encoding/hex"
	"errors"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/more-than-code/product-kit/server/account"
	"github.com/more-than-code/product-kit/server/session"
)

type user struct {
	account.User
	name, picture string
	identities    []account.Join // Provider, Subject and Label
}

func (u *user) identity(provider, subject string) *account.Join {
	for i, id := range u.identities {
		if id.Provider == provider && id.Subject == subject {
			return &u.identities[i]
		}
	}
	return nil
}

type link struct {
	account.NewLink
	used bool
}

// MemStore is an account.Store and an account.LimitStore in memory, safe for
// concurrent use. It deletes sessions from the session.Store it was given,
// as a product's store deletes from its session table.
type MemStore struct {
	sessions session.Store

	mu     sync.Mutex
	seq    int
	users  map[string]*user // by id
	links  map[string]*link // by token hash, hex
	counts map[string]int   // bucket and window start
}

// NewMemStore returns an empty store over sessions (sessiontest.NewMemStore).
func NewMemStore(sessions session.Store) *MemStore {
	return &MemStore{sessions: sessions, users: map[string]*user{}, links: map[string]*link{}, counts: map[string]int{}}
}

// Name and Picture return what the store keeps beside account.User, for
// tests; "" for an unknown user.
func (m *MemStore) Name(userID string) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if u := m.users[userID]; u != nil {
		return u.name
	}
	return ""
}

func (m *MemStore) Picture(userID string) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if u := m.users[userID]; u != nil {
		return u.picture
	}
	return ""
}

func (m *MemStore) byEmail(email string) *user {
	for _, u := range m.users {
		if u.Email == email {
			return u
		}
	}
	return nil
}

func (m *MemStore) byIdentity(provider, subject string) *user {
	for _, u := range m.users {
		if u.identity(provider, subject) != nil {
			return u
		}
	}
	return nil
}

func copyUser(u *user) *account.User {
	if u == nil {
		return nil
	}
	c := u.User
	return &c
}

func (m *MemStore) UserByEmail(_ context.Context, email string) (*account.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return copyUser(m.byEmail(email)), nil
}

func (m *MemStore) UserByID(_ context.Context, id string) (*account.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return copyUser(m.users[id]), nil
}

func (m *MemStore) UserByIdentity(_ context.Context, provider, subject string) (*account.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return copyUser(m.byIdentity(provider, subject)), nil
}

func (m *MemStore) CreateUser(_ context.Context, n account.NewUser) (string, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.byEmail(n.Email) != nil {
		return "", false, nil
	}
	u := &user{name: n.Name, picture: n.Picture}
	if n.Identity != nil {
		if m.byIdentity(n.Identity.Provider, n.Identity.Subject) != nil {
			return "", false, nil
		}
		u.identities = []account.Join{{Provider: n.Identity.Provider, Subject: n.Identity.Subject, Label: n.Identity.Label}}
	}
	m.seq++
	u.User = account.User{ID: strconv.Itoa(m.seq), Email: n.Email, PasswordHash: n.PasswordHash, Verified: n.Verified}
	m.users[u.ID] = u
	return u.ID, true, nil
}

func (m *MemStore) IssueLink(_ context.Context, l account.NewLink) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := hex.EncodeToString(l.TokenHash)
	if _, dup := m.links[key]; dup {
		return errors.New("accounttest: link token hash already stored")
	}
	if l.Purpose != account.PurposeVerify {
		m.void(l.UserID, []account.Purpose{l.Purpose})
	}
	m.links[key] = &link{NewLink: l}
	return nil
}

func live(l *link, purposes []account.Purpose, now time.Time) bool {
	return l != nil && !l.used && l.ExpiresAt.After(now) && slices.Contains(purposes, l.Purpose)
}

func out(l *link) *account.Link {
	return &account.Link{UserID: l.UserID, Purpose: l.Purpose, Email: l.Email, Pending: l.Pending}
}

func (m *MemStore) ConsumeLink(_ context.Context, tokenHash []byte, purposes []account.Purpose, now time.Time) (*account.Link, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	l := m.links[hex.EncodeToString(tokenHash)]
	if !live(l, purposes, now) {
		return nil, nil
	}
	l.used = true
	return out(l), nil
}

func (m *MemStore) PeekLink(_ context.Context, tokenHash []byte, purpose account.Purpose, now time.Time) (*account.Link, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	l := m.links[hex.EncodeToString(tokenHash)]
	if !live(l, []account.Purpose{purpose}, now) {
		return nil, nil
	}
	return out(l), nil
}

// void deletes the user's unused links; nil purposes means all. Callers
// hold the lock.
func (m *MemStore) void(userID string, purposes []account.Purpose) {
	for key, l := range m.links {
		if l.UserID == userID && !l.used && (purposes == nil || slices.Contains(purposes, l.Purpose)) {
			delete(m.links, key)
		}
	}
}

func (m *MemStore) VoidLinks(_ context.Context, userID string, purposes ...account.Purpose) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(purposes) == 0 {
		purposes = nil
	}
	m.void(userID, purposes)
	return nil
}

func (m *MemStore) ConfirmRegistration(ctx context.Context, userID, email string, pending *account.Pending) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u := m.users[userID]
	if u == nil || u.Email != email || u.Verified {
		return false, nil
	}
	if _, err := m.sessions.DeleteOthers(ctx, userID, ""); err != nil {
		return false, err
	}
	if pending != nil {
		u.PasswordHash, u.name = pending.PasswordHash, pending.Name
	} else {
		u.PasswordHash = ""
	}
	u.Verified = true
	m.void(userID, []account.Purpose{account.PurposeVerify})
	return true, nil
}

func (m *MemStore) ConfirmEmailChange(ctx context.Context, userID, newEmail, keepSessionID string) (account.EmailChange, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u := m.users[userID]
	if u == nil {
		return 0, errors.New("accounttest: no such user")
	}
	holder := m.byEmail(newEmail)
	if holder != nil && holder.ID != userID && holder.Verified {
		return account.EmailTaken, nil
	}
	if _, err := m.sessions.DeleteOthers(ctx, userID, keepSessionID); err != nil {
		return 0, err
	}
	if holder != nil && holder.ID != userID {
		delete(m.users, holder.ID)
		m.void(holder.ID, nil)
	}
	u.Email, u.Verified = newEmail, true
	m.void(userID, []account.Purpose{account.PurposeChangeEmail, account.PurposeVerify})
	return account.EmailChanged, nil
}

func (m *MemStore) ResetPassword(ctx context.Context, userID, email, passwordHash string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u := m.users[userID]
	if u == nil || u.Email != email {
		return false, nil
	}
	if _, err := m.sessions.DeleteOthers(ctx, userID, ""); err != nil {
		return false, err
	}
	u.PasswordHash, u.Verified = passwordHash, true
	m.void(userID, nil)
	return true, nil
}

func (m *MemStore) ChangePassword(ctx context.Context, userID, passwordHash, keepSessionID string, signOutOthers bool) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u := m.users[userID]
	if u == nil {
		return 0, errors.New("accounttest: no such user")
	}
	n := 0
	if signOutOthers {
		var err error
		if n, err = m.sessions.DeleteOthers(ctx, userID, keepSessionID); err != nil {
			return 0, err
		}
	}
	u.PasswordHash = passwordHash
	m.void(userID, []account.Purpose{account.PurposeReset})
	return n, nil
}

func (m *MemStore) LinkIdentity(ctx context.Context, j account.Join) (account.IdentityLink, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u := m.users[j.UserID]
	if u == nil || (j.Email != "" && u.Email != j.Email) {
		return account.IdentityMoved, nil
	}
	if other := m.byIdentity(j.Provider, j.Subject); other != nil && other.ID != j.UserID {
		return account.IdentityTaken, nil
	}
	if own := u.identity(j.Provider, j.Subject); own != nil {
		own.Label = j.Label
		return account.IdentityLinked, nil
	}
	if slices.ContainsFunc(u.identities, func(id account.Join) bool { return id.Provider == j.Provider }) {
		return account.IdentityConflict, nil
	}
	if u.Verified && !j.AllowProven {
		return account.IdentityProven, nil
	}
	if !u.Verified && j.Email != "" {
		if _, err := m.sessions.DeleteOthers(ctx, j.UserID, ""); err != nil {
			return 0, err
		}
		u.PasswordHash, u.Verified = "", true
		m.void(j.UserID, nil)
	}
	u.identities = append(u.identities, j)
	return account.IdentityLinked, nil
}

func (m *MemStore) Identities(_ context.Context, userID string) ([]account.LinkedIdentity, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u := m.users[userID]
	if u == nil {
		return nil, nil
	}
	var ids []account.LinkedIdentity
	for _, id := range u.identities {
		ids = append(ids, account.LinkedIdentity{Provider: id.Provider, Label: id.Label})
	}
	return ids, nil
}

func (m *MemStore) UnlinkIdentity(ctx context.Context, userID, provider, keepSessionID string) (account.IdentityUnlink, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u := m.users[userID]
	if u == nil {
		return account.IdentityMissing, nil
	}
	left := slices.DeleteFunc(slices.Clone(u.identities), func(id account.Join) bool { return id.Provider == provider })
	if len(left) == len(u.identities) {
		return account.IdentityMissing, nil
	}
	if len(left) == 0 && u.PasswordHash == "" {
		return account.IdentityLast, nil
	}
	if _, err := m.sessions.DeleteOthers(ctx, userID, keepSessionID); err != nil {
		return 0, err
	}
	u.identities = left
	return account.IdentityUnlinked, nil
}

func (m *MemStore) LabelIdentity(_ context.Context, provider, subject, label string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if u := m.byIdentity(provider, subject); u != nil {
		u.identity(provider, subject).Label = label
	}
	return nil
}

// Take and Prune are the account.LimitStore.

func (m *MemStore) Take(_ context.Context, bucket string, windowStart time.Time, limit int) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := bucket + "@" + strconv.FormatInt(windowStart.Unix(), 10)
	if m.counts[key] >= limit {
		return false, nil
	}
	m.counts[key]++
	return true, nil
}

func (m *MemStore) Prune(_ context.Context, before time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for key := range m.counts {
		i := len(key) - 1
		for key[i] != '@' {
			i--
		}
		if start, _ := strconv.ParseInt(key[i+1:], 10, 64); start < before.Unix() {
			delete(m.counts, key)
		}
	}
	return nil
}

// Buckets returns the rate-limit buckets the store holds, with their window
// starts, for tests that check what reaches the table.
func (m *MemStore) Buckets() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	keys := make([]string, 0, len(m.counts))
	for key := range m.counts {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}
