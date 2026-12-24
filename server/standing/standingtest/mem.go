package standingtest

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/more-than-code/product-kit/server/operator"
	"github.com/more-than-code/product-kit/server/standing"
	"github.com/more-than-code/product-kit/server/token"
)

// ErrUnknown is what Mem answers for a credential it does not know.
var ErrUnknown = errors.New("standingtest: unknown credential")

// Mem is an in-memory product with people, organizations, sessions, agents, tokens and files. Make it
// with NewMem.
type Mem struct {
	mu sync.Mutex
	d  data

	filesMu sync.Mutex // not part of a transaction, like a bucket
	files   map[string]bool
}

// data is what a transaction changes and can roll back. The values are never changed in place.
type data struct {
	people    map[string]memPerson
	orgs      map[string]memOrg
	members   map[[2]string]bool // {organization, person}: is an owner
	sessions  map[string]string  // to the person
	agents    map[string]string  // to the person
	tokens    map[string]string  // to the organization
	fileRows  map[string][2]string
	blockedBy map[string]time.Time // the remembered blocks, by identity
	audit     []standing.Event
}

type memPerson struct {
	standing.State
	identity string
	operator bool
	tried    time.Time
}

type memOrg struct {
	name     string
	personal bool
}

func (d data) clone() data {
	return data{maps.Clone(d.people), maps.Clone(d.orgs), maps.Clone(d.members), maps.Clone(d.sessions),
		maps.Clone(d.agents), maps.Clone(d.tokens), maps.Clone(d.fileRows), maps.Clone(d.blockedBy), slices.Clone(d.audit)}
}

// NewMem returns an empty product.
func NewMem() *Mem {
	return &Mem{files: map[string]bool{}, d: data{
		people: map[string]memPerson{}, orgs: map[string]memOrg{}, members: map[[2]string]bool{},
		sessions: map[string]string{}, agents: map[string]string{}, tokens: map[string]string{},
		fileRows: map[string][2]string{}, blockedBy: map[string]time.Time{},
	}}
}

// Harness is m for Run.
func (m *Mem) Harness() Harness {
	ops, err := operator.New(memOperators{m}, nil)
	if err != nil {
		panic(err) // nothing is named, so there is nothing to refuse
	}
	return Harness{
		Store: m, Operators: ops, DeleteFiles: m.DeleteFiles, NewPerson: m.newPerson, NewOrg: m.newOrg,
		SignIn: m.SignIn, Connect: m.connect, NewToken: m.newToken,
		Session: func(_ context.Context, c string) error { return m.use(c, false) },
		Agent:   func(_ context.Context, c string) error { return m.use(c, true) },
		Token:   m.useToken, Join: m.Join, MakeOwner: m.MakeOwner, AddFile: m.addFile, Traces: m.traces, Audited: m.audited,
	}
}

type memOperators struct{ m *Mem }

func (o memOperators) Is(_ context.Context, personID string) (bool, error) {
	o.m.mu.Lock()
	defer o.m.mu.Unlock()
	return o.m.d.people[personID].operator, nil
}

func (o memOperators) Grant(ctx context.Context, personID string) (bool, error) {
	return o.Is(ctx, personID)
}

func (m *Mem) newPerson(_ context.Context, operator bool) (Person, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p := Person{token.New("usr_"), token.New("github:")}
	m.d.people[p.ID] = memPerson{identity: p.Identity, operator: operator}
	return p, nil
}

func (m *Mem) newOrg(_ context.Context, personal, owners bool, people ...string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	id := token.New("org_")
	m.d.orgs[id] = memOrg{"Name of " + id[:8], personal}
	for i, p := range people {
		m.d.members[[2]string{id, p}] = i == 0 || owners
	}
	return id, nil
}

// SignIn returns a new session of the person with the identity, making the account of a new one.
func (m *Mem) SignIn(_ context.Context, identity string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.d.blockedBy[identity]; ok {
		return "", standing.ErrBlocked
	}
	id := ""
	for k, p := range m.d.people {
		if p.identity == identity {
			if err := p.SignIn(); err != nil {
				return "", err
			}
			id = k
		}
	}
	if id == "" {
		id = token.New("usr_")
		m.d.people[id] = memPerson{identity: identity}
	}
	session := token.New("ses_")
	m.d.sessions[session] = id
	return session, nil
}

func (m *Mem) connect(_ context.Context, personID string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	access := token.New("agt_")
	m.d.agents[access] = personID
	return access, nil
}

func (m *Mem) newToken(_ context.Context, orgID string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	tok := token.New("tok_")
	m.d.tokens[tok] = orgID
	return tok, nil
}

func (m *Mem) useToken(_ context.Context, tok string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	org, ok := m.d.tokens[tok]
	if !ok {
		return ErrUnknown
	}
	return standing.OrgActs(m.owners(org)...)
}

func (m *Mem) owners(org string) (out []standing.State) {
	for k, owner := range m.d.members {
		if k[0] == org && owner {
			out = append(out, m.d.people[k[1]].State)
		}
	}
	return out
}

// Join makes the person a member of an organization that is not paused.
func (m *Mem) Join(_ context.Context, orgID, personID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := standing.OrgActs(m.owners(orgID)...); err != nil {
		return err
	}
	m.d.members[[2]string{orgID, personID}] = false
	return nil
}

// MakeOwner makes a member who may act an owner.
func (m *Mem) MakeOwner(_ context.Context, orgID, personID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.d.people[personID].Act(); err != nil {
		return err
	}
	m.d.members[[2]string{orgID, personID}] = true
	return nil
}

func (m *Mem) addFile(_ context.Context, personID, orgID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	name := token.New("file_")
	m.d.fileRows[name] = [2]string{orgID, personID}
	m.filesMu.Lock()
	defer m.filesMu.Unlock()
	m.files[name] = true
	return nil
}

// DeleteFiles deletes stored files, there or not.
func (m *Mem) DeleteFiles(_ context.Context, names []string) error {
	m.filesMu.Lock()
	defer m.filesMu.Unlock()
	for _, n := range names {
		delete(m.files, n)
	}
	return nil
}

func (m *Mem) use(credential string, agent bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	from := m.d.sessions
	if agent {
		from = m.d.agents
	}
	id, ok := from[credential]
	if !ok {
		return ErrUnknown
	}
	return m.d.people[id].Act()
}

func (m *Mem) traces(_ context.Context, id string) (n int, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.d.people[id]; ok {
		n++
	}
	if _, ok := m.d.orgs[id]; ok {
		n++
	}
	for k := range m.d.members {
		if k[0] == id || k[1] == id {
			n++
		}
	}
	for _, t := range []map[string]string{m.d.sessions, m.d.agents, m.d.tokens} {
		for _, of := range t {
			if of == id {
				n++
			}
		}
	}
	m.filesMu.Lock()
	defer m.filesMu.Unlock()
	for name, of := range m.d.fileRows {
		if of[0] == id || of[1] == id {
			n++
			if m.files[name] {
				n++
			}
		}
	}
	for _, e := range m.d.audit {
		if e.PersonID == id || e.ActorID == id || e.Reason == id {
			n++
		}
	}
	return n, nil
}

func (m *Mem) audited(_ context.Context, personID string) (out []standing.Event, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, e := range m.d.audit {
		if e.PersonID == personID {
			out = append(out, e)
		}
	}
	return out, nil
}

// Due implements standing.Store.
func (m *Mem) Due(_ context.Context, now time.Time, limit int) (out []standing.Person, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, p := range m.d.people {
		if !p.Due.IsZero() && !p.Due.After(now) {
			out = append(out, standing.Person{ID: id, Due: p.Due})
		}
	}
	slices.SortFunc(out, func(a, b standing.Person) int {
		return cmp.Or(m.d.people[a.ID].tried.Compare(m.d.people[b.ID].tried), a.Due.Compare(b.Due), strings.Compare(a.ID, b.ID))
	})
	return out[:min(limit, len(out))], nil
}

// Tried implements standing.Store.
func (m *Mem) Tried(_ context.Context, personID string, at time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if p, ok := m.d.people[personID]; ok {
		p.tried = at
		m.d.people[personID] = p
	}
	return nil
}

// Tx implements standing.Store. It holds every lock there is.
func (m *Mem) Tx(_ context.Context, f func(standing.Tx) error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	d := m.d.clone()
	if err := f(&memTx{&d}); err != nil {
		return err
	}
	m.d = d
	return nil
}

type memTx struct{ d *data }

func (t *memTx) Lock(_ context.Context, personID string) (standing.Facts, error) {
	p, ok := t.d.people[personID]
	return standing.Facts{State: p.State, Exists: ok, Operator: p.operator}, nil
}

func (t *memTx) SetBlocked(_ context.Context, personID string, by *standing.Event) error {
	p := t.d.people[personID]
	p.Blocked = by != nil
	t.d.people[personID] = p
	return nil
}

func (t *memTx) SetDue(_ context.Context, personID string, due time.Time) error {
	p := t.d.people[personID]
	p.Due = due
	if due.IsZero() {
		p.tried = due
	}
	t.d.people[personID] = p
	return nil
}

func (t *memTx) EndAccess(_ context.Context, personID string) error {
	of := func(_, id string) bool { return id == personID }
	maps.DeleteFunc(t.d.sessions, of)
	maps.DeleteFunc(t.d.agents, of)
	return nil
}

func (t *memTx) Orgs(_ context.Context, personID string) (out []standing.Org, err error) {
	for id, o := range t.d.orgs {
		if !t.d.members[[2]string{id, personID}] {
			continue
		}
		org := standing.Org{ID: id, Name: o.name, Personal: o.personal}
		for k, owner := range t.d.members {
			if k[0] != id || k[1] == personID {
				continue
			}
			org.Others++
			if owner {
				org.Owners++
				if t.d.people[k[1]].Act() == nil {
					org.ActiveOwners++
				}
			}
		}
		out = append(out, org)
	}
	slices.SortFunc(out, func(a, b standing.Org) int { return strings.Compare(a.ID, b.ID) })
	return out, nil
}

func (t *memTx) Files(_ context.Context, personID string, orgIDs []string) (out []string, err error) {
	for name, of := range t.d.fileRows {
		if of[1] == personID || slices.Contains(orgIDs, of[0]) {
			out = append(out, name)
		}
	}
	return out, nil
}

func (t *memTx) KeepBlock(_ context.Context, personID string) error {
	t.d.blockedBy[t.d.people[personID].identity] = time.Now()
	return nil
}

func (t *memTx) Erase(ctx context.Context, personID string, orgIDs []string) error {
	if err := t.EndAccess(ctx, personID); err != nil {
		return err
	}
	delete(t.d.people, personID)
	for _, id := range orgIDs {
		delete(t.d.orgs, id)
	}
	maps.DeleteFunc(t.d.members, func(k [2]string, _ bool) bool { return k[1] == personID || slices.Contains(orgIDs, k[0]) })
	maps.DeleteFunc(t.d.tokens, func(_, org string) bool { return slices.Contains(orgIDs, org) })
	maps.DeleteFunc(t.d.fileRows, func(_ string, of [2]string) bool { return of[1] == personID || slices.Contains(orgIDs, of[0]) })
	for i, e := range t.d.audit {
		if e.PersonID == personID {
			t.d.audit[i].PersonID, t.d.audit[i].Reason = "", ""
		}
		if e.ActorID == personID {
			t.d.audit[i].ActorID = ""
		}
	}
	return nil
}

func (t *memTx) Audit(_ context.Context, e standing.Event) error {
	if e.Action == standing.Erased {
		e.PersonID = ""
	}
	t.d.audit = append(t.d.audit, e)
	return nil
}
