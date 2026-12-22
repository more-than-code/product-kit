package approvaltest

import (
	"bytes"
	"cmp"
	"context"
	"slices"
	"sync"
	"time"

	"github.com/more-than-code/product-kit/server/approval"
)

// MemStore is an approval.Store in memory, safe for concurrent use. Its transaction is a *MemTx,
// which only holds markers.
type MemStore struct {
	// Err, when set, is returned by every method.
	Err error

	deciding sync.Mutex // the row lock, for every change at once
	mu       sync.Mutex
	changes  []approval.Change
	markers  map[string]bool
}

// MemTx is MemStore's transaction.
type MemTx struct{ markers []string }

// Write adds a marker, which is saved when the transaction commits.
func (tx *MemTx) Write(marker string) { tx.markers = append(tx.markers, marker) }

// Has reports whether marker was committed.
func (s *MemStore) Has(marker string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.markers[marker]
}

// Hold stores c, as approval.Store says.
func (s *MemStore) Hold(_ context.Context, c approval.Change, now time.Time, maxOpen int) (approval.Change, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Err != nil {
		return approval.Change{}, s.Err
	}
	open := 0
	for _, old := range s.changes {
		if old.UserID != c.UserID || old.State(now) != approval.Pending {
			continue
		}
		if old.Requester.ClientID == c.Requester.ClientID && old.Tool == c.Tool && bytes.Equal(old.ArgsHash, c.ArgsHash) {
			return clone(old), nil
		}
		open++
	}
	if open >= maxOpen {
		return approval.Change{}, approval.ErrTooMany
	}
	s.changes = append(s.changes, clone(c))
	return clone(c), nil
}

// Get returns the user's change, or nil.
func (s *MemStore) Get(_ context.Context, userID, id string) (*approval.Change, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Err != nil {
		return nil, s.Err
	}
	if i := s.index(userID, id); i >= 0 {
		c := clone(s.changes[i])
		return &c, nil
	}
	return nil, nil
}

// List returns the user's changes, newest first.
func (s *MemStore) List(_ context.Context, userID string, limit int) ([]approval.Change, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Err != nil {
		return nil, s.Err
	}
	var out []approval.Change
	for _, c := range s.changes {
		if c.UserID == userID {
			out = append(out, clone(c))
		}
	}
	slices.SortFunc(out, func(a, b approval.Change) int {
		return cmp.Or(b.CreatedAt.Compare(a.CreatedAt), cmp.Compare(a.ID, b.ID))
	})
	return out[:min(limit, len(out))], nil
}

// Decide decides the user's change, as approval.Store says.
func (s *MemStore) Decide(ctx context.Context, userID, id string,
	fn func(context.Context, *MemTx, approval.Change) (approval.Decision, error)) (approval.Change, error) {
	s.deciding.Lock()
	defer s.deciding.Unlock()
	c, err := s.Get(ctx, userID, id)
	if err != nil {
		return approval.Change{}, err
	}
	if c == nil {
		return approval.Change{}, approval.ErrNotFound
	}
	tx := &MemTx{}
	d, err := fn(ctx, tx, *c)
	if err != nil {
		return approval.Change{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !d.Undo {
		if s.markers == nil {
			s.markers = map[string]bool{}
		}
		for _, m := range tx.markers {
			s.markers[m] = true
		}
	}
	row := &s.changes[s.index(userID, id)]
	row.Status, row.Result, row.DecidedAt = d.Status, slices.Clone(d.Result), d.At
	return clone(*row), nil
}

func (s *MemStore) index(userID, id string) int {
	return slices.IndexFunc(s.changes, func(c approval.Change) bool { return c.UserID == userID && c.ID == id })
}

func clone(c approval.Change) approval.Change {
	c.Args, c.ArgsHash, c.Result = slices.Clone(c.Args), slices.Clone(c.ArgsHash), slices.Clone(c.Result)
	return c
}
