package approvaltest_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/more-than-code/product-kit/server/approval"
	"github.com/more-than-code/product-kit/server/approval/approvaltest"
	"github.com/more-than-code/product-kit/server/pgdb/pgtest"
	"github.com/more-than-code/product-kit/server/token"
)

func newUser(*testing.T) string { return token.New("usr_") }

func TestMemStore(t *testing.T) {
	var store *approvaltest.MemStore
	approvaltest.Run(t, approvaltest.Harness[*approvaltest.MemTx]{
		New: func(*testing.T) approval.Store[*approvaltest.MemTx] {
			store = &approvaltest.MemStore{}
			return store
		},
		Write: func(_ context.Context, tx *approvaltest.MemTx, marker string) error {
			tx.Write(marker)
			return nil
		},
		Has:    func(_ context.Context, marker string) (bool, error) { return store.Has(marker), nil },
		UserID: newUser,
	})
}

// TestPostgresStore runs the suite against the pgx store the README shows, in the transaction
// pooler's mode: it proves the savepoint and the locks on a real database.
func TestPostgresStore(t *testing.T) {
	pool := pgtest.Schema(t, pgtest.Config(t, "KIT_TEST_DATABASE_URL", nil))
	if _, err := pool.Exec(t.Context(), schema); err != nil {
		t.Fatal(err)
	}
	approvaltest.Run(t, approvaltest.Harness[pgx.Tx]{
		New: func(t *testing.T) approval.Store[pgx.Tx] {
			if _, err := pool.Exec(t.Context(), `DELETE FROM pending_changes`); err != nil {
				t.Fatal(err)
			}
			return &pgStore{pool}
		},
		Write: func(ctx context.Context, tx pgx.Tx, marker string) error {
			_, err := tx.Exec(ctx, `INSERT INTO markers (marker) VALUES ($1)`, marker)
			return err
		},
		Has: func(ctx context.Context, marker string) (ok bool, err error) {
			err = pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM markers WHERE marker = $1)`, marker).Scan(&ok)
			return ok, err
		},
		UserID: newUser,
	})
}

const schema = `
CREATE TABLE markers (marker text PRIMARY KEY);
CREATE TABLE pending_changes (
  id          text        PRIMARY KEY,
  user_id     text        NOT NULL,
  client_id   text        NOT NULL,
  grant_id    text        NOT NULL,
  client_name text        NOT NULL,
  unverified  boolean     NOT NULL,
  tool        text        NOT NULL,
  kind        text        NOT NULL CHECK (kind IN ('edits', 'deletes', 'creates')),
  args        jsonb       NOT NULL,
  args_hash   bytea       NOT NULL,
  status      text        NOT NULL CHECK (status IN ('pending', 'approved', 'declined', 'failed')),
  result      jsonb,
  created_at  timestamptz NOT NULL,
  expires_at  timestamptz NOT NULL,
  decided_at  timestamptz,
  CHECK ((decided_at IS NULL) = (status = 'pending'))
);
CREATE INDEX pending_changes_user ON pending_changes (user_id, created_at DESC);`

const columns = `id, user_id, client_id, grant_id, client_name, unverified, tool, kind, args, args_hash,
	status, result, created_at, expires_at, decided_at`

type pgStore struct{ pool *pgxpool.Pool }

func scan(row pgx.Row) (c approval.Change, err error) {
	var decided *time.Time
	err = row.Scan(&c.ID, &c.UserID, &c.Requester.ClientID, &c.Requester.GrantID, &c.Requester.Name, &c.Requester.Unverified,
		&c.Tool, &c.Kind, &c.Args, &c.ArgsHash, &c.Status, &c.Result, &c.CreatedAt, &c.ExpiresAt, &decided)
	if decided != nil {
		c.DecidedAt = *decided
	}
	return c, err
}

func (s *pgStore) Hold(ctx context.Context, c approval.Change, now time.Time, maxOpen int) (approval.Change, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return approval.Change{}, err
	}
	defer tx.Rollback(ctx)
	// One Hold per user at a time. A product with a users table can lock the user's row instead.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('pending_changes:' || $1, 0))`, c.UserID); err != nil {
		return approval.Change{}, err
	}
	old, err := scan(tx.QueryRow(ctx, `SELECT `+columns+` FROM pending_changes
		WHERE user_id = $1 AND client_id = $2 AND tool = $3 AND args_hash = $4 AND status = 'pending' AND expires_at > $5`,
		c.UserID, c.Requester.ClientID, c.Tool, c.ArgsHash, now))
	if !errors.Is(err, pgx.ErrNoRows) {
		return old, err
	}
	var open int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM pending_changes WHERE user_id = $1 AND status = 'pending' AND expires_at > $2`,
		c.UserID, now).Scan(&open); err != nil {
		return approval.Change{}, err
	}
	if open >= maxOpen {
		return approval.Change{}, approval.ErrTooMany
	}
	held, err := scan(tx.QueryRow(ctx, `INSERT INTO pending_changes (`+columns+`)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, 'pending', NULL, $11, $12, NULL) RETURNING `+columns,
		c.ID, c.UserID, c.Requester.ClientID, c.Requester.GrantID, c.Requester.Name, c.Requester.Unverified,
		c.Tool, string(c.Kind), c.Args, c.ArgsHash, c.CreatedAt, c.ExpiresAt))
	if err != nil {
		return approval.Change{}, err
	}
	return held, tx.Commit(ctx)
}

func (s *pgStore) Get(ctx context.Context, userID, id string) (*approval.Change, error) {
	c, err := scan(s.pool.QueryRow(ctx, `SELECT `+columns+` FROM pending_changes WHERE id = $1 AND user_id = $2`, id, userID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

func (s *pgStore) List(ctx context.Context, userID string, limit int) ([]approval.Change, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+columns+` FROM pending_changes WHERE user_id = $1
		ORDER BY created_at DESC, id LIMIT $2`, userID, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (approval.Change, error) { return scan(row) })
}

func (s *pgStore) Decide(ctx context.Context, userID, id string,
	fn func(context.Context, pgx.Tx, approval.Change) (approval.Decision, error)) (approval.Change, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return approval.Change{}, err
	}
	defer tx.Rollback(ctx) // nothing after Commit; runs on a panic too
	c, err := scan(tx.QueryRow(ctx, `SELECT `+columns+` FROM pending_changes WHERE id = $1 AND user_id = $2 FOR UPDATE`, id, userID))
	if errors.Is(err, pgx.ErrNoRows) {
		return approval.Change{}, approval.ErrNotFound
	}
	if err != nil {
		return approval.Change{}, err
	}
	sp, err := tx.Begin(ctx) // a savepoint
	if err != nil {
		return approval.Change{}, err
	}
	d, err := fn(ctx, sp, c)
	if err != nil {
		return approval.Change{}, err
	}
	if d.Undo {
		err = sp.Rollback(ctx)
	} else {
		err = sp.Commit(ctx)
	}
	if err != nil {
		return approval.Change{}, err
	}
	c, err = scan(tx.QueryRow(ctx, `UPDATE pending_changes SET status = $3, result = $4, decided_at = $5
		WHERE id = $1 AND user_id = $2 RETURNING `+columns, id, userID, string(d.Status), d.Result, d.At))
	if err != nil {
		return approval.Change{}, err
	}
	return c, tx.Commit(ctx)
}
