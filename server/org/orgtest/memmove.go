package orgtest

import (
	"context"
	"errors"
	"slices"
	"strconv"

	"github.com/more-than-code/product-kit/server/org"
)

// memProject is a project of MemStore. A move changes a copy, which replaces it on commit.
type memProject struct {
	org, name     string
	people        []string // in this project only
	invites, jobs int
	moves         []string // the organizations whose log has a move of it, one entry a move
}

// MoveTx implements org.MoveStore.
func (m *MemStore) MoveTx(_ context.Context, f func(org.MoveTx) error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	tx := &memMove{m: m}
	if err := f(tx); err != nil {
		return err
	}
	if tx.p != nil {
		*tx.stored = *tx.p
	}
	return nil
}

type memMove struct {
	m         *MemStore
	stored, p *memProject
}

func (t *memMove) role(orgID, personID string) string {
	if o := t.m.orgs[orgID]; o != nil {
		return o.roles[personID]
	}
	return ""
}

func (t *memMove) Lock(_ context.Context, m org.Move) (org.MoveFacts, error) {
	f := org.MoveFacts{FromRole: t.role(m.FromOrgID, m.PersonID), ToRole: t.role(m.ToOrgID, m.PersonID)}
	if p := t.m.projects[m.ProjectID]; p != nil && p.org == m.FromOrgID {
		c := *p
		c.moves = slices.Clone(p.moves)
		t.stored, t.p, f.InFrom = p, &c, true
	}
	return f, nil
}

func (t *memMove) Blockers(_ context.Context, m org.Move) (org.Blockers, error) {
	return org.Blockers{Counts: map[string]int{"jobs": t.p.jobs}, NameTaken: t.m.named(m.ToOrgID, t.p.name)}, nil
}

func (t *memMove) Leaving(_ context.Context, m org.Move) (org.Leaving, error) {
	lost := map[string]bool{}
	for id := range t.m.orgs[m.FromOrgID].roles {
		lost[id] = true
	}
	for _, id := range t.p.people {
		lost[id] = true
	}
	for id := range t.m.orgs[m.ToOrgID].roles {
		delete(lost, id)
	}
	return org.Leaving{People: len(lost), Invites: t.p.invites}, nil
}

func (t *memMove) Rewrite(_ context.Context, m org.Move) ([]org.Warning, error) {
	t.p.org, t.p.people, t.p.invites = m.ToOrgID, nil, 0
	return nil, nil
}

func (t *memMove) Audit(_ context.Context, _ org.Move, orgID string) error {
	t.p.moves = append(t.p.moves, orgID)
	return nil
}

func (m *MemStore) named(orgID, name string) bool {
	for _, p := range m.projects {
		if p.org == orgID && p.name == name {
			return true
		}
	}
	return false
}

// NewProject makes a project in the organization.
func (m *MemStore) NewProject(_ context.Context, orgID, name string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.named(orgID, name) {
		return "", errors.New("orgtest: the project's name is taken")
	}
	if m.projects == nil {
		m.projects = map[string]*memProject{}
	}
	id := "project-" + strconv.Itoa(len(m.projects)+1)
	m.projects[id] = &memProject{org: orgID, name: name}
	return id, nil
}

// project runs f on a project that exists.
func (m *MemStore) project(id string, f func(*memProject)) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	p := m.projects[id]
	if p == nil {
		return errors.New("orgtest: no such project")
	}
	f(p)
	return nil
}

// ProjectOrg is the organization the project is in.
func (m *MemStore) ProjectOrg(_ context.Context, projectID string) (orgID string, err error) {
	err = m.project(projectID, func(p *memProject) { orgID = p.org })
	return orgID, err
}

// Block gives the project a running job, which holds it.
func (m *MemStore) Block(_ context.Context, projectID string) error {
	return m.project(projectID, func(p *memProject) { p.jobs++ })
}

// AddPerson gives the person a place in this project only.
func (m *MemStore) AddPerson(_ context.Context, projectID, personID string) error {
	return m.project(projectID, func(p *memProject) { p.people = append(p.people, personID) })
}

// Invite makes a pending invitation to the project.
func (m *MemStore) Invite(_ context.Context, projectID string) error {
	return m.project(projectID, func(p *memProject) { p.invites++ })
}

// Access counts the project-only people and the pending invitations.
func (m *MemStore) Access(_ context.Context, projectID string) (people, invites int, err error) {
	err = m.project(projectID, func(p *memProject) { people, invites = len(p.people), p.invites })
	return people, invites, err
}

// Audited counts the project's moves in the organization's log.
func (m *MemStore) Audited(_ context.Context, orgID, projectID string) (n int, err error) {
	err = m.project(projectID, func(p *memProject) {
		for _, id := range p.moves {
			if id == orgID {
				n++
			}
		}
	})
	return n, err
}
