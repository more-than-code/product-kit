package handletest

import (
	"errors"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/handle"
)

// RunVerified checks a VerifyStore against the rules handle.VerifyStore states, beside Run. The
// harness has the store as its Store, and Current and AgeNotice.
func RunVerified(t *testing.T, h Harness) {
	if _, ok := h.Store.(handle.VerifyStore); !ok || h.Current == nil || h.AgeNotice == nil {
		t.Fatal("RunVerified needs a handle.VerifyStore as the Store, Current and AgeNotice")
	}
	run := func(name string, f func(*verified)) {
		h.run(t, name, func(s *suite) { f(&verified{s, h.Store.(handle.VerifyStore)}) })
	}
	run("a proof stays with its name", (*verified).proof)
	run("a proof locks the name", (*verified).lock)
	run("a takeover", (*verified).takeover)
	run("the holder picks another name", (*verified).picks)
	run("the interval outlives the takeover", (*verified).interval)
	run("a forced name is no rename", (*verified).forced)
	run("a name nobody has", (*verified).nobody)
	run("a takeover's refusals change nothing", (*verified).refusals)
	run("a takeover canceled", (*verified).canceled)
	run("the holder proves the name", (*verified).holderProves)
	run("an organization is deleted during a takeover", (*verified).deletedMeanwhile)
	run("two takeovers of one name at once", (*verified).startRace)
	run("a takeover finished twice at once", (*verified).finishRace)
	run("a takeover finished while the holder renames", (*verified).renameMeanwhile)
}

type verified struct {
	*suite
	store handle.VerifyStore
}

var (
	gitHubProof = handle.Proof{Kind: handle.KindGitHub, Evidence: "6154722"}
	byHand      = handle.Proof{Kind: handle.KindOperator, Evidence: "trademark, checked by hand"}
)

func (s *verified) must(what string, err error) {
	s.t.Helper()
	if err != nil {
		s.t.Fatalf("%s: %v", what, err)
	}
}

func (s *verified) want(what string, err, want error) {
	s.t.Helper()
	if !errors.Is(err, want) {
		s.t.Errorf("%s = %v, want %v", what, err, want)
	}
}

// is checks the organization's current name and its proof.
func (s *verified) is(org, name string, p handle.Proof) {
	s.t.Helper()
	got, proof, err := s.Current(s.ctx, org)
	if err != nil || got != name || proof != p {
		s.t.Errorf("Current = %q, %+v, %v, want %q, %+v", got, proof, err, name, p)
	}
}

func (s *verified) start(org, name string) handle.Notice {
	s.t.Helper()
	n, err := s.store.StartTakeover(s.ctx, org, name, gitHubProof)
	s.must("StartTakeover", err)
	return n
}

func (s *verified) refuseStart(org, name string, want error) {
	s.t.Helper()
	_, err := s.store.StartTakeover(s.ctx, org, name, gitHubProof)
	s.want("StartTakeover", err, want)
}

func (s *verified) endNotice(name string) {
	s.t.Helper()
	s.must("AgeNotice", s.AgeNotice(s.ctx, name, handle.NoticePeriod+time.Hour))
}

func (s *verified) finish(name, newName string, want handle.Taken) {
	s.t.Helper()
	got, err := s.store.FinishTakeover(s.ctx, name, newName)
	s.must("FinishTakeover", err)
	if got != want {
		s.t.Errorf("FinishTakeover = %+v, want %+v", got, want)
	}
}

func (s *verified) refuseFinish(name, newName string, want error) {
	s.t.Helper()
	_, err := s.store.FinishTakeover(s.ctx, name, newName)
	s.want("FinishTakeover", err, want)
}

func (s *verified) proof() {
	first, second := fresh(), fresh()
	person, org := s.org(first)
	_, other := s.org(fresh())
	s.want("SetProof on another's name", s.store.SetProof(s.ctx, other, first, byHand), handle.ErrNotOwn)
	s.want("SetProof on a free name", s.store.SetProof(s.ctx, org, second, byHand), handle.ErrNotOwn)
	s.is(org, first, handle.Proof{})
	s.must("SetProof", s.store.SetProof(s.ctx, org, first, byHand))
	s.must("SetProof again", s.store.SetProof(s.ctx, org, first, gitHubProof))
	s.is(org, first, gitHubProof)

	s.rename(person, org, second) // a proof is not a rename
	s.is(org, second, handle.Proof{})
	s.must("SetProof on an old name", s.store.SetProof(s.ctx, org, first, byHand))
	s.is(org, second, handle.Proof{})
	s.age(org, handle.RenameInterval+day)
	s.rename(person, org, first)
	s.is(org, first, byHand)
	for range 2 {
		s.must("RemoveProof", s.store.RemoveProof(s.ctx, first))
	}
	s.is(org, first, handle.Proof{})
}

func (s *verified) lock() {
	name := fresh()
	person, org := s.org(name)
	other, claimant := s.org(fresh())
	s.must("SetProof", s.store.SetProof(s.ctx, org, name, gitHubProof))
	s.refuseStart(claimant, name, handle.ErrVerified)
	s.rename(person, org, fresh())
	s.refuseStart(claimant, name, handle.ErrVerified) // also after its organization renames itself
	s.look(other, claimant, name, handle.Held)
	s.must("RemoveProof", s.store.RemoveProof(s.ctx, name))
	s.start(claimant, name)
}

func (s *verified) takeover() {
	name, before, newName := fresh(), fresh(), fresh()
	holder, holderOrg := s.org(name)
	person, org := s.org(before)
	n := s.start(org, name)
	if left := time.Until(n.Due); n.HolderOrgID != holderOrg || left < handle.NoticePeriod-time.Hour || left > handle.NoticePeriod+time.Hour {
		s.t.Errorf("Notice = %+v (in %v), want holder %q in about %v", n, left, holderOrg, handle.NoticePeriod)
	}
	s.is(holderOrg, name, handle.Proof{}) // nothing changes during the notice
	s.is(org, before, handle.Proof{})
	s.look(person, org, name, handle.Held)
	var early *handle.NotDue
	if _, err := s.store.FinishTakeover(s.ctx, name, newName); !errors.As(err, &early) {
		s.t.Errorf("FinishTakeover within the notice = %v, want *NotDue", err)
	} else if d := early.Due.Sub(n.Due).Abs(); d > time.Second {
		s.t.Errorf("NotDue.Due = %v, want the notice's %v", early.Due, n.Due)
	}

	s.endNotice(name)
	s.finish(name, newName, handle.Taken{OrgID: org, HolderOrgID: holderOrg, NewName: newName})
	s.is(org, name, gitHubProof)
	s.is(holderOrg, newName, handle.Proof{})
	s.tooSoon(person, org, before)
	s.age(org, handle.RenameInterval+day)
	s.look(person, org, before, handle.Own)
	s.look(holder, holderOrg, name, handle.Held) // nothing is left of it, not even by going back
	s.refuse(holder, holderOrg, name, handle.ErrUnavailable)
	s.refuseFinish(name, fresh(), handle.ErrNoTakeover)
	s.refuseStart(holderOrg, name, handle.ErrVerified)
}

func (s *verified) picks() {
	name, picked, newName := fresh(), fresh(), fresh()
	holder, holderOrg := s.org(fresh())
	s.rename(holder, holderOrg, name)
	s.tooSoon(holder, holderOrg, picked)
	_, org := s.org("")
	s.start(org, name)
	s.look(holder, holderOrg, picked, handle.Free) // it must be able to
	s.rename(holder, holderOrg, picked)
	s.tooSoon(holder, holderOrg, fresh()) // the name it picked is a rename like any other
	s.tooSoon(holder, holderOrg, name)
	s.endNotice(name)
	s.finish(name, newName, handle.Taken{OrgID: org, HolderOrgID: holderOrg})
	s.is(holderOrg, picked, handle.Proof{})
	s.is(org, name, gitHubProof)
	s.look(holder, "", newName, handle.Free)
}

// interval has organizations with one name, so that after the finish neither has a second one to tell
// the rename by.
func (s *verified) interval() {
	name, picked := fresh(), fresh()
	holder, holderOrg := s.org(name)
	person, org := s.org("")
	s.start(org, name)
	s.rename(holder, holderOrg, picked)
	s.endNotice(name)
	s.finish(name, fresh(), handle.Taken{OrgID: org, HolderOrgID: holderOrg})
	s.tooSoon(holder, holderOrg, fresh())
	s.tooSoon(person, org, fresh())
	for _, o := range []string{holderOrg, org} {
		s.age(o, handle.RenameInterval+day)
	}
	s.rename(holder, holderOrg, fresh())
	s.rename(person, org, fresh())
}

func (s *verified) forced() {
	name, newName, picked := fresh(), fresh(), fresh()
	holder, holderOrg := s.org(fresh())
	s.rename(holder, holderOrg, name)
	_, org := s.org(fresh())
	s.start(org, name)
	s.endNotice(name)
	s.finish(name, newName, handle.Taken{OrgID: org, HolderOrgID: holderOrg, NewName: newName})
	s.look(holder, holderOrg, picked, handle.Free)
	s.rename(holder, holderOrg, picked)
	s.tooSoon(holder, holderOrg, newName)
	s.age(holderOrg, handle.RenameInterval+day)
	s.rename(holder, holderOrg, newName) // its own now, and by its own choice
	s.tooSoon(holder, holderOrg, picked)
}

func (s *verified) nobody() {
	held, deleted := fresh(), fresh()
	s.must("Hold", s.store.Hold(s.ctx, held))
	_, gone := s.org(deleted)
	s.must("SetProof", s.store.SetProof(s.ctx, gone, deleted, byHand))
	s.must("DeleteOrg", s.DeleteOrg(s.ctx, gone))
	for _, name := range []string{held, deleted} {
		_, org := s.org(fresh())
		if n := s.start(org, name); n.HolderOrgID != "" || time.Until(n.Due) > time.Hour {
			s.t.Errorf("Notice = %+v, want no holder and due now", n)
		}
		s.finish(name, fresh(), handle.Taken{OrgID: org})
		s.is(org, name, gitHubProof)
	}
}

func (s *verified) refusals() {
	name, mine := fresh(), fresh()
	holder, holderOrg := s.org(name)
	_, org := s.org(mine)
	_, second := s.org(fresh())
	_, gone := s.org(fresh())
	s.must("DeleteOrg", s.DeleteOrg(s.ctx, gone))
	s.refuseStart(gone, name, handle.ErrNoOrg)
	s.refuseStart(org, fresh(), handle.ErrNotTaken)
	s.refuseStart(org, mine, handle.ErrNotTaken)
	s.refuseFinish(name, fresh(), handle.ErrNoTakeover)
	s.want("CancelTakeover", s.store.CancelTakeover(s.ctx, name), handle.ErrNoTakeover)

	s.start(org, name)
	s.refuseStart(org, name, handle.ErrTakeoverPending)
	s.refuseStart(second, name, handle.ErrTakeoverPending)
	s.endNotice(name)
	s.refuseFinish(name, mine, handle.ErrUnavailable)
	s.is(holderOrg, name, handle.Proof{})
	s.is(org, mine, handle.Proof{})
	s.look(holder, holderOrg, name, handle.Own)
	newName := fresh()
	s.finish(name, newName, handle.Taken{OrgID: org, HolderOrgID: holderOrg, NewName: newName})
}

func (s *verified) canceled() {
	name := fresh()
	holder, holderOrg := s.org(fresh())
	s.rename(holder, holderOrg, name)
	_, org := s.org(fresh())
	s.start(org, name)
	s.endNotice(name)
	s.must("CancelTakeover", s.store.CancelTakeover(s.ctx, name))
	s.refuseFinish(name, fresh(), handle.ErrNoTakeover)
	s.is(holderOrg, name, handle.Proof{})
	s.tooSoon(holder, holderOrg, fresh()) // as before the notice
	if left := time.Until(s.start(org, name).Due); left < handle.NoticePeriod-time.Hour {
		s.t.Errorf("a second notice ends in %v, want the whole %v again", left, handle.NoticePeriod)
	}
}

func (s *verified) holderProves() {
	name := fresh()
	_, holderOrg := s.org(name)
	_, org := s.org(fresh())
	s.start(org, name)
	s.endNotice(name)
	s.must("SetProof", s.store.SetProof(s.ctx, holderOrg, name, byHand))
	s.refuseFinish(name, fresh(), handle.ErrNoTakeover)
	s.refuseStart(org, name, handle.ErrVerified)
	s.is(holderOrg, name, byHand)
}

func (s *verified) deletedMeanwhile() {
	name := fresh()
	_, holderOrg := s.org(name)
	_, first := s.org(fresh())
	_, org := s.org(fresh())
	s.start(first, name)
	s.must("DeleteOrg", s.DeleteOrg(s.ctx, first))
	s.endNotice(name)
	s.refuseFinish(name, fresh(), handle.ErrNoTakeover)
	s.is(holderOrg, name, handle.Proof{})

	s.start(org, name) // the one that asked is gone, so another may
	s.must("DeleteOrg", s.DeleteOrg(s.ctx, holderOrg))
	s.endNotice(name)
	s.finish(name, fresh(), handle.Taken{OrgID: org})
}

func (s *verified) startRace() {
	for range 5 {
		name := fresh()
		s.org(name)
		var orgs [2]string
		for i := range orgs {
			_, orgs[i] = s.org(fresh())
		}
		s.oneWins(both(func(i int) error {
			_, err := s.store.StartTakeover(s.ctx, orgs[i], name, gitHubProof)
			return err
		}), func(err error) bool { return errors.Is(err, handle.ErrTakeoverPending) })
	}
}

func (s *verified) finishRace() {
	for range 5 {
		name := fresh()
		s.org(name)
		_, org := s.org(fresh())
		s.start(org, name)
		s.endNotice(name)
		s.oneWins(both(func(int) error {
			_, err := s.store.FinishTakeover(s.ctx, name, fresh())
			return err
		}), func(err error) bool { return errors.Is(err, handle.ErrNoTakeover) })
		s.is(org, name, gitHubProof)
	}
}

func (s *verified) renameMeanwhile() {
	for range 5 {
		name, picked := fresh(), fresh()
		holder, holderOrg := s.org(name)
		_, org := s.org(fresh())
		s.start(org, name)
		s.endNotice(name)
		errs := both(func(i int) error {
			if i == 0 {
				return s.store.Rename(s.ctx, holder, holderOrg, picked)
			}
			_, err := s.store.FinishTakeover(s.ctx, name, fresh())
			return err
		})
		s.must("at once", errors.Join(errs[:]...))
		s.is(holderOrg, picked, handle.Proof{})
		s.is(org, name, gitHubProof)
	}
}
