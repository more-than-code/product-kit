package versionstest

import (
	"context"
	"maps"
	"slices"
	"sync"

	"github.com/more-than-code/product-kit/server/versions"
)

// Mem is a database in memory for tests, safe for concurrent use: the zero value is ready, and is
// the DB of a versions.Service whose Store is MemStore{}. InTx is its transaction.
type Mem struct {
	mu   sync.Mutex
	inTx bool // a transaction's own copy, which only its function uses
	rows map[versions.Record][]versions.Version
}

// InTx runs fn in a transaction: what it saved through the *Mem it gets is kept when it returns nil
// and dropped otherwise. One runs at a time, and fn uses only the *Mem it gets.
func (m *Mem) InTx(_ context.Context, fn func(*Mem) error) error {
	defer m.lock()()
	tx := &Mem{inTx: true, rows: maps.Clone(m.rows)}
	if err := fn(tx); err != nil {
		return err
	}
	m.rows = tx.rows
	return nil
}

func (m *Mem) lock() (unlock func()) {
	if m.inTx {
		return func() {}
	}
	m.mu.Lock()
	return m.mu.Unlock
}

// MemStore is the versions.Store over a *Mem.
type MemStore struct{}

// Newest is the record's newest version, or nil.
func (MemStore) Newest(_ context.Context, m *Mem, r versions.Record) (*versions.Version, error) {
	defer m.lock()()
	rows := m.rows[r]
	if len(rows) == 0 {
		return nil, nil
	}
	return clone(rows[len(rows)-1]), nil
}

// Insert stores v, or returns ErrTaken.
func (MemStore) Insert(_ context.Context, m *Mem, v versions.Version) error {
	defer m.lock()()
	rows := m.rows[v.Record]
	at, taken := slices.BinarySearchFunc(rows, v.Number, func(old versions.Version, n int) int { return old.Number - n })
	if taken {
		return versions.ErrTaken
	}
	if m.rows == nil {
		m.rows = map[versions.Record][]versions.Version{}
	}
	m.rows[v.Record] = slices.Insert(slices.Clone(rows), at, *clone(v))
	return nil
}

// Get is one version, or nil.
func (MemStore) Get(_ context.Context, m *Mem, r versions.Record, number int) (*versions.Version, error) {
	defer m.lock()()
	for _, v := range m.rows[r] {
		if v.Number == number {
			return clone(v), nil
		}
	}
	return nil, nil
}

// List is the record's versions, the newest first, without documents.
func (MemStore) List(_ context.Context, m *Mem, r versions.Record, before, limit int) ([]versions.Version, error) {
	defer m.lock()()
	var out []versions.Version
	for _, v := range slices.Backward(m.rows[r]) {
		if v.Number < before && len(out) < limit {
			v.Document = nil
			out = append(out, v)
		}
	}
	return out, nil
}

func clone(v versions.Version) *versions.Version {
	v.Document = append([]byte{}, v.Document...)
	return &v
}
