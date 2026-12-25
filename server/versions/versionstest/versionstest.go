// Package versionstest has Run, the contract every product's versions.Store must pass, and Mem, a
// database in memory for a product's own tests. Import it from tests only.
package versionstest

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/versions"
)

// Harness is how the suite reaches the product's store. Its database is one for tests, with the
// product's real migrations.
type Harness[DB any] struct {
	Store versions.Store[DB]
	// DB is the product's pool: queries on it are outside any transaction.
	DB DB
	// InTx runs fn in a transaction as the product's own saves do, committed when fn returns nil and
	// rolled back otherwise, and returns fn's error.
	InTx func(ctx context.Context, fn func(DB) error) error
	// Record is a record that has no versions, a different one on each call.
	Record func(t *testing.T) versions.Record
	// UserID is the id of a person who may save, a different one on each call.
	UserID func(t *testing.T) string
}

// Run checks the store's rules, and that of two saves from one version only one lands.
func Run[DB any](t *testing.T, h Harness[DB]) {
	run := func(name string, f func(*suite[DB])) {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()
			f(&suite[DB]{Harness: h, t: t, ctx: ctx, service: versions.Service[DB]{Store: h.Store}, user: h.UserID(t)})
		})
	}
	run("a version reads back as it was saved", (*suite[DB]).roundTrip)
	run("a record without versions", (*suite[DB]).empty)
	run("a taken number is refused, and the transaction goes on", (*suite[DB]).taken)
	run("the list", (*suite[DB]).list)
	run("records do not mix", (*suite[DB]).apart)
	run("a rolled back save leaves nothing", (*suite[DB]).rollback)
	run("a stale save and a restore", (*suite[DB]).stale)
	run("several saves at once from one version", (*suite[DB]).race)
	run("the same save several times at once", (*suite[DB]).twice)
	run("a record that already had saves starts at its own number", (*suite[DB]).later)
}

type suite[DB any] struct {
	Harness[DB]
	t       *testing.T
	ctx     context.Context
	service versions.Service[DB]
	user    string
}

func (s *suite[DB]) save(r versions.Record, base int, document string) versions.Version {
	s.t.Helper()
	var v versions.Version
	err := s.InTx(s.ctx, func(db DB) (err error) {
		v, _, err = s.service.Save(s.ctx, db, versions.Save{Record: r, Base: base, Document: []byte(document), Author: versions.Author{UserID: s.user}})
		return err
	})
	if err != nil {
		s.t.Fatalf("Save after %d: %v", base, err)
	}
	return v
}

func (s *suite[DB]) get(r versions.Record, number int) *versions.Version {
	s.t.Helper()
	v, err := s.Store.Get(s.ctx, s.DB, r, number)
	if err != nil {
		s.t.Fatalf("Get %d: %v", number, err)
	}
	return v
}

func (s *suite[DB]) same(what string, got *versions.Version, want versions.Version) {
	s.t.Helper()
	if got == nil {
		s.t.Errorf("%s = nil, want number %d", what, want.Number)
		return
	}
	if !got.At.Equal(want.At) {
		s.t.Errorf("%s: At = %v, want %v", what, got.At, want.At)
	}
	if !bytes.Equal(got.Document, want.Document) {
		s.t.Errorf("%s: the document changed. Keep it as bytes (bytea): json and text columns don't", what)
	}
	g := *got
	g.At, g.Document, want.At, want.Document = time.Time{}, nil, time.Time{}, nil
	if !reflect.DeepEqual(g, want) {
		s.t.Errorf("%s = %+v, want %+v", what, g, want)
	}
}

func (s *suite[DB]) roundTrip() {
	r := s.Record(s.t)
	first := versions.Version{
		Record: r, Number: 1, Document: []byte("{\"b\": 1,  \"a\":\r\n \"\x00\xffé\", \"a\": 2}\n"), Size: 33, Hash: strings.Repeat("0f", 32),
		Author: versions.Author{UserID: s.user, ClientID: "client-1", Client: "Claude"},
		At:     time.Date(2026, 1, 2, 3, 4, 5, 678901000, time.UTC), Note: "what's \"new\": é",
	}
	first.Size = len(first.Document)
	second := versions.Version{
		Record: r, Number: 2, Document: []byte{}, Hash: strings.Repeat("a1", 32),
		Author: versions.Author{UserID: s.user}, At: first.At.Add(time.Hour), RestoredFrom: 1,
	}
	for _, v := range []versions.Version{first, second} {
		if err := s.Store.Insert(s.ctx, s.DB, v); err != nil {
			s.t.Fatalf("Insert %d: %v", v.Number, err)
		}
	}
	s.same("Get 1", s.get(r, 1), first)
	s.same("Get 2", s.get(r, 2), second)
	newest, err := s.Store.Newest(s.ctx, s.DB, r)
	if err != nil {
		s.t.Fatalf("Newest: %v", err)
	}
	s.same("Newest", newest, second)
}

func (s *suite[DB]) empty() {
	r := s.Record(s.t)
	if v, err := s.Store.Newest(s.ctx, s.DB, r); v != nil || err != nil {
		s.t.Errorf("Newest = %v, %v, want nil, nil", v, err)
	}
	if v := s.get(r, 1); v != nil {
		s.t.Errorf("Get = %v, want nil", v)
	}
	if l, err := s.Store.List(s.ctx, s.DB, r, 100, 10); len(l) != 0 || err != nil {
		s.t.Errorf("List = %v, %v, want none", l, err)
	}
	const huge = 1 << 40 // from a request
	if _, err := s.service.Get(s.ctx, s.DB, r, huge); !errors.Is(err, versions.ErrNotFound) {
		s.t.Errorf("Get of a number past any version = %v, want ErrNotFound", err)
	}
	if _, err := s.service.List(s.ctx, s.DB, r, huge, 0); err != nil {
		s.t.Errorf("List before a number past any version = %v", err)
	}
}

func (s *suite[DB]) taken() {
	r := s.Record(s.t)
	first := s.save(r, 0, "one")
	err := s.InTx(s.ctx, func(db DB) error {
		again := first
		again.Document, again.Size, again.Hash = []byte("other"), 5, strings.Repeat("ab", 32)
		if err := s.Store.Insert(s.ctx, db, again); !errors.Is(err, versions.ErrTaken) {
			s.t.Errorf("Insert of a taken number = %v, want ErrTaken", err)
		}
		again.Number = 2
		if err := s.Store.Insert(s.ctx, db, again); err != nil {
			return fmt.Errorf("the transaction can't be used after ErrTaken (use ON CONFLICT DO NOTHING): %w", err)
		}
		return nil
	})
	if err != nil {
		s.t.Fatal(err)
	}
	s.same("the version that was there", s.get(r, 1), first)
	if s.get(r, 2) == nil {
		s.t.Error("the save after a refused one was lost")
	}
}

func (s *suite[DB]) list() {
	r := s.Record(s.t)
	const n = 11 // past 9, so numbers kept as text show
	for i := range n {
		s.save(r, i, fmt.Sprintf("text %d", i+1))
	}
	numbers := func(before, limit int) (out []int) {
		s.t.Helper()
		l, err := s.Store.List(s.ctx, s.DB, r, before, limit)
		if err != nil {
			s.t.Fatalf("List: %v", err)
		}
		for _, v := range l {
			out = append(out, v.Number)
			if v.Document != nil {
				s.t.Errorf("List answers the document of %d", v.Number)
			}
			if want := len(fmt.Sprintf("text %d", v.Number)); v.Size != want {
				s.t.Errorf("List: Size of %d = %d, want %d", v.Number, v.Size, want)
			}
		}
		return out
	}
	for _, c := range []struct {
		before, limit int
		want          []int
	}{
		{1<<31 - 1, 3, []int{11, 10, 9}},
		{9, 3, []int{8, 7, 6}},
		{3, 100, []int{2, 1}},
		{1, 3, nil},
	} {
		if got := numbers(c.before, c.limit); !reflect.DeepEqual(got, c.want) {
			s.t.Errorf("List before %d, at most %d = %v, want %v", c.before, c.limit, got, c.want)
		}
	}
}

func (s *suite[DB]) apart() {
	a, b := s.Record(s.t), s.Record(s.t)
	s.save(a, 0, "a1")
	s.save(a, 1, "a2")
	b1 := s.save(b, 0, "b1")
	if v, err := s.Store.Newest(s.ctx, s.DB, b); err != nil || v == nil || v.Number != 1 {
		s.t.Errorf("Newest of the second record = %v, %v, want its own 1", v, err)
	}
	s.same("the second record's 1", s.get(b, 1), b1)
	if s.get(b, 2) != nil {
		s.t.Error("Get finds the other record's version")
	}
	if l, err := s.Store.List(s.ctx, s.DB, b, 100, 10); err != nil || len(l) != 1 {
		s.t.Errorf("List of the second record = %d versions, %v, want 1", len(l), err)
	}
}

func (s *suite[DB]) rollback() {
	r := s.Record(s.t)
	stop := errors.New("the product's own write failed")
	err := s.InTx(s.ctx, func(db DB) error {
		if _, _, err := s.service.Save(s.ctx, db, versions.Save{Record: r, Document: []byte("x"), Author: versions.Author{UserID: s.user}}); err != nil {
			return err
		}
		return stop
	})
	if !errors.Is(err, stop) {
		s.t.Fatalf("InTx = %v, want fn's error", err)
	}
	if s.get(r, 1) != nil {
		s.t.Error("the version is there after a rollback: every method must run on the db it gets")
	}
}

func (s *suite[DB]) stale() {
	r := s.Record(s.t)
	who := versions.Author{UserID: s.user}
	s.save(r, 0, "one")
	s.save(r, 1, "two")
	var conflict *versions.Conflict
	if _, _, err := s.service.Save(s.ctx, s.DB, versions.Save{Record: r, Base: 1, Document: []byte("late"), Author: who}); !errors.As(err, &conflict) || conflict.Newest != 2 {
		s.t.Errorf("a save from 1 when 2 is the newest = %v, want a Conflict with 2", err)
	}
	v, saved, err := s.service.Restore(s.ctx, s.DB, versions.Restore{Record: r, Number: 1, Base: 2, Author: who})
	if err != nil || !saved || v.Number != 3 || v.RestoredFrom != 1 || string(v.Document) != "one" {
		s.t.Errorf("Restore of 1 = %+v, %v, %v, want number 3 with its document", v, saved, err)
	}
	if got, err := s.service.Check(s.ctx, s.DB, r, v.Ref()); err != nil || got.Number != 3 {
		s.t.Errorf("Check of the restored version = %v, %v", got.Number, err)
	}
}

// race: with a rule that only reads the newest number first, two saves land or the second is an
// error of the database.
func (s *suite[DB]) race() {
	r := s.Record(s.t)
	for base := range 5 {
		const n = 4
		errs := make([]error, n)
		var wg sync.WaitGroup
		for i := range n {
			wg.Go(func() {
				errs[i] = s.InTx(s.ctx, func(db DB) error {
					_, _, err := s.service.Save(s.ctx, db, versions.Save{
						Record: r, Base: base, Document: fmt.Appendf(nil, "save %d of %d", i, base), Author: versions.Author{UserID: s.user}})
					return err
				})
			})
		}
		wg.Wait()
		landed := 0
		for _, err := range errs {
			var conflict *versions.Conflict
			switch {
			case err == nil:
				landed++
			case !errors.As(err, &conflict):
				s.t.Fatalf("a save beside others = %v, want a Conflict", err)
			case conflict.Newest != base+1:
				s.t.Errorf("Conflict.Newest = %d, want %d", conflict.Newest, base+1)
			}
		}
		if landed != 1 {
			s.t.Fatalf("%d of %d saves from version %d landed, want 1", landed, n, base)
		}
	}
}

// twice: a double press. One save keeps the version, and the others answer that same one.
func (s *suite[DB]) twice() {
	r := s.Record(s.t)
	for base := range 5 {
		const n = 4
		errs, saves, got := make([]error, n), make([]bool, n), make([]versions.Version, n)
		var wg sync.WaitGroup
		for i := range n {
			wg.Go(func() {
				errs[i] = s.InTx(s.ctx, func(db DB) (err error) {
					got[i], saves[i], err = s.service.Save(s.ctx, db, versions.Save{
						Record: r, Base: base, Document: fmt.Appendf(nil, "text %d", base), Author: versions.Author{UserID: s.user}})
					return err
				})
			})
		}
		wg.Wait()
		landed := 0
		for i, err := range errs {
			if err != nil || got[i].Number != base+1 {
				s.t.Fatalf("the same save beside itself = number %d, %v, want %d and no error", got[i].Number, err, base+1)
			}
			if saves[i] {
				landed++
			}
		}
		if landed != 1 {
			s.t.Fatalf("%d of %d saves of one text from version %d kept a version, want 1", landed, n, base)
		}
	}
}

func (s *suite[DB]) later() {
	r := s.Record(s.t)
	seed := versions.Version{Record: r, Number: 7, Document: []byte("kept"), Size: 4, Hash: strings.Repeat("cd", 32),
		Author: versions.Author{UserID: s.user}, At: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)}
	if err := s.Store.Insert(s.ctx, s.DB, seed); err != nil {
		s.t.Fatalf("Insert of 7 as the first: %v", err)
	}
	if v := s.save(r, 7, "next"); v.Number != 8 {
		s.t.Errorf("the save after 7 has number %d", v.Number)
	}
}
