package handletest

import (
	"context"
	"strconv"
	"sync"
	"time"

	"github.com/more-than-code/product-kit/server/handle"
)

// MemStore is an in-memory handle.Store with the organizations it needs, for tests. The zero value is
// ready.
type MemStore struct {
	mu     sync.Mutex
	lastID int
	owners map[string]string // organization to its owner
	names  map[string]*memName
}

type memName struct {
	org     string // "" when held, or its organization is deleted
	current bool
	taken   time.Time
}

// NewOrg makes an organization the person owns, with a name or, for "", without one.
func (m *MemStore) NewOrg(_ context.Context, personID, name string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.names[name] != nil {
		return "", handle.ErrUnavailable
	}
	if m.owners == nil {
		m.owners, m.names = map[string]string{}, map[string]*memName{}
	}
	m.lastID++
	id := "org-" + strconv.Itoa(m.lastID)
	m.owners[id] = personID
	if name != "" {
		m.names[name] = &memName{id, true, time.Now()}
	}
	return id, nil
}

// DeleteOrg deletes an organization; its names stay taken.
func (m *MemStore) DeleteOrg(_ context.Context, orgID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.owners, orgID)
	for _, n := range m.names {
		if n.org == orgID {
			n.org, n.current = "", false
		}
	}
	return nil
}

// Age makes the organization's names d older.
func (m *MemStore) Age(_ context.Context, orgID string, d time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, n := range m.names {
		if n.org == orgID {
			n.taken = n.taken.Add(-d)
		}
	}
	return nil
}

// Look implements handle.Store.
func (m *MemStore) Look(_ context.Context, personID, orgID, name string) (handle.State, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.look(personID, orgID, name)
}

func (m *MemStore) look(personID, orgID, name string) (handle.State, error) {
	n := m.names[name]
	if orgID != "" {
		if owner, ok := m.owners[orgID]; !ok || owner != personID {
			return handle.Held, handle.ErrNotOwner
		}
		own := n != nil && n.org == orgID
		if own && n.current {
			return handle.Own, nil
		}
		if after := m.renameAfter(orgID); time.Now().Before(after) {
			return handle.Held, &handle.TooSoon{After: after}
		}
		if own {
			return handle.Own, nil
		}
	}
	if n != nil {
		return handle.Held, nil
	}
	return handle.Free, nil
}

// renameAfter is zero for an organization never renamed: a rename shows as a second name.
func (m *MemStore) renameAfter(orgID string) time.Time {
	var count int
	var last time.Time
	for _, n := range m.names {
		if n.org == orgID {
			count++
			if n.taken.After(last) {
				last = n.taken
			}
		}
	}
	if count < 2 {
		return time.Time{}
	}
	return last.Add(handle.RenameInterval)
}

// Rename implements handle.Store.
func (m *MemStore) Rename(_ context.Context, personID, orgID, name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	state, err := m.look(personID, orgID, name)
	if err != nil {
		return err
	}
	if state == handle.Held {
		return handle.ErrUnavailable
	}
	if n := m.names[name]; n != nil && n.current {
		return nil
	}
	for _, n := range m.names {
		if n.org == orgID {
			n.current = false
		}
	}
	m.names[name] = &memName{orgID, true, time.Now()}
	return nil
}

// Hold implements handle.Store.
func (m *MemStore) Hold(_ context.Context, name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.names == nil {
		m.owners, m.names = map[string]string{}, map[string]*memName{}
	}
	if m.names[name] == nil {
		m.names[name] = &memName{}
	}
	return nil
}
