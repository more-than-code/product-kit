package feedbacktest

import (
	"context"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/more-than-code/product-kit/server/feedback"
)

// MemStore is a feedback.FollowUpStore in memory, safe for concurrent use.
type MemStore struct {
	mu    sync.Mutex
	users map[string]*sync.Mutex
	rows  []memRow
	added []feedback.AdditionRow
	seq   int
}

type memRow struct {
	id      string
	deleted bool
	feedback.Row
}

// MemTx is MemStore's transaction: what it did shows to others once it commits.
type MemTx struct {
	rows   []memRow
	added  []feedback.AdditionRow
	erased [][2]string // user and report
}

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
	rows, added := s.visible(tx), s.additions(tx)
	s.mu.Lock()
	defer s.mu.Unlock()
	// Other users may have committed since: replace this user's part only.
	s.rows = append(slices.DeleteFunc(s.rows, func(r memRow) bool { return r.UserID == userID }),
		slices.DeleteFunc(rows, func(r memRow) bool { return r.UserID != userID })...)
	s.added = append(slices.DeleteFunc(s.added, func(a feedback.AdditionRow) bool { return a.UserID == userID }),
		slices.DeleteFunc(added, func(a feedback.AdditionRow) bool { return a.UserID != userID })...)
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
		if r.ItemID != "" && old.UserID == r.UserID && old.ItemID == r.ItemID {
			return old.saved(), nil
		}
	}
	s.mu.Lock()
	s.seq++
	row := memRow{id: strconv.Itoa(s.seq), Row: r}
	s.mu.Unlock()
	tx.rows = append(tx.rows, row)
	return row.saved(), nil
}

// Rows are the committed reports, oldest first for each user.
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
	rows := append(slices.Clone(s.rows), tx.rows...)
	for i, r := range rows {
		if slices.Contains(tx.erased, [2]string{r.UserID, r.Report.ID}) {
			rows[i].deleted = true
			rows[i].Report.Title, rows[i].Report.Details, rows[i].Report.Route = "", "", ""
		}
	}
	return rows
}

func (s *MemStore) additions(tx *MemTx) []feedback.AdditionRow {
	s.mu.Lock()
	defer s.mu.Unlock()
	added := append(slices.Clone(s.added), tx.added...)
	for i, a := range added {
		if slices.Contains(tx.erased, [2]string{a.UserID, a.ReportID}) {
			added[i].Note = ""
		}
	}
	return added
}

// Added finds an addition as feedback.FollowUpStore says.
func (s *MemStore) Added(_ context.Context, tx *MemTx, userID, reportID, additionID string) (time.Time, bool, error) {
	for _, a := range s.additions(tx) {
		if a.UserID == userID && a.ReportID == reportID && a.ID == additionID {
			return a.CreatedAt, true, nil
		}
	}
	return time.Time{}, false, nil
}

// CountAdded counts additions as feedback.FollowUpStore says.
func (s *MemStore) CountAdded(_ context.Context, tx *MemTx, userID, reportID string, since time.Time) (report, user int, err error) {
	for _, a := range s.additions(tx) {
		if a.UserID != userID {
			continue
		}
		if a.ReportID == reportID {
			report++
		}
		if !a.CreatedAt.Before(since) {
			user++
		}
	}
	return report, user, nil
}

// SaveAddition stores a as feedback.FollowUpStore says.
func (s *MemStore) SaveAddition(_ context.Context, tx *MemTx, a feedback.AdditionRow) error {
	tx.added = append(tx.added, a)
	return nil
}

// Erase erases a report as feedback.FollowUpStore says.
func (s *MemStore) Erase(_ context.Context, tx *MemTx, userID, reportID string) error {
	tx.erased = append(tx.erased, [2]string{userID, reportID})
	return nil
}

// Additions are the committed additions; oldest first for each user.
func (s *MemStore) Additions() []feedback.AdditionRow { return s.additions(&MemTx{}) }

func (r memRow) saved() feedback.Saved {
	return feedback.Saved{ID: r.id, ItemID: r.ItemID, CreatedAt: r.CreatedAt, Deleted: r.deleted}
}
