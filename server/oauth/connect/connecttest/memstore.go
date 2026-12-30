// Package connecttest has what a product needs to test its connection: Run,
// the Store contract as a reusable suite (run it against the real store, on
// each database driver), RunLock, the same for a product's own Lock, an
// in-memory Store, and Service, a stand-in for the
// other service that runs the kit's own OAuth server in single-token mode.
package connecttest

import (
	"bytes"
	"context"
	"maps"
	"slices"
	"sync"

	"github.com/more-than-code/product-kit/server/oauth/connect"
)

// MemStore is an in-memory connect.Store, safe for concurrent use. The zero
// value is empty and ready. It is for tests only.
type MemStore struct {
	// Err, when set, is returned by every method. Set it before the call.
	Err error

	mu      sync.Mutex
	pending *connect.Pending
	conn    *connect.Connection
}

func copyConn(c *connect.Connection) *connect.Connection {
	if c == nil {
		return nil
	}
	out := *c
	out.Fields = maps.Clone(c.Fields)
	return &out
}

// SavePending implements connect.Store.
func (m *MemStore) SavePending(_ context.Context, p connect.Pending) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Err != nil {
		return m.Err
	}
	p.StateHash = slices.Clone(p.StateHash)
	m.pending = &p
	return nil
}

// TakePending implements connect.Store.
func (m *MemStore) TakePending(_ context.Context, stateHash []byte) (*connect.Pending, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Err != nil {
		return nil, m.Err
	}
	if m.pending == nil || !bytes.Equal(m.pending.StateHash, stateHash) {
		return nil, nil
	}
	p := m.pending
	m.pending = nil
	return p, nil
}

// Connection implements connect.Store.
func (m *MemStore) Connection(context.Context) (*connect.Connection, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return copyConn(m.conn), m.Err
}

// Connect implements connect.Store.
func (m *MemStore) Connect(_ context.Context, c connect.Connection) (*connect.Connection, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Err != nil {
		return nil, m.Err
	}
	previous := m.conn
	m.conn = copyConn(&c)
	return previous, nil
}

// End implements connect.Store.
func (m *MemStore) End(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Err == nil && m.conn != nil && m.conn.ID == id {
		m.conn.Ended = true
	}
	return m.Err
}

// Delete implements connect.Store.
func (m *MemStore) Delete(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Err == nil && m.conn != nil && m.conn.ID == id {
		m.conn = nil
	}
	return m.Err
}
