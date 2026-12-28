package orgtest

import (
	"errors"
	"testing"

	"github.com/more-than-code/product-kit/server/handle"
	"github.com/more-than-code/product-kit/server/org"
	"github.com/more-than-code/product-kit/server/role"
)

type convertSuite struct {
	*suite
	store org.ConvertStore
}

// RunConvert checks a ConvertStore against the rules it states. h is the Harness of Run.
func RunConvert(t *testing.T, h Harness, store org.ConvertStore) {
	run := func(name string, f func(*convertSuite)) {
		t.Run(name, func(t *testing.T) { f(&convertSuite{&suite{Harness: h, t: t, ctx: t.Context()}, store}) })
	}
	run("an account becomes an organization", (*convertSuite).convert)
	run("the name it has already", (*convertSuite).sameName)
	run("who and what is refused", (*convertSuite).refused)
	run("a name that is refused", (*convertSuite).names)
	run("the limit on owned organizations", (*convertSuite).limit)
	run("twice at once", (*convertSuite).race)
}

// still checks that id is the person's account, as before a refusal.
func (s *convertSuite) still(person, id string) {
	s.t.Helper()
	if got := s.must(s.Store.Account(s.ctx, person, "")); got != id {
		s.t.Errorf("the account is %q, want %q as before", got, id)
	}
}

func (s *convertSuite) convert() {
	person, old, name := s.Person(s.t), fresh(), fresh()
	id := s.must(s.Store.Account(s.ctx, person, old))
	account := s.must(s.store.Convert(s.ctx, person, id, name))
	if account == id {
		s.t.Fatal("the new account is the organization")
	}
	s.role(id, person, role.Owner)
	s.role(account, person, role.Owner)
	s.name(id, person, name, handle.Own)
	s.still(person, account)
	// The old name stays the organization's: nobody takes it, the new account neither.
	s.name(account, person, old, handle.Held)
	s.name("", s.Person(s.t), old, handle.Held)
	// It is an ordinary organization now, with other owners, and its first owner can leave.
	second := s.join(id, role.Member)
	s.want("a second owner", s.Store.SetRole(s.ctx, person, id, second, role.Owner), nil)
	s.want("the person leaves", s.Store.Remove(s.ctx, person, id, person), nil)
	s.still(person, account)
	// And the new account is one: it takes a name and can be turned again.
	if err := s.Names.Rename(s.ctx, person, account, fresh()); err != nil {
		s.t.Errorf("the new account's first name: %v", err)
	}
	s.want("the account's person leaves", s.Store.Remove(s.ctx, person, account, person), org.ErrPersonal)
}

func (s *convertSuite) sameName() {
	person, name := s.Person(s.t), fresh()
	id := s.must(s.Store.Account(s.ctx, person, name))
	account := s.must(s.store.Convert(s.ctx, person, id, name))
	s.name(id, person, name, handle.Own)
	s.name(account, person, name, handle.Held)
	// A nameless account gets its first name.
	first := fresh()
	next := s.must(s.store.Convert(s.ctx, person, account, first))
	s.name(account, person, first, handle.Own)
	s.still(person, next)
}

func (s *convertSuite) refused() {
	person, stranger := s.Person(s.t), s.Person(s.t)
	id := s.must(s.Store.Account(s.ctx, person, ""))
	name := fresh()
	try := func(what, who, orgID string, want error) {
		s.t.Helper()
		_, err := s.store.Convert(s.ctx, who, orgID, name)
		s.want(what, err, want)
	}
	try("somebody else's account", stranger, id, org.ErrForbidden)
	try("an organization that does not exist", person, "no-such-org", org.ErrForbidden)
	ordinary, owner := s.org()
	try("an ordinary organization", owner, ordinary, org.ErrNotAccount)
	try("the same, by its admin", s.join(ordinary, role.Admin), ordinary, org.ErrForbidden)
	s.still(person, id)
	s.name("", person, name, handle.Free)
}

func (s *convertSuite) names() {
	person, taken := s.Person(s.t), fresh()
	s.must(s.Store.Create(s.ctx, s.Person(s.t), taken))
	id := s.must(s.Store.Account(s.ctx, person, fresh()))
	_, err := s.store.Convert(s.ctx, person, id, taken)
	s.want("a taken name", err, handle.ErrUnavailable)
	s.still(person, id)
	// A name changed a moment ago can be kept, not changed again.
	renamed := fresh()
	if err := s.Names.Rename(s.ctx, person, id, renamed); err != nil {
		s.t.Fatal(err)
	}
	var soon *handle.TooSoon
	if _, err := s.store.Convert(s.ctx, person, id, fresh()); !errors.As(err, &soon) {
		s.t.Errorf("a second new name at once = %v, want TooSoon", err)
	}
	s.still(person, id)
	if account := s.must(s.store.Convert(s.ctx, person, id, renamed)); account == id {
		s.t.Error("the account did not change")
	}
}

func (s *convertSuite) limit() {
	person := s.Person(s.t)
	id := s.must(s.Store.Account(s.ctx, person, ""))
	for range org.MaxOwned - 1 {
		s.must(s.Store.Create(s.ctx, person, fresh()))
	}
	name := fresh()
	_, err := s.store.Convert(s.ctx, person, id, name)
	s.want("one more than the limit", err, org.ErrLimit)
	s.still(person, id)
	s.name("", person, name, handle.Free)
}

func (s *convertSuite) race() {
	for range 5 {
		person := s.Person(s.t)
		id := s.must(s.Store.Account(s.ctx, person, ""))
		names := [2]string{fresh(), fresh()}
		var accounts [2]string
		errs := both(func(i int) (err error) {
			accounts[i], err = s.store.Convert(s.ctx, person, id, names[i])
			return err
		})
		if (errs[0] == nil) == (errs[1] == nil) || !errors.Is(errors.Join(errs[:]...), org.ErrNotAccount) {
			s.t.Fatalf("at once: %v and %v, want one to win and the other refused", errs[0], errs[1])
		}
		for i, err := range errs {
			if err == nil {
				s.still(person, accounts[i])
				s.name(id, person, names[i], handle.Own)
				s.name("", person, names[1-i], handle.Free)
			}
		}
	}
}
