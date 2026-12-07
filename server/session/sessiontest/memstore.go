// Package sessiontest has an in-memory session.Store for tests and Run, the
// contract every product's Store must pass.
package sessiontest

import (
	"context"
	"encoding/hex"
	"errors"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/more-than-code/product-kit/server/session"
)

type row struct {
	s    session.Session
	hash string
	seq  int
}

// MemStore is a session.Store in memory, safe for concurrent use.
type MemStore struct {
	mu   sync.Mutex
	seq  int
	rows map[string]*row // by id
}

// NewMemStore returns an empty store.
func NewMemStore() *MemStore { return &MemStore{rows: map[string]*row{}} }

func (m *MemStore) Create(_ context.Context, c session.Create) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	hash := hex.EncodeToString(c.TokenHash)
	for id, r := range m.rows {
		if r.hash == hash {
			return "", errors.New("sessiontest: token hash already stored")
		}
		if !r.s.ExpiresAt.IsZero() && r.s.ExpiresAt.Before(c.CreatedAt) {
			delete(m.rows, id)
		}
	}
	m.seq++
	id := strconv.Itoa(m.seq)
	m.rows[id] = &row{hash: hash, seq: m.seq, s: session.Session{
		ID: id, UserID: c.UserID, Label: c.Label, UserAgent: c.UserAgent,
		CreatedAt: c.CreatedAt, ExpiresAt: c.ExpiresAt,
	}}
	return id, nil
}

func (m *MemStore) ByTokenHash(_ context.Context, tokenHash []byte) (*session.Session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	hash := hex.EncodeToString(tokenHash)
	for _, r := range m.rows {
		if r.hash == hash {
			s := r.s
			return &s, nil
		}
	}
	return nil, nil
}

func (m *MemStore) Touch(_ context.Context, id string, at time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if r := m.rows[id]; r != nil {
		r.s.LastUsedAt = at
	}
	return nil
}

func (m *MemStore) Delete(_ context.Context, userID, id string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r := m.rows[id]
	if r == nil || r.s.UserID != userID {
		return false, nil
	}
	delete(m.rows, id)
	return true, nil
}

func (m *MemStore) DeleteOthers(_ context.Context, userID, keepID string) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for id, r := range m.rows {
		if r.s.UserID == userID && id != keepID {
			delete(m.rows, id)
			n++
		}
	}
	return n, nil
}

func (m *MemStore) List(_ context.Context, userID string) ([]session.Session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var rows []*row
	for _, r := range m.rows {
		if r.s.UserID == userID {
			rows = append(rows, r)
		}
	}
	slices.SortFunc(rows, func(a, b *row) int { return b.seq - a.seq })
	out := make([]session.Session, len(rows))
	for i, r := range rows {
		out[i] = r.s
	}
	return out, nil
}
