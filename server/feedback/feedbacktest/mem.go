package feedbacktest

import (
	"context"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/more-than-code/product-kit/server/feedback"
)

// MemStore is a feedback.Store in memory, safe for concurrent use.
type MemStore struct {
	mu    sync.Mutex
	users map[string]*sync.Mutex
	rows  []memRow
	seq   int
}

type memRow struct {
	id string
	feedback.Row
}

// MemTx is MemStore's transaction: what it saved shows to others once it commits.
type MemTx struct{ added []memRow }

// Locked runs fn as feedback.Store says.
func (s *MemStore) Locked(ctx context.Context, userID string, fn func(context.Context, *MemTx) error) error {
	s.mu.Lock()
	if s.users == nil {
		s.users = map[string]*sync.Mutex{}
	}
	lock := s.users[userID]
	if lock == nil {
		lock = &sync.Mutex{}
		s.users[userID] = lock
	}
	s.mu.Unlock()
	lock.Lock()
	defer lock.Unlock()

	tx := &MemTx{}
	if err := fn(ctx, tx); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil { // as a database's commit
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rows = append(s.rows, tx.added...)
	return nil
}

// Filed finds a report as feedback.Store says.
func (s *MemStore) Filed(_ context.Context, tx *MemTx, userID, reportID string) (feedback.Saved, bool, error) {
	for _, r := range s.visible(tx) {
		if r.UserID == userID && r.Report.ID == reportID {
			return r.saved(), true, nil
		}
	}
	return feedback.Saved{}, false, nil
}

// Sent counts reports as feedback.Store says.
func (s *MemStore) Sent(_ context.Context, tx *MemTx, userID string, since time.Time) (user, all int, err error) {
	for _, r := range s.visible(tx) {
		if r.CreatedAt.Before(since) {
			continue
		}
		all++
		if r.UserID == userID {
			user++
		}
	}
	return user, all, nil
}

// Save stores r as feedback.Store says.
func (s *MemStore) Save(_ context.Context, tx *MemTx, r feedback.Row) (feedback.Saved, error) {
	for _, old := range s.visible(tx) {
		if old.UserID == r.UserID && old.ItemID == r.ItemID {
			return old.saved(), nil
		}
	}
	s.mu.Lock()
	s.seq++
	row := memRow{strconv.Itoa(s.seq), r}
	s.mu.Unlock()
	tx.added = append(tx.added, row)
	return row.saved(), nil
}

// Rows are the committed reports, oldest first.
func (s *MemStore) Rows() []feedback.Row {
	var out []feedback.Row
	for _, r := range s.visible(&MemTx{}) {
		out = append(out, r.Row)
	}
	return out
}

func (s *MemStore) visible(tx *MemTx) []memRow {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append(slices.Clone(s.rows), tx.added...)
}

func (r memRow) saved() feedback.Saved {
	return feedback.Saved{ID: r.id, ItemID: r.ItemID, CreatedAt: r.CreatedAt}
}
