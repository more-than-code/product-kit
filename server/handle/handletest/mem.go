package handletest

import (
	"context"
	"strconv"
	"sync"
	"time"

	"github.com/more-than-code/product-kit/server/handle"
)

// MemStore is an in-memory handle.VerifyStore with the organizations it needs, for tests. The zero value is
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
	forced  bool         // given by FinishTakeover, and not picked by its organization since
	proof   handle.Proof // zero for none
	next    *takeover
}

type takeover struct {
	org   string
	proof handle.Proof
	due   time.Time
}

func (n *memName) locked() bool { return n.org != "" && n.proof.Kind != "" }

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
		m.names[name] = &memName{org: id, current: true, taken: time.Now()}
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
		if n.next != nil && n.next.org == orgID {
			n.next = nil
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

// renameAfter is zero for an organization that may rename now: one never renamed, since a rename
// shows as a second name, and one whose current name is being taken over or was forced on it.
func (m *MemStore) renameAfter(orgID string) time.Time {
	var count int
	var last time.Time
	for _, n := range m.names {
		if n.org == orgID {
			if n.current && (n.forced || n.next != nil) {
				return time.Time{}
			}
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
	m.setCurrent(orgID, name)
	return nil
}

// setCurrent makes name, new or the organization's own, its current one.
func (m *MemStore) setCurrent(orgID, name string) {
	for _, n := range m.names {
		if n.org == orgID {
			n.current = false
		}
	}
	n := m.names[name]
	if n == nil {
		n = &memName{org: orgID}
		m.names[name] = n
	}
	n.current, n.forced, n.taken = true, false, time.Now()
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

// Current is the organization's current name and its proof, zero for none.
func (m *MemStore) Current(_ context.Context, orgID string) (string, handle.Proof, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for name, n := range m.names {
		if n.org == orgID && n.current {
			return name, n.proof, nil
		}
	}
	return "", handle.Proof{}, nil
}

// AgeNotice makes the notice of the name's takeover d older.
func (m *MemStore) AgeNotice(_ context.Context, name string, d time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if n := m.names[name]; n != nil && n.next != nil {
		n.next.due = n.next.due.Add(-d)
	}
	return nil
}

// SetProof implements handle.VerifyStore.
func (m *MemStore) SetProof(_ context.Context, orgID, name string, p handle.Proof) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := m.names[name]
	if n == nil || orgID == "" || n.org != orgID {
		return handle.ErrNotOwn
	}
	n.proof, n.next = p, nil
	return nil
}

// RemoveProof implements handle.VerifyStore.
func (m *MemStore) RemoveProof(_ context.Context, name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if n := m.names[name]; n != nil {
		n.proof = handle.Proof{}
	}
	return nil
}

// StartTakeover implements handle.VerifyStore.
func (m *MemStore) StartTakeover(_ context.Context, orgID, name string, p handle.Proof) (handle.Notice, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.owners[orgID]; !ok {
		return handle.Notice{}, handle.ErrNoOrg
	}
	n := m.names[name]
	switch {
	case n == nil || n.org == orgID:
		return handle.Notice{}, handle.ErrNotTaken
	case n.locked():
		return handle.Notice{}, handle.ErrVerified
	case n.next != nil:
		return handle.Notice{}, handle.ErrTakeoverPending
	}
	n.next = &takeover{orgID, p, time.Now()}
	if n.org != "" {
		n.next.due = n.next.due.Add(handle.NoticePeriod)
	}
	return handle.Notice{HolderOrgID: n.org, Due: n.next.due}, nil
}

// CancelTakeover implements handle.VerifyStore.
func (m *MemStore) CancelTakeover(_ context.Context, name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := m.names[name]
	if n == nil || n.next == nil {
		return handle.ErrNoTakeover
	}
	n.next = nil
	return nil
}

// FinishTakeover implements handle.VerifyStore.
func (m *MemStore) FinishTakeover(_ context.Context, name, newName string) (handle.Taken, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := m.names[name]
	if n == nil || n.next == nil {
		return handle.Taken{}, handle.ErrNoTakeover
	}
	if time.Now().Before(n.next.due) {
		return handle.Taken{}, &handle.NotDue{Due: n.next.due}
	}
	done := handle.Taken{OrgID: n.next.org, HolderOrgID: n.org}
	if n.current {
		if m.names[newName] != nil {
			return handle.Taken{}, handle.ErrUnavailable
		}
		m.setCurrent(n.org, newName)
		m.names[newName].forced = true
		done.NewName = newName
	}
	n.org, n.proof, n.next = done.OrgID, n.next.proof, nil
	m.setCurrent(done.OrgID, name)
	return done, nil
}
