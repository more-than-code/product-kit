// Package commentstest has Run, the contract every product's comments.Store must pass, and Mem, a
// database in memory for a product's own tests. Import it from tests only.
package commentstest

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/comments"
	"github.com/more-than-code/product-kit/server/token"
)

// Harness is how the suite reaches the product's store. Its database is one for tests, with the
// product's real migrations.
type Harness[DB any] struct {
	Store comments.Store[DB]
	// DB is the product's pool: queries on it are outside any transaction.
	DB DB
	// InTx runs fn in a transaction as the product does, committed when fn returns nil and rolled
	// back otherwise, and returns fn's error.
	InTx func(ctx context.Context, fn func(DB) error) error
	// Record is a record without comments, a different one of the same kind on each call.
	Record func(t *testing.T) comments.Record
	// UserID is the id of a person who may comment, a different one on each call.
	UserID func(t *testing.T) string
	// Audiences are two of the product's labels. Leave it empty where the product has none.
	Audiences []string
}

// Run checks the store's rules.
func Run[DB any](t *testing.T, h Harness[DB]) {
	if len(h.Audiences) != 0 && len(h.Audiences) != 2 {
		t.Fatal("commentstest: Harness.Audiences has two labels or none")
	}
	run := func(name string, f func(*suite[DB])) {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()
			s := &suite[DB]{Harness: h, t: t, ctx: ctx, user: h.UserID(t), at: time.Date(2026, 1, 2, 3, 4, 5, 678901000, time.UTC)}
			s.label, s.all = comments.Everyone, []string{comments.Everyone}
			if len(h.Audiences) == 2 {
				s.label, s.all = h.Audiences[0], h.Audiences
			}
			f(s)
		})
	}
	run("a thread reads back as it was stored", (*suite[DB]).roundTrip)
	run("a record without comments", (*suite[DB]).empty)
	run("records do not mix", (*suite[DB]).apart)
	run("the list", (*suite[DB]).list)
	run("audiences do not mix", (*suite[DB]).audiences)
	run("answers and their limits", (*suite[DB]).answers)
	run("closing and opening", (*suite[DB]).closing)
	run("the limit of open threads", (*suite[DB]).recordFull)
	run("erased comments keep their place", (*suite[DB]).erase)
	run("a rolled back thread leaves nothing", (*suite[DB]).rollback)
	run("several people close and answer at once", (*suite[DB]).race)
}

type suite[DB any] struct {
	Harness[DB]
	t     *testing.T
	ctx   context.Context
	user  string
	label string   // the audience of a thread where the test does not care
	all   []string // every audience the suite uses
	at    time.Time
}

// comment is a new comment, a second after the one before.
func (s *suite[DB]) comment(text string) comments.Comment {
	s.at = s.at.Add(time.Second)
	return comments.Comment{ID: token.New("cmt_"), Author: comments.Author{UserID: s.user}, At: s.at, Text: text}
}

func (s *suite[DB]) thread(r comments.Record) comments.Thread {
	return comments.Thread{ID: token.New("thr_"), Record: r, Audience: s.label, Comments: []comments.Comment{s.comment("first")}}
}

func (s *suite[DB]) ok(what string, err error) {
	s.t.Helper()
	if err != nil {
		s.t.Fatalf("%s: %v", what, err)
	}
}

func (s *suite[DB]) insert(t comments.Thread) comments.Thread {
	s.t.Helper()
	s.ok("Insert", s.Store.Insert(s.ctx, s.DB, t, comments.MaxOpen))
	return t
}

func (s *suite[DB]) get(t comments.Thread) *comments.Thread {
	s.t.Helper()
	got, err := s.Store.Get(s.ctx, s.DB, t.Record, t.ID)
	s.ok("Get", err)
	return got
}

func (s *suite[DB]) same(what string, got *comments.Thread, want comments.Thread) {
	s.t.Helper()
	if got == nil {
		s.t.Errorf("%s = nil, want the thread", what)
		return
	}
	if g, w := utc(*got), utc(want); !reflect.DeepEqual(g, w) {
		s.t.Errorf("%s =\n%+v, want\n%+v", what, g, w)
	}
}

// utc is t with its times in UTC and its Closed by value, to compare and to print.
func utc(t comments.Thread) any {
	list := make([]comments.Comment, len(t.Comments))
	for i, c := range t.Comments {
		c.At = c.At.UTC()
		list[i] = c
	}
	var closed comments.Closed
	if t.Closed != nil {
		closed = comments.Closed{By: t.Closed.By, At: t.Closed.At.UTC()}
	}
	was := t.Closed != nil
	t.Closed, t.Comments = nil, nil
	return struct {
		Thread    comments.Thread
		WasClosed bool
		Closed    comments.Closed
		Comments  []comments.Comment
	}{t, was, closed, list}
}

func (s *suite[DB]) list1(r comments.Record, audiences []string, closed bool, before string, limit int) (ids []string) {
	s.t.Helper()
	found, err := s.Store.List(s.ctx, s.DB, r, audiences, closed, before, limit)
	s.ok("List", err)
	for _, t := range found {
		ids = append(ids, t.ID)
	}
	return ids
}

func (s *suite[DB]) roundTrip() {
	t := s.thread(s.Record(s.t))
	t.Anchor, t.Version, t.Quote = "scenes/2/\"opening\"", 7, "Kia ora,\n\t'é' 你好"
	t.Comments[0].Text = "Two lines:\n<b>é</b> 你好 \\ '; --"
	t.Comments[0].Author = comments.Author{UserID: s.user, ClientID: "client-1", Client: "Claude"}
	s.insert(t)
	s.same("Get", s.get(t), t)
	found, err := s.Store.List(s.ctx, s.DB, t.Record, s.all, false, "", 10)
	s.ok("List", err)
	if len(found) != 1 {
		s.t.Fatalf("List = %d threads, want 1", len(found))
	}
	s.same("List", &found[0], t)

	plain := s.insert(s.thread(t.Record)) // the whole record, no version, no quote, a person
	s.same("Get of a plain thread", s.get(plain), plain)
}

func (s *suite[DB]) empty() {
	r := s.Record(s.t)
	if t, err := s.Store.Get(s.ctx, s.DB, r, token.New("thr_")); t != nil || err != nil {
		s.t.Errorf("Get = %v, %v, want nil, nil", t, err)
	}
	if ids := s.list1(r, s.all, false, "", 10); len(ids) != 0 {
		s.t.Errorf("List = %v, want none", ids)
	}
	if ids := s.list1(r, s.all, false, token.New("thr_"), 10); len(ids) != 0 {
		s.t.Errorf("List before a thread that is not there = %v, want none", ids)
	}
	counts, err := s.Store.OpenCounts(s.ctx, s.DB, r.Kind, []string{r.ID}, s.all)
	if err != nil || counts[r.ID] != 0 {
		s.t.Errorf("OpenCounts = %v, %v, want 0", counts, err)
	}
}

func (s *suite[DB]) apart() {
	a, b := s.Record(s.t), s.Record(s.t)
	first, second := s.insert(s.thread(a)), s.insert(s.thread(b))
	s.insert(s.thread(b))
	first.Record = b
	if s.get(first) != nil {
		s.t.Error("Get finds a thread of another record")
	}
	if ids := s.list1(a, s.all, false, "", 10); len(ids) != 1 || ids[0] != first.ID {
		s.t.Errorf("List of the first record = %v, want its own thread", ids)
	}
	counts, err := s.Store.OpenCounts(s.ctx, s.DB, a.Kind, []string{a.ID, b.ID}, s.all)
	if err != nil || counts[a.ID] != 1 || counts[b.ID] != 2 {
		s.t.Errorf("OpenCounts = %v, %v, want 1 and 2", counts, err)
	}
	if counts, err := s.Store.OpenCounts(s.ctx, s.DB, a.Kind, []string{a.ID}, s.all); err != nil || len(counts) > 1 {
		s.t.Errorf("OpenCounts of one record = %v, %v", counts, err)
	}
	if got := s.get(second); got == nil || len(got.Comments) != 1 {
		s.t.Errorf("the second record's thread = %+v", got)
	}
}

func (s *suite[DB]) list() {
	r := s.Record(s.t)
	var newest []string // the last started first
	for i := range 6 {
		t := s.thread(r)
		switch i { // two at the same moment, whose ids Postgres orders by its collation: a before B, or after
		case 2:
			t.ID = token.New("thr_a")
		case 3:
			t.ID = token.New("thr_B")
			s.at = s.at.Add(-time.Second)
			t.Comments[0].At = s.at
		}
		s.insert(t)
		newest = append([]string{t.ID}, newest...)
	}
	// An answer does not move a thread.
	s.ok("Add", s.Store.Add(s.ctx, s.DB, newest[5], s.comment("late"), comments.MaxComments))
	got := s.list1(r, s.all, false, "", 100)
	// The two that started together come in the store's own order, and every page keeps to it.
	if len(got) == len(newest) && got[2] == newest[3] {
		newest[2], newest[3] = newest[3], newest[2]
	}
	if !reflect.DeepEqual(got, newest) {
		s.t.Errorf("List = %v, want %v", got, newest)
	}
	var paged []string
	before := ""
	for range 6 {
		page := s.list1(r, s.all, false, before, 1)
		if len(page) != 1 {
			s.t.Fatalf("List of 1 before %q = %v", before, page)
		}
		paged, before = append(paged, page...), page[0]
	}
	if !reflect.DeepEqual(paged, newest) {
		s.t.Errorf("List in pages of 1 = %v, want %v", paged, newest)
	}
	if rest := s.list1(r, s.all, false, before, 10); len(rest) != 0 {
		s.t.Errorf("List before the last = %v, want none", rest)
	}
	// The thread a page ended with was closed before the next page was read.
	if _, err := s.Store.SetClosed(s.ctx, s.DB, newest[1], &comments.Closed{By: comments.Author{UserID: s.user}, At: s.at}); err != nil {
		s.t.Fatal(err)
	}
	if got := s.list1(r, s.all, false, newest[1], 1); !reflect.DeepEqual(got, newest[2:3]) {
		s.t.Errorf("List before a thread closed since = %v, want %v", got, newest[2:3])
	}
}

func (s *suite[DB]) audiences() {
	if len(s.Audiences) == 0 {
		return // the product has none: every thread is Everyone's
	}
	r := s.Record(s.t)
	one, two := s.thread(r), s.thread(r)
	two.Audience = s.Audiences[1]
	s.insert(one)
	s.insert(two)
	for i, want := range []string{one.ID, two.ID} {
		only := s.Audiences[i : i+1]
		if got := s.list1(r, only, false, "", 10); !reflect.DeepEqual(got, []string{want}) {
			s.t.Errorf("List for %v = %v, want %v", only, got, want)
		}
		counts, err := s.Store.OpenCounts(s.ctx, s.DB, r.Kind, []string{r.ID}, only)
		if err != nil || counts[r.ID] != 1 {
			s.t.Errorf("OpenCounts for %v = %v, %v, want 1", only, counts, err)
		}
	}
}

func (s *suite[DB]) answers() {
	t := s.insert(s.thread(s.Record(s.t)))
	for i := range 3 {
		c := s.comment(fmt.Sprintf("answer %d", i))
		s.ok("Add", s.Store.Add(s.ctx, s.DB, t.ID, c, 4))
		t.Comments = append(t.Comments, c)
	}
	s.same("after three answers", s.get(t), t)
	err := s.InTx(s.ctx, func(db DB) error {
		if err := s.Store.Add(s.ctx, db, t.ID, s.comment("too many"), 4); !errors.Is(err, comments.ErrFull) {
			s.t.Errorf("Add to a full thread = %v, want ErrFull", err)
		}
		_, err := s.Store.Get(s.ctx, db, t.Record, t.ID)
		return err
	})
	s.ok("the transaction after ErrFull", err)
	s.same("after a refused answer", s.get(t), t)
}

func (s *suite[DB]) closing() {
	t := s.insert(s.thread(s.Record(s.t)))
	set := func(to *comments.Closed, want bool) {
		s.t.Helper()
		changed, err := s.Store.SetClosed(s.ctx, s.DB, t.ID, to)
		if err != nil || changed != want {
			s.t.Errorf("SetClosed = %v, %v, want %v", changed, err, want)
		}
	}
	set(nil, false)
	closed := &comments.Closed{By: comments.Author{UserID: s.user, ClientID: "client-1", Client: "Claude"}, At: s.at.Add(time.Minute)}
	set(closed, true)
	set(&comments.Closed{By: comments.Author{UserID: s.UserID(s.t)}, At: s.at.Add(time.Hour)}, false)
	t.Closed = closed
	s.same("a closed thread, closed again by another", s.get(t), t)
	if open, done := s.list1(t.Record, s.all, false, "", 10), s.list1(t.Record, s.all, true, "", 10); len(open) != 0 || len(done) != 1 {
		s.t.Errorf("List of open and closed = %v and %v, want it under closed", open, done)
	}
	if counts, err := s.Store.OpenCounts(s.ctx, s.DB, t.Record.Kind, []string{t.Record.ID}, s.all); err != nil || counts[t.Record.ID] != 0 {
		s.t.Errorf("OpenCounts = %v, %v, want 0", counts, err)
	}
	if err := s.Store.Add(s.ctx, s.DB, t.ID, s.comment("late"), comments.MaxComments); !errors.Is(err, comments.ErrClosed) {
		s.t.Errorf("Add to a closed thread = %v, want ErrClosed", err)
	}
	set(nil, true)
	t.Closed = nil
	s.same("an opened thread", s.get(t), t)
}

func (s *suite[DB]) recordFull() {
	r := s.Record(s.t)
	first := s.insert(s.thread(r))
	s.insert(s.thread(r))
	third := s.thread(r)
	if err := s.Store.Insert(s.ctx, s.DB, third, 2); !errors.Is(err, comments.ErrRecordFull) {
		s.t.Errorf("Insert of a third open thread at a limit of 2 = %v, want ErrRecordFull", err)
	}
	if s.get(third) != nil {
		s.t.Error("the refused thread is there")
	}
	if _, err := s.Store.SetClosed(s.ctx, s.DB, first.ID, &comments.Closed{By: comments.Author{UserID: s.user}, At: s.at}); err != nil {
		s.t.Fatal(err)
	}
	s.ok("Insert once one is closed", s.Store.Insert(s.ctx, s.DB, third, 2))
}

func (s *suite[DB]) erase() {
	other := s.UserID(s.t)
	t := s.thread(s.Record(s.t))
	theirs, agents, last := s.comment("theirs"), s.comment("their agent's"), s.comment("last")
	theirs.Author = comments.Author{UserID: other}
	agents.Author = comments.Author{UserID: other, ClientID: "client-1", Client: "Claude"}
	s.insert(t)
	for _, c := range []comments.Comment{theirs, agents, last} {
		s.ok("Add", s.Store.Add(s.ctx, s.DB, t.ID, c, comments.MaxComments))
		t.Comments = append(t.Comments, c)
	}
	s.ok("Erase", s.Store.Erase(s.ctx, s.DB, t.ID, t.Comments[0].ID))
	t.Comments[0].Text, t.Comments[0].Deleted = "", true
	s.same("after Erase", s.get(t), t)
	s.ok("EraseUser", s.Store.EraseUser(s.ctx, s.DB, other))
	for i := 1; i < 3; i++ {
		t.Comments[i].Text, t.Comments[i].Deleted = "", true
	}
	s.same("after EraseUser", s.get(t), t)
}

func (s *suite[DB]) rollback() {
	t := s.thread(s.Record(s.t))
	kept := s.insert(s.thread(t.Record))
	stop := errors.New("the product's own write failed")
	err := s.InTx(s.ctx, func(db DB) error {
		if err := s.Store.Insert(s.ctx, db, t, comments.MaxOpen); err != nil {
			return err
		}
		if err := s.Store.Add(s.ctx, db, kept.ID, s.comment("x"), comments.MaxComments); err != nil {
			return err
		}
		if _, err := s.Store.SetClosed(s.ctx, db, kept.ID, &comments.Closed{By: comments.Author{UserID: s.user}, At: s.at}); err != nil {
			return err
		}
		if err := s.Store.Erase(s.ctx, db, kept.ID, kept.Comments[0].ID); err != nil {
			return err
		}
		if err := s.Store.EraseUser(s.ctx, db, s.user); err != nil {
			return err
		}
		return stop
	})
	if !errors.Is(err, stop) {
		s.t.Fatalf("InTx = %v, want fn's error", err)
	}
	if s.get(t) != nil {
		s.t.Error("the thread is there after a rollback: every method must run on the db it gets")
	}
	s.same("the other thread after a rollback", s.get(kept), kept)
}

func (s *suite[DB]) race() {
	t := s.insert(s.thread(s.Record(s.t)))
	const n = 8
	answers := make([]comments.Comment, n)
	for i := range answers {
		answers[i] = s.comment(fmt.Sprintf("answer %d", i))
	}
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i, c := range answers {
		wg.Go(func() { errs[i] = s.Store.Add(s.ctx, s.DB, t.ID, c, comments.MaxComments) })
	}
	wg.Wait()
	s.ok("answers at once", errors.Join(errs...))
	t.Comments = append(t.Comments, answers...)
	s.same("after answers at once", s.get(t), t)

	changed := make([]bool, n)
	for i := range n {
		wg.Go(func() {
			changed[i], errs[i] = s.Store.SetClosed(s.ctx, s.DB, t.ID, &comments.Closed{By: comments.Author{UserID: s.user}, At: s.at})
		})
	}
	wg.Wait()
	s.ok("closing at once", errors.Join(errs...))
	closed := 0
	for _, c := range changed {
		if c {
			closed++
		}
	}
	if closed != 1 {
		s.t.Errorf("%d of %d calls say that they closed the thread, want 1", closed, n)
	}
}
