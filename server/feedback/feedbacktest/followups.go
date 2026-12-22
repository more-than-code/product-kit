package feedbacktest

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/feedback"
)

const additionID = "7c1d2c6e-8f1a-4e3b-9c5d-1a2b3c4d5e01"

// RunFollowUps checks a FollowUpStore against the rules it adds to Store. Run it besides Run, with
// the same Harness; its New must return a feedback.FollowUpStore.
func RunFollowUps[Tx any](t *testing.T, h Harness[Tx]) {
	run := func(name string, f func(*suite[Tx], feedback.FollowUpStore[Tx])) {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), timeout)
			defer cancel()
			s := &suite[Tx]{Harness: h, t: t, ctx: ctx, store: h.New(t)}
			more, ok := s.store.(feedback.FollowUpStore[Tx])
			if !ok {
				t.Fatalf("%T is not a feedback.FollowUpStore", s.store)
			}
			f(s, more)
		})
	}
	run("reports without an item", (*suite[Tx]).joined)
	run("additions", (*suite[Tx]).additions)
	run("addition fn error", (*suite[Tx]).additionError)
	run("every valid addition fits", (*suite[Tx]).additionFits)
	run("Erase", (*suite[Tx]).erase)
}

// in runs fn in the user's Locked.
func (s *suite[Tx]) in(userID string, fn func(ctx context.Context, tx Tx) error) {
	s.t.Helper()
	if err := s.store.Locked(s.ctx, userID, fn); err != nil {
		s.t.Fatal(err)
	}
}

func addition(userID, reportID, id string, at time.Time) feedback.AdditionRow {
	return feedback.AdditionRow{
		UserID: userID, Addition: feedback.Addition{ID: id, ReportID: reportID, Note: "It also happens at night."},
		Pictures: 2, CreatedAt: at,
	}
}

func (s *suite[Tx]) counted(more feedback.FollowUpStore[Tx], userID, reportID string, since time.Time, wantReport, wantUser int) {
	s.t.Helper()
	s.in(userID, func(ctx context.Context, tx Tx) error {
		report, user, err := more.CountAdded(ctx, tx, userID, reportID, since)
		if err == nil && (report != wantReport || user != wantUser) {
			s.t.Errorf("CountAdded = %d on the report, %d of the user, want %d and %d", report, user, wantReport, wantUser)
		}
		return err
	})
}

func (s *suite[Tx]) joined(feedback.FollowUpStore[Tx]) {
	user := s.UserID(s.t)
	a, b := row(user, "DEF-a", base), row(user, "DEF-b", base)
	a.ItemID, b.ItemID = "", ""
	first, second := s.save(a), s.save(b)
	if first.ID == second.ID || first.ItemID != "" || second.ItemID != "" {
		s.t.Errorf("two reports without an item: %+v and %+v", first, second)
	}
	s.in(user, func(ctx context.Context, tx Tx) error {
		got, ok, err := s.store.Filed(ctx, tx, user, b.Report.ID)
		if err == nil && (!ok || got.ID != second.ID || got.ItemID != "") {
			s.t.Errorf("Filed = %+v, %v, want %+v", got, ok, second)
		}
		return err
	})
	s.count(user, base, 2, 2)
}

func (s *suite[Tx]) additions(more feedback.FollowUpStore[Tx]) {
	a, b := s.UserID(s.t), s.UserID(s.t)
	one, two, others := row(a, "DEF-1", base), row(a, "DEF-2", base), row(b, "DEF-1", base) // others: the same report id
	for _, r := range []feedback.Row{one, two, others} {
		s.save(r)
	}
	find := func(userID, reportID, id string, want bool) {
		s.t.Helper()
		s.in(userID, func(ctx context.Context, tx Tx) error {
			at, ok, err := more.Added(ctx, tx, userID, reportID, id)
			if err == nil && (ok != want || ok && !at.Equal(base)) {
				s.t.Errorf("Added = %s, %v, want %v at %s", at, ok, want, base)
			}
			return err
		})
	}
	save := func(r feedback.AdditionRow) {
		s.t.Helper()
		s.in(r.UserID, func(ctx context.Context, tx Tx) error { return more.SaveAddition(ctx, tx, r) })
	}
	find(a, one.Report.ID, additionID, false)
	s.counted(more, a, one.Report.ID, base, 0, 0)
	save(addition(a, one.Report.ID, additionID, base))
	find(a, one.Report.ID, additionID, true)
	find(a, two.Report.ID, additionID, false)
	find(b, others.Report.ID, additionID, false)

	other := additionID[:len(additionID)-1] + "2"
	save(addition(a, one.Report.ID, other, base.Add(-time.Microsecond)))
	save(addition(a, two.Report.ID, additionID, base.Add(time.Hour))) // the same id on another report
	save(addition(b, others.Report.ID, additionID, base))
	s.counted(more, a, one.Report.ID, base, 2, 2)
	s.counted(more, a, two.Report.ID, base.Add(-time.Hour), 1, 3)
	s.counted(more, b, others.Report.ID, base, 1, 1)
	s.count(a, base.Add(-time.Hour), 2, 3) // additions are not reports
}

func (s *suite[Tx]) additionError(more feedback.FollowUpStore[Tx]) {
	user := s.UserID(s.t)
	r := row(user, sent, base)
	s.save(r)
	err := s.store.Locked(s.ctx, user, func(ctx context.Context, tx Tx) error {
		if err := more.SaveAddition(ctx, tx, addition(user, r.Report.ID, additionID, base)); err != nil {
			s.t.Errorf("SaveAddition: %v", err)
		}
		if err := more.Erase(ctx, tx, user, r.Report.ID); err != nil {
			s.t.Errorf("Erase: %v", err)
		}
		return errFn
	})
	if !errors.Is(err, errFn) {
		s.t.Errorf("Locked returned %v, want fn's error", err)
	}
	s.counted(more, user, r.Report.ID, base, 0, 0)
	s.deleted(user, r.Report.ID, false)
}

func (s *suite[Tx]) additionFits(more feedback.FollowUpStore[Tx]) {
	user := s.UserID(s.t)
	r := row(user, sent, base)
	s.save(r)
	long := addition(user, r.Report.ID, additionID, base)
	long.Note = strings.Repeat("學", feedback.MaxNote)
	long.Pictures = 0
	empty := addition(user, r.Report.ID, additionID[:len(additionID)-1]+"2", base)
	empty.Note = ""
	empty.Pictures = feedback.MaxPictures
	for _, a := range []feedback.AdditionRow{long, empty} {
		s.in(user, func(ctx context.Context, tx Tx) error { return more.SaveAddition(ctx, tx, a) })
	}
	s.counted(more, user, r.Report.ID, base, 2, 2)
}

func (s *suite[Tx]) deleted(userID, reportID string, want bool) {
	s.t.Helper()
	s.in(userID, func(ctx context.Context, tx Tx) error {
		got, ok, err := s.store.Filed(ctx, tx, userID, reportID)
		if err == nil && (!ok || got.Deleted != want) {
			s.t.Errorf("Filed = %+v, %v, want Deleted %v", got, ok, want)
		}
		return err
	})
}

// erase cannot see whether the text is gone: the Store has no way to read it. The product's own
// test does that.
func (s *suite[Tx]) erase(more feedback.FollowUpStore[Tx]) {
	a, b := s.UserID(s.t), s.UserID(s.t)
	mine, kept, others := row(a, "DEF-1", base), row(a, "DEF-2", base), row(b, "DEF-1", base)
	for _, r := range []feedback.Row{mine, kept, others} {
		s.save(r)
		s.in(r.UserID, func(ctx context.Context, tx Tx) error {
			return more.SaveAddition(ctx, tx, addition(r.UserID, r.Report.ID, additionID, base))
		})
	}
	s.deleted(a, mine.Report.ID, false)
	for range 2 { // again changes nothing
		s.in(a, func(ctx context.Context, tx Tx) error { return more.Erase(ctx, tx, a, mine.Report.ID) })
	}
	s.deleted(a, mine.Report.ID, true)
	s.deleted(a, kept.Report.ID, false)
	s.deleted(b, others.Report.ID, false)
	s.count(a, base, 2, 3)
	s.counted(more, a, mine.Report.ID, base, 1, 2)
}
