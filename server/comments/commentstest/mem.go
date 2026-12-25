package commentstest

import (
	"cmp"
	"context"
	"slices"
	"sync"

	"github.com/more-than-code/product-kit/server/comments"
)

// Mem is a database in memory for tests, safe for concurrent use: the zero value is ready, and is
// the DB of a comments.Service whose Store is MemStore{}. InTx is its transaction.
type Mem struct {
	mu      sync.Mutex
	inTx    bool // a transaction's own copy, which only its function uses
	threads []comments.Thread
}

// InTx runs fn in a transaction: what it did through the *Mem it gets is kept when it returns nil
// and dropped otherwise. One runs at a time, and fn uses only the *Mem it gets.
func (m *Mem) InTx(_ context.Context, fn func(*Mem) error) error {
	defer m.lock()()
	tx := &Mem{inTx: true}
	for _, t := range m.threads {
		tx.threads = append(tx.threads, clone(t))
	}
	if err := fn(tx); err != nil {
		return err
	}
	m.threads = tx.threads
	return nil
}

func (m *Mem) lock() (unlock func()) {
	if m.inTx {
		return func() {}
	}
	m.mu.Lock()
	return m.mu.Unlock
}

func (m *Mem) thread(id string) *comments.Thread {
	i := slices.IndexFunc(m.threads, func(t comments.Thread) bool { return t.ID == id })
	if i < 0 {
		return nil
	}
	return &m.threads[i]
}

// MemStore is the comments.Store over a *Mem.
type MemStore struct{}

// Insert stores t, or returns ErrRecordFull.
func (MemStore) Insert(_ context.Context, m *Mem, t comments.Thread, maxOpen int) error {
	defer m.lock()()
	open := 0
	for _, old := range m.threads {
		if old.Record == t.Record && old.Closed == nil {
			open++
		}
	}
	if open >= maxOpen {
		return comments.ErrRecordFull
	}
	m.threads = append(m.threads, clone(t))
	return nil
}

// Get is the record's thread, or nil.
func (MemStore) Get(_ context.Context, m *Mem, r comments.Record, id string) (*comments.Thread, error) {
	defer m.lock()()
	t := m.thread(id)
	if t == nil || t.Record != r {
		return nil, nil
	}
	c := clone(*t)
	return &c, nil
}

// List is a page of the record's threads.
func (MemStore) List(_ context.Context, m *Mem, r comments.Record, audiences []string, closed bool, before string, limit int) ([]comments.Thread, error) {
	defer m.lock()()
	newestFirst := func(a, b comments.Thread) int {
		return cmp.Or(b.Comments[0].At.Compare(a.Comments[0].At), cmp.Compare(b.ID, a.ID))
	}
	last := m.thread(before)
	if before != "" && last == nil {
		return nil, nil
	}
	var out []comments.Thread
	for _, t := range m.threads {
		if t.Record == r && (t.Closed != nil) == closed && slices.Contains(audiences, t.Audience) &&
			(last == nil || newestFirst(t, *last) > 0) {
			out = append(out, clone(t))
		}
	}
	slices.SortFunc(out, newestFirst)
	return out[:min(limit, len(out))], nil
}

// Add stores c, or returns ErrClosed or ErrFull.
func (MemStore) Add(_ context.Context, m *Mem, threadID string, c comments.Comment, maxComments int) error {
	defer m.lock()()
	t := m.thread(threadID)
	switch {
	case t == nil:
		return comments.ErrNotFound
	case t.Closed != nil:
		return comments.ErrClosed
	case len(t.Comments) >= maxComments:
		return comments.ErrFull
	}
	t.Comments = append(t.Comments, c)
	slices.SortFunc(t.Comments, func(a, b comments.Comment) int { return cmp.Or(a.At.Compare(b.At), cmp.Compare(a.ID, b.ID)) })
	return nil
}

// SetClosed closes or opens the thread.
func (MemStore) SetClosed(_ context.Context, m *Mem, threadID string, closed *comments.Closed) (bool, error) {
	defer m.lock()()
	t := m.thread(threadID)
	if t == nil || (t.Closed == nil) == (closed == nil) {
		return false, nil
	}
	t.Closed = closed
	*t = clone(*t)
	return true, nil
}

// Erase empties one comment.
func (MemStore) Erase(_ context.Context, m *Mem, threadID, commentID string) error {
	defer m.lock()()
	if t := m.thread(threadID); t != nil {
		erase(t, func(c comments.Comment) bool { return c.ID == commentID })
	}
	return nil
}

// EraseUser empties every comment of the person.
func (MemStore) EraseUser(_ context.Context, m *Mem, userID string) error {
	defer m.lock()()
	for i := range m.threads {
		erase(&m.threads[i], func(c comments.Comment) bool { return c.Author.UserID == userID })
	}
	return nil
}

func erase(t *comments.Thread, which func(comments.Comment) bool) {
	for i := range t.Comments {
		if which(t.Comments[i]) {
			t.Comments[i].Text, t.Comments[i].Deleted = "", true
		}
	}
}

// OpenCounts counts the open threads of each record.
func (MemStore) OpenCounts(_ context.Context, m *Mem, kind string, ids, audiences []string) (map[string]int, error) {
	defer m.lock()()
	out := map[string]int{}
	for _, t := range m.threads {
		if t.Record.Kind == kind && t.Closed == nil && slices.Contains(ids, t.Record.ID) && slices.Contains(audiences, t.Audience) {
			out[t.Record.ID]++
		}
	}
	return out, nil
}

func clone(t comments.Thread) comments.Thread {
	t.Comments = slices.Clone(t.Comments)
	if t.Closed != nil {
		closed := *t.Closed
		t.Closed = &closed
	}
	return t
}
