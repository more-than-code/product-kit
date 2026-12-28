package projecttest

import (
	"context"
	"sync"

	"github.com/more-than-code/product-kit/server/org"
	"github.com/more-than-code/product-kit/server/org/orgtest"
	"github.com/more-than-code/product-kit/server/project"
	"github.com/more-than-code/product-kit/server/token"
)

// MemStore is an in-memory project.Store, for tests. The zero value is ready. Orgs is its org.Store.
type MemStore struct {
	// Offers are the visibilities it allows, nil for all of them.
	Offers []string

	mu       sync.Mutex // held around every change of orgs too
	orgs     orgtest.MemStore
	accounts map[string]string // account to its person
	projects map[string]*memProject
	invites  map[string]memInvite
}

type memProject struct {
	org, visibility string
	people          map[string]memRole
}

type memRole struct {
	role    string
	outside bool
}

type memInvite struct{ from, project, role string }

// Orgs is the org.Store over the same people.
func (m *MemStore) Orgs() org.Store { return memOrgs{m} }

type memOrgs struct{ m *MemStore }

func (o memOrgs) Account(ctx context.Context, personID, name string) (string, error) {
	o.m.mu.Lock()
	defer o.m.mu.Unlock()
	id, err := o.m.orgs.Account(ctx, personID, name)
	if err == nil {
		if o.m.accounts == nil {
			o.m.accounts = map[string]string{}
		}
		o.m.accounts[id] = personID
	}
	return id, err
}

func (o memOrgs) Create(ctx context.Context, personID, name string) (string, error) {
	return o.m.orgs.Create(ctx, personID, name)
}

func (o memOrgs) SetRole(ctx context.Context, actorID, orgID, personID, role string) error {
	o.m.mu.Lock()
	defer o.m.mu.Unlock()
	return o.m.orgs.SetRole(ctx, actorID, orgID, personID, role)
}

// Remove ends the person's project roles too.
func (o memOrgs) Remove(ctx context.Context, actorID, orgID, personID string) error {
	o.m.mu.Lock()
	defer o.m.mu.Unlock()
	if err := o.m.orgs.Remove(ctx, actorID, orgID, personID); err != nil {
		return err
	}
	for _, p := range o.m.projects {
		if p.org == orgID {
			delete(p.people, personID)
		}
	}
	return nil
}

// JoinOrg makes the person a member of the organization.
func (m *MemStore) JoinOrg(ctx context.Context, orgID, personID, role string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.orgs.Join(ctx, orgID, personID, role)
}

// NewProject makes a private project in the organization.
func (m *MemStore) NewProject(_ context.Context, orgID, _ string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.projects == nil {
		m.projects = map[string]*memProject{}
	}
	id := token.New("prj_")
	m.projects[id] = &memProject{org: orgID, visibility: project.Private, people: map[string]memRole{}}
	return id, nil
}

// Invite stores an invitation, whoever it is from.
func (m *MemStore) Invite(_ context.Context, fromID, projectID, role string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.invites == nil {
		m.invites = map[string]memInvite{}
	}
	id := token.New("inv_")
	m.invites[id] = memInvite{fromID, projectID, role}
	return id, nil
}

// MarkOutside gives the person a role marked Outside.
func (m *MemStore) MarkOutside(_ context.Context, projectID, personID, role string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.projects[projectID].people[personID] = memRole{role, true}
	return nil
}

func (m *MemStore) person(ctx context.Context, p *memProject, personID string) project.Person {
	orgRole, _ := m.orgs.Role(ctx, p.org, personID) // its error is always nil
	r := p.people[personID]
	return project.Person{OrgRole: orgRole, ProjectRole: r.role, Outside: r.outside}
}

// Access is what the person may do on the project.
func (m *MemStore) Access(ctx context.Context, personID, projectID string) (project.Access, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p := m.projects[projectID]
	if p == nil {
		return project.Access{}, nil
	}
	return m.person(ctx, p, personID).Access(p.visibility), nil
}

// List is the organization's projects the person can open.
func (m *MemStore) List(ctx context.Context, personID, orgID string) (ids []string, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, p := range m.projects {
		if p.org == orgID && m.person(ctx, p, personID).Access(p.visibility).Role != "" {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

// Move moves the project when the person owns both organizations. Its invitations end.
func (m *MemStore) Move(ctx context.Context, v org.Move) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	from, _ := m.orgs.Role(ctx, v.FromOrgID, v.PersonID)
	to, _ := m.orgs.Role(ctx, v.ToOrgID, v.PersonID)
	p := m.projects[v.ProjectID]
	switch {
	case from != "owner" || to != "owner":
		return org.ErrForbidden
	case p == nil || p.org != v.FromOrgID:
		return org.ErrProjectChanged
	}
	p.org, p.visibility = v.ToOrgID, project.Private
	for id := range p.people {
		if r, _ := m.orgs.Role(ctx, v.ToOrgID, id); r == "" {
			delete(p.people, id)
		}
	}
	for id, i := range m.invites {
		if i.project == v.ProjectID {
			delete(m.invites, id)
		}
	}
	return nil
}

// change runs f on the project and the Facts about the two people.
func (m *MemStore) change(ctx context.Context, actorID, projectID, personID string, f func(*memProject, project.Facts) error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.locked(ctx, actorID, projectID, personID, f)
}

func (m *MemStore) locked(ctx context.Context, actorID, projectID, personID string, f func(*memProject, project.Facts) error) error {
	p := m.projects[projectID]
	if p == nil {
		return project.ErrNotFound
	}
	return f(p, project.Facts{ActorID: actorID, TargetID: personID,
		Actor: m.person(ctx, p, actorID), Target: m.person(ctx, p, personID), Visibility: p.visibility, AccountOf: m.accounts[p.org]})
}

// Add implements project.Store.
func (m *MemStore) Add(ctx context.Context, actorID, projectID, personID, role string) error {
	return m.change(ctx, actorID, projectID, personID, func(p *memProject, f project.Facts) error {
		err := f.Add(role)
		if err == nil {
			p.people[personID] = memRole{role: role}
		}
		return err
	})
}

// SetRole implements project.Store.
func (m *MemStore) SetRole(ctx context.Context, actorID, projectID, personID, role string) error {
	return m.change(ctx, actorID, projectID, personID, func(p *memProject, f project.Facts) error {
		err := f.SetRole(role)
		if err == nil {
			p.people[personID] = memRole{role: role}
		}
		return err
	})
}

// Remove implements project.Store.
func (m *MemStore) Remove(ctx context.Context, actorID, projectID, personID string) error {
	return m.change(ctx, actorID, projectID, personID, func(p *memProject, f project.Facts) error {
		err := f.Remove()
		if err == nil {
			delete(p.people, personID)
		}
		return err
	})
}

// SetVisibility implements project.Store.
func (m *MemStore) SetVisibility(ctx context.Context, actorID, projectID, visibility string) error {
	offers := m.Offers
	if offers == nil {
		offers = project.Visibilities
	}
	return m.change(ctx, actorID, projectID, "", func(p *memProject, f project.Facts) error {
		err := f.SetVisibility(visibility, offers)
		if err == nil {
			p.visibility = visibility
		}
		return err
	})
}

// Join implements project.Store. An invitation works once.
func (m *MemStore) Join(ctx context.Context, personID, inviteID string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	v, ok := m.invites[inviteID]
	if !ok || m.projects[v.project] == nil {
		return "", project.ErrInvite
	}
	err := m.locked(ctx, v.from, v.project, personID, func(p *memProject, f project.Facts) error {
		orgRole, projectRole, err := f.Join(v.role)
		if err != nil {
			return err
		}
		p.people[personID] = memRole{role: projectRole}
		delete(m.invites, inviteID)
		return m.orgs.Join(ctx, p.org, personID, orgRole)
	})
	if err != nil {
		return "", err
	}
	return v.project, nil
}
