package orgtest

import (
	"context"
	"sync"

	"github.com/more-than-code/product-kit/server/handle/handletest"
	"github.com/more-than-code/product-kit/server/org"
	"github.com/more-than-code/product-kit/server/role"
)

// MemStore is an in-memory org.Store, org.MoveStore and org.ConvertStore, for tests. The zero value is ready. Names is its handle.Store.
type MemStore struct {
	Names handletest.MemStore

	mu       sync.Mutex
	orgs     map[string]*memOrg
	accounts map[string]string // person to their account
	projects map[string]*memProject
}

type memOrg struct {
	accountOf string
	roles     map[string]string
}

func (o *memOrg) owners() (n int) {
	for _, r := range o.roles {
		if r == role.Owner {
			n++
		}
	}
	return n
}

func (m *MemStore) make(ctx context.Context, personID, name, accountOf string) (string, error) {
	id, err := m.Names.NewOrg(ctx, personID, name)
	if err != nil {
		return "", err
	}
	if m.orgs == nil {
		m.orgs, m.accounts = map[string]*memOrg{}, map[string]string{}
	}
	m.orgs[id] = &memOrg{accountOf, map[string]string{personID: role.Owner}}
	return id, nil
}

// Account implements org.Store.
func (m *MemStore) Account(ctx context.Context, personID, name string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if id := m.accounts[personID]; id != "" {
		return id, nil
	}
	id, err := m.make(ctx, personID, name, personID)
	if err == nil {
		m.accounts[personID] = id
	}
	return id, err
}

// Create implements org.Store.
func (m *MemStore) Create(ctx context.Context, personID, name string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.owned(personID) >= org.MaxOwned {
		return "", org.ErrLimit
	}
	return m.make(ctx, personID, name, "")
}

func (m *MemStore) owned(personID string) (n int) {
	for _, o := range m.orgs {
		if o.roles[personID] == role.Owner {
			n++
		}
	}
	return n
}

// Convert implements org.ConvertStore.
func (m *MemStore) Convert(ctx context.Context, personID, orgID, name string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	o := m.orgs[orgID]
	if o == nil {
		return "", org.ErrForbidden
	}
	f := org.ConvertFacts{PersonID: personID, Role: o.roles[personID], AccountOf: o.accountOf, Owned: m.owned(personID)}
	if err := f.Convert(); err != nil {
		return "", err
	}
	if err := m.Names.Rename(ctx, personID, orgID, name); err != nil {
		return "", err
	}
	o.accountOf = ""
	id, err := m.make(ctx, personID, "", personID)
	m.accounts[personID] = id
	return id, err
}

// change runs f on the organization and the Facts about the two people.
func (m *MemStore) change(actorID, orgID, personID string, f func(*memOrg, org.Facts) error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	o := m.orgs[orgID]
	if o == nil {
		return org.ErrForbidden
	}
	return f(o, org.Facts{ActorID: actorID, TargetID: personID, ActorRole: o.roles[actorID], TargetRole: o.roles[personID],
		AccountOf: o.accountOf, Owners: o.owners()})
}

// SetRole implements org.Store.
func (m *MemStore) SetRole(_ context.Context, actorID, orgID, personID, newRole string) error {
	return m.change(actorID, orgID, personID, func(o *memOrg, f org.Facts) error {
		err := f.SetRole(newRole)
		if err == nil {
			o.roles[personID] = newRole
		}
		return err
	})
}

// Remove implements org.Store.
func (m *MemStore) Remove(_ context.Context, actorID, orgID, personID string) error {
	return m.change(actorID, orgID, personID, func(o *memOrg, f org.Facts) error {
		err := f.Remove()
		if err == nil {
			delete(o.roles, personID)
		}
		return err
	})
}

// Join makes the person a member, as an accepted invitation does. An account refuses.
func (m *MemStore) Join(_ context.Context, orgID, personID, newRole string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	o := m.orgs[orgID]
	if err := (org.Facts{AccountOf: o.accountOf}).Join(newRole); err != nil {
		return err
	}
	o.roles[personID] = newRole
	return nil
}

// Before makes the person a member without asking, also of an account.
func (m *MemStore) Before(_ context.Context, orgID, personID, role string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.orgs[orgID].roles[personID] = role
	return nil
}

// Role is the person's role in the organization, "" for none.
func (m *MemStore) Role(_ context.Context, orgID, personID string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if o := m.orgs[orgID]; o != nil {
		return o.roles[personID], nil
	}
	return "", nil
}
