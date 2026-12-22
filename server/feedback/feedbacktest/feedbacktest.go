// Package feedbacktest has Run, the contract every product's feedback.Store must pass, an
// in-memory Store and a stand-in for Defect Drainer. Import it from tests only.
package feedbacktest

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/feedback"
)

// Harness is how the suite reaches the product's store.
type Harness[Tx any] struct {
	// New returns an empty store.
	New func(t *testing.T) feedback.Store[Tx]
	// UserID returns a user that exists in the store's database (for foreign keys), a different one
	// on each call.
	UserID func(t *testing.T) string
}

const (
	sent    = "DEF-test-1"
	timeout = 30 * time.Second // for a case that would hang on a lock
)

var (
	// base has whole microseconds, as Postgres keeps time.
	base   = time.Date(2026, 1, 2, 3, 4, 5, 678901000, time.UTC)
	errFn  = errors.New("feedbacktest: fn failed")
	report = feedback.Report{
		ID:     "4b0d2c6e-8f1a-4e3b-9c5d-1a2b3c4d5e01",
		Draft:  feedback.Draft{Kind: feedback.KindDefect, Title: "The page stays empty", Details: "I opened it and nothing came."},
		Client: feedback.ClientWeb,
	}
)

type suite[Tx any] struct {
	Harness[Tx]
	t     *testing.T
	ctx   context.Context
	store feedback.Store[Tx]
}

// Run checks a Store against the rules feedback.Store states.
func Run[Tx any](t *testing.T, h Harness[Tx]) {
	run := func(name string, f func(*suite[Tx])) {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), timeout)
			defer cancel()
			f(&suite[Tx]{Harness: h, t: t, ctx: ctx, store: h.New(t)})
		})
	}
	run("stored once", (*suite[Tx]).once)
	run("another user's report", (*suite[Tx]).otherUser)
	run("every valid report fits", (*suite[Tx]).fits)
	run("Filed", (*suite[Tx]).filed)
	run("Sent", (*suite[Tx]).sent)
	run("fn error", (*suite[Tx]).fnError)
	run("fn panic", (*suite[Tx]).fnPanic)
	run("one Locked per user at a time", (*suite[Tx]).serial)
	run("other users do not wait", (*suite[Tx]).independent)
}

// row is a report of its own id for each item.
func row(userID, item string, at time.Time) feedback.Row {
	r := report
	sum := sha256.Sum256([]byte(item))
	r.ID = fmt.Sprintf("%x-%x-4%.3x-8%.3x-%x", sum[:4], sum[4:6], sum[6:8], sum[8:10], sum[10:16])
	return feedback.Row{UserID: userID, Report: r, Source: "test", Reference: feedback.Reference(userID, r.ID), ItemID: item, CreatedAt: at}
}

func (s *suite[Tx]) save(r feedback.Row) feedback.Saved {
	s.t.Helper()
	var saved feedback.Saved
	err := s.store.Locked(s.ctx, r.UserID, func(ctx context.Context, tx Tx) (err error) {
		saved, err = s.store.Save(ctx, tx, r)
		return err
	})
	if err != nil {
		s.t.Fatalf("Save: %v", err)
	}
	if saved.ID == "" {
		s.t.Fatal("Save returned no id")
	}
	return saved
}

func (s *suite[Tx]) count(userID string, since time.Time, wantUser, wantAll int) {
	s.t.Helper()
	err := s.store.Locked(s.ctx, userID, func(ctx context.Context, tx Tx) error {
		user, all, err := s.store.Sent(ctx, tx, userID, since)
		if err == nil && (user != wantUser || all != wantAll) {
			s.t.Errorf("Sent = %d of the user, %d in all, want %d and %d", user, all, wantUser, wantAll)
		}
		return err
	})
	if err != nil {
		s.t.Fatalf("Sent: %v", err)
	}
}

func (s *suite[Tx]) once() {
	user := s.UserID(s.t)
	first := s.save(row(user, sent, base))
	if first.ItemID != sent || !first.CreatedAt.Equal(base) {
		s.t.Errorf("Save returned %+v, want item %s at %s", first, sent, base)
	}
	again := s.save(row(user, sent, base.Add(time.Hour)))
	if again.ID != first.ID || again.ItemID != sent || !again.CreatedAt.Equal(base) {
		s.t.Errorf("the report sent again returned %+v, want the first row %+v", again, first)
	}
	if other := s.save(row(user, "DEF-test-2", base)); other.ID == first.ID {
		s.t.Error("another report returned the first row")
	}
	s.count(user, base, 2, 2)
}

func (s *suite[Tx]) otherUser() {
	a, b := s.UserID(s.t), s.UserID(s.t)
	first := s.save(row(a, sent, base))
	if second := s.save(row(b, sent, base)); second.ID == first.ID {
		s.t.Error("a user got another user's row")
	}
	s.count(a, base, 1, 2)
}

func (s *suite[Tx]) fits() {
	user := s.UserID(s.t)
	long := row(user, "DEF-"+strings.Repeat("x", 121), base)
	long.Report.Kind = feedback.KindRequirement
	// Four times the limits: redaction can make a text longer ("a@b.co" to "[redacted-email]").
	long.Report.Title = strings.Repeat("學", 4*feedback.MaxTitle)
	long.Report.Details = strings.Repeat("學", 4*feedback.MaxDetails)
	long.Report.Route = strings.Repeat("學", 4*feedback.MaxRoute)
	long.Report.AppVersion = strings.Repeat("9", 4*feedback.MaxAppVersion)
	s.save(long)
	empty := row(user, "DEF-empty", base) // redaction can also leave nothing
	empty.Report.Title, empty.Report.Details = "", ""
	s.save(empty)
	for _, client := range []string{feedback.ClientWeb, feedback.ClientIOS, feedback.ClientAndroid, feedback.ClientMCP} {
		r := row(user, "DEF-"+client, base)
		r.Report.Client = client
		s.save(r)
	}
}

func (s *suite[Tx]) filed() {
	a, b := s.UserID(s.t), s.UserID(s.t)
	r := row(a, sent, base)
	find := func(userID, reportID string, want feedback.Saved, wantOK bool) {
		s.t.Helper()
		err := s.store.Locked(s.ctx, userID, func(ctx context.Context, tx Tx) error {
			got, ok, err := s.store.Filed(ctx, tx, userID, reportID)
			if err == nil && (ok != wantOK || ok && (got.ID != want.ID || got.ItemID != want.ItemID || !got.CreatedAt.Equal(want.CreatedAt))) {
				s.t.Errorf("Filed = %+v, %v, want %+v, %v", got, ok, want, wantOK)
			}
			return err
		})
		if err != nil {
			s.t.Fatalf("Filed: %v", err)
		}
	}
	find(a, r.Report.ID, feedback.Saved{}, false)
	first := s.save(r)
	s.save(row(a, "DEF-test-2", base.Add(time.Hour)))
	find(a, r.Report.ID, first, true)
	find(b, r.Report.ID, feedback.Saved{}, false) // another user's report
	second := s.save(row(b, sent, base.Add(time.Hour)))
	find(b, r.Report.ID, second, true)
}

func (s *suite[Tx]) sent() {
	a, b := s.UserID(s.t), s.UserID(s.t)
	s.count(a, base, 0, 0)
	s.save(row(a, "DEF-before", base.Add(-time.Microsecond)))
	s.save(row(a, "DEF-at", base))
	s.save(row(a, "DEF-after", base.Add(time.Hour)))
	s.save(row(b, "DEF-other", base.Add(time.Hour)))
	s.count(a, base, 2, 3)
	s.count(b, base, 1, 3)
	s.count(a, base.Add(-time.Hour), 3, 4)
}

func (s *suite[Tx]) fnError() {
	user := s.UserID(s.t)
	err := s.store.Locked(s.ctx, user, func(ctx context.Context, tx Tx) error {
		if _, err := s.store.Save(ctx, tx, row(user, sent, base)); err != nil {
			s.t.Errorf("Save: %v", err)
		}
		return errFn
	})
	if !errors.Is(err, errFn) {
		s.t.Errorf("Locked returned %v, want fn's error", err)
	}
	s.count(user, base, 0, 0)
}

func (s *suite[Tx]) fnPanic() {
	user := s.UserID(s.t)
	func() {
		defer func() {
			if recover() == nil {
				s.t.Error("a panic in fn did not continue up")
			}
		}()
		_ = s.store.Locked(s.ctx, user, func(ctx context.Context, tx Tx) error {
			if _, err := s.store.Save(ctx, tx, row(user, sent, base)); err != nil {
				s.t.Errorf("Save: %v", err)
			}
			panic("feedbacktest")
		})
	}()
	s.count(user, base, 0, 0) // hangs until the timeout when the lock was kept
}

// serial sends at once what a daily limit of three must cut: each fn has to see what the ones
// before it committed.
func (s *suite[Tx]) serial() {
	const limit, tries = 3, 8
	user := s.UserID(s.t)
	var wg sync.WaitGroup
	for i := range tries {
		wg.Go(func() {
			err := s.store.Locked(s.ctx, user, func(ctx context.Context, tx Tx) error {
				n, _, err := s.store.Sent(ctx, tx, user, base)
				if err != nil || n >= limit {
					return err
				}
				time.Sleep(5 * time.Millisecond) // the push
				_, err = s.store.Save(ctx, tx, row(user, "DEF-"+string(rune('a'+i)), base))
				return err
			})
			if err != nil {
				s.t.Errorf("Locked: %v", err)
			}
		})
	}
	wg.Wait()
	s.count(user, base, limit, limit)
}

func (s *suite[Tx]) independent() {
	a, b := s.UserID(s.t), s.UserID(s.t)
	err := s.store.Locked(s.ctx, a, func(ctx context.Context, tx Tx) error {
		if _, err := s.store.Save(ctx, tx, row(a, sent, base)); err != nil {
			return err
		}
		wait, cancel := context.WithTimeout(s.ctx, 5*time.Second)
		defer cancel()
		done := make(chan error, 1)
		go func() {
			done <- s.store.Locked(wait, b, func(ctx context.Context, tx Tx) error {
				_, err := s.store.Save(ctx, tx, row(b, sent, base))
				return err
			})
		}()
		select {
		case err := <-done:
			return err
		case <-wait.Done():
			return errors.New("a second user waited for the first")
		}
	})
	if err != nil {
		s.t.Fatal(err)
	}
}
