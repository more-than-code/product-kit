package feedbacktest_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/more-than-code/product-kit/server/feedback"
	"github.com/more-than-code/product-kit/server/feedback/feedbacktest"
	"github.com/more-than-code/product-kit/server/pgdb/pgtest"
	"github.com/more-than-code/product-kit/server/token"
)

func newUser(*testing.T) string { return token.New("usr_") }

func TestMemStore(t *testing.T) {
	h := feedbacktest.Harness[*feedbacktest.MemTx]{
		New:    func(*testing.T) feedback.Store[*feedbacktest.MemTx] { return &feedbacktest.MemStore{} },
		UserID: newUser,
	}
	feedbacktest.Run(t, h)
	feedbacktest.RunFollowUps(t, h)
}

// TestPostgresStore runs the suite against the pgx store the README shows, in the transaction
// pooler's mode.
func TestPostgresStore(t *testing.T) {
	pool := pgtest.Schema(t, pgtest.Config(t, "KIT_TEST_DATABASE_URL", nil))
	if _, err := pool.Exec(t.Context(), schema); err != nil {
		t.Fatal(err)
	}
	h := feedbacktest.Harness[pgx.Tx]{
		New: func(t *testing.T) feedback.Store[pgx.Tx] {
			if _, err := pool.Exec(t.Context(), `DELETE FROM reports`); err != nil {
				t.Fatal(err)
			}
			return &pgStore{pool}
		},
		UserID: newUser,
	}
	feedbacktest.Run(t, h)
	feedbacktest.RunFollowUps(t, h)

	// What no suite can check for a product: the words are gone from its tables.
	if _, err := pool.Exec(t.Context(), `DELETE FROM reports`); err != nil {
		t.Fatal(err)
	}
	const user, report = "usr_erase", "4b0d2c6e-8f1a-4e3b-9c5d-1a2b3c4d5e01"
	s := &pgStore{pool}
	err := s.Locked(t.Context(), user, func(ctx context.Context, tx pgx.Tx) error {
		r := feedback.Report{ID: report, Draft: feedback.Draft{Kind: "defect", Title: "marker", Details: "marker"}, Client: "web", Route: "/marker"}
		_, err := s.Save(ctx, tx, feedback.Row{UserID: user, Report: r, Source: "test", ItemID: "DEF-1", CreatedAt: time.Now()})
		return errors.Join(err, s.SaveAddition(ctx, tx, feedback.AdditionRow{
			UserID: user, Addition: feedback.Addition{ID: report, ReportID: report, Note: "marker"}, CreatedAt: time.Now(),
		}), s.Erase(ctx, tx, user, report))
	})
	if err != nil {
		t.Fatal(err)
	}
	var reports, additions string
	if err := pool.QueryRow(t.Context(), `SELECT (SELECT string_agg(r::text, '') FROM reports r), (SELECT string_agg(a::text, '') FROM report_additions a)`).
		Scan(&reports, &additions); err != nil || strings.Contains(reports+additions, "marker") {
		t.Errorf("after Erase: %s %s, %v", reports, additions, err)
	}
}

const schema = `
CREATE TABLE reports (
  id          bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  user_id     text        NOT NULL,
  report_id   text        NOT NULL,
  kind        text        NOT NULL CHECK (kind IN ('defect', 'requirement')),
  title       text        NOT NULL,
  details     text        NOT NULL,
  client      text        NOT NULL CHECK (client IN ('web', 'ios', 'android', 'mcp')),
  route       text        NOT NULL,
  app_version text        NOT NULL,
  source      text        NOT NULL,
  reference   text        NOT NULL,
  item_id     text,       -- NULL for a report that joined another item
  created_at  timestamptz NOT NULL,
  deleted     boolean     NOT NULL DEFAULT false,
  UNIQUE (user_id, report_id),
  UNIQUE (user_id, item_id)
);
CREATE INDEX reports_created ON reports (created_at);
CREATE INDEX reports_reference ON reports (reference);
CREATE TABLE report_additions (
  user_id     text        NOT NULL,
  report_id   text        NOT NULL,
  addition_id text        NOT NULL,
  note        text        NOT NULL,
  pictures    integer     NOT NULL,
  created_at  timestamptz NOT NULL,
  PRIMARY KEY (user_id, report_id, addition_id),
  FOREIGN KEY (user_id, report_id) REFERENCES reports (user_id, report_id) ON DELETE CASCADE
);`

type pgStore struct{ pool *pgxpool.Pool }

func (s *pgStore) Locked(ctx context.Context, userID string, fn func(context.Context, pgx.Tx) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.WithoutCancel(ctx)) // nothing after Commit; runs on a panic too
	// A product with a users table can lock the user's row instead, if no other route writes it.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('reports:' || $1, 0))`, userID); err != nil {
		return err
	}
	if err := fn(ctx, tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *pgStore) Filed(ctx context.Context, tx pgx.Tx, userID, reportID string) (saved feedback.Saved, ok bool, err error) {
	err = tx.QueryRow(ctx, `SELECT id::text, coalesce(item_id, ''), created_at, deleted FROM reports WHERE user_id = $1 AND report_id = $2`,
		userID, reportID).Scan(&saved.ID, &saved.ItemID, &saved.CreatedAt, &saved.Deleted)
	if errors.Is(err, pgx.ErrNoRows) {
		return saved, false, nil
	}
	return saved, err == nil, err
}

func (s *pgStore) Sent(ctx context.Context, tx pgx.Tx, userID string, since time.Time) (user, all int, err error) {
	err = tx.QueryRow(ctx, `SELECT count(*) FILTER (WHERE user_id = $1), count(*) FROM reports WHERE created_at >= $2`,
		userID, since).Scan(&user, &all)
	return user, all, err
}

func (s *pgStore) Save(ctx context.Context, tx pgx.Tx, r feedback.Row) (feedback.Saved, error) {
	saved := feedback.Saved{ItemID: r.ItemID}
	err := tx.QueryRow(ctx, `INSERT INTO reports (user_id, report_id, kind, title, details, client, route, app_version, source, reference, item_id, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, NULLIF($11, ''), $12) ON CONFLICT (user_id, item_id) DO NOTHING RETURNING id::text, created_at`,
		r.UserID, r.Report.ID, r.Report.Kind, r.Report.Title, r.Report.Details, r.Report.Client, r.Report.Route, r.Report.AppVersion,
		r.Source, r.Reference, r.ItemID, r.CreatedAt).Scan(&saved.ID, &saved.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) { // sent again
		err = tx.QueryRow(ctx, `SELECT id::text, created_at FROM reports WHERE user_id = $1 AND item_id = $2`,
			r.UserID, r.ItemID).Scan(&saved.ID, &saved.CreatedAt)
	}
	return saved, err
}

func (s *pgStore) Added(ctx context.Context, tx pgx.Tx, userID, reportID, additionID string) (at time.Time, ok bool, err error) {
	err = tx.QueryRow(ctx, `SELECT created_at FROM report_additions WHERE user_id = $1 AND report_id = $2 AND addition_id = $3`,
		userID, reportID, additionID).Scan(&at)
	if errors.Is(err, pgx.ErrNoRows) {
		return at, false, nil
	}
	return at, err == nil, err
}

func (s *pgStore) CountAdded(ctx context.Context, tx pgx.Tx, userID, reportID string, since time.Time) (report, user int, err error) {
	err = tx.QueryRow(ctx, `SELECT count(*) FILTER (WHERE report_id = $2), count(*) FILTER (WHERE created_at >= $3)
		FROM report_additions WHERE user_id = $1`, userID, reportID, since).Scan(&report, &user)
	return report, user, err
}

func (s *pgStore) SaveAddition(ctx context.Context, tx pgx.Tx, a feedback.AdditionRow) error {
	_, err := tx.Exec(ctx, `INSERT INTO report_additions (user_id, report_id, addition_id, note, pictures, created_at)
		VALUES ($1, $2, $3, $4, $5, $6)`, a.UserID, a.ReportID, a.ID, a.Note, a.Pictures, a.CreatedAt)
	return err
}

func (s *pgStore) Erase(ctx context.Context, tx pgx.Tx, userID, reportID string) error {
	if _, err := tx.Exec(ctx, `UPDATE reports SET deleted = true, title = '', details = '', route = '' WHERE user_id = $1 AND report_id = $2`,
		userID, reportID); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `UPDATE report_additions SET note = '' WHERE user_id = $1 AND report_id = $2`, userID, reportID)
	return err
}
