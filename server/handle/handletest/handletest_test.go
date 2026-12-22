package handletest_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/more-than-code/product-kit/server/handle"
	"github.com/more-than-code/product-kit/server/handle/handletest"
	"github.com/more-than-code/product-kit/server/pgdb/pgtest"
	"github.com/more-than-code/product-kit/server/token"
)

func person(*testing.T) string { return token.New("usr_") }

func TestMemStore(t *testing.T) {
	m := &handletest.MemStore{}
	handletest.Run(t, handletest.Harness{Store: m, Person: person, NewOrg: m.NewOrg, DeleteOrg: m.DeleteOrg, Age: m.Age})
}

// TestPostgresStore runs the suite against the reference store below, so the races meet a real unique
// key and row lock.
func TestPostgresStore(t *testing.T) {
	pool := pgtest.Schema(t, pgtest.Config(t, "KIT_TEST_DATABASE_URL", nil))
	if _, err := pool.Exec(t.Context(), schema); err != nil {
		t.Fatal(err)
	}
	s := &pgStore{pool}
	handletest.Run(t, handletest.Harness{
		Store: s, Person: person, NewOrg: s.newOrg,
		DeleteOrg: func(ctx context.Context, orgID string) error {
			_, err := pool.Exec(ctx, `DELETE FROM orgs WHERE id = $1`, orgID)
			return err
		},
		Age: func(ctx context.Context, orgID string, d time.Duration) error {
			_, err := pool.Exec(ctx, `UPDATE handles SET taken_at = taken_at - make_interval(secs => $2) WHERE org_id = $1`, orgID, d.Seconds())
			return err
		},
	})
}

const schema = `
CREATE TABLE orgs (id text PRIMARY KEY, owner_id text NOT NULL);
CREATE TABLE handles (
  name     text        PRIMARY KEY CHECK (length(name) <= 39 AND name ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
  -- NULL: held, or its organization is deleted. The row stays, so nobody gets the name.
  org_id   text        REFERENCES orgs (id) ON DELETE SET NULL,
  current  boolean     NOT NULL DEFAULT false, -- false: an old name, still the organization's own
  taken_at timestamptz NOT NULL DEFAULT now()  -- by its first claim or a rename back to it
);
CREATE UNIQUE INDEX handles_one_current ON handles (org_id) WHERE current;
CREATE INDEX handles_org ON handles (org_id);`

type pgStore struct{ pool *pgxpool.Pool }

func (s *pgStore) newOrg(ctx context.Context, personID, name string) (string, error) {
	id := token.New("org_")
	return id, pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO orgs (id, owner_id) VALUES ($1, $2)`, id, personID); err != nil || name == "" {
			return err
		}
		return claim(ctx, tx, id, name)
	})
}

// claim gives a new name to the organization; the primary key lets one of two win.
func claim(ctx context.Context, tx pgx.Tx, orgID, name string) error {
	tag, err := tx.Exec(ctx, `INSERT INTO handles (name, org_id, current) VALUES ($1, $2, true) ON CONFLICT DO NOTHING`, name, orgID)
	if err == nil && tag.RowsAffected() == 0 {
		err = handle.ErrUnavailable
	}
	return err
}

// look is Look within tx, and whether name is the current one. lock keeps the organization's row for
// a rename, so two cannot both pass the interval.
func look(ctx context.Context, tx pgx.Tx, personID, orgID, name string, lock bool) (state handle.State, current bool, err error) {
	if orgID != "" {
		sql := `SELECT 1 FROM orgs WHERE id = $1 AND owner_id = $2`
		if lock {
			sql += ` FOR UPDATE`
		}
		var one int
		if err := tx.QueryRow(ctx, sql, orgID, personID).Scan(&one); errors.Is(err, pgx.ErrNoRows) {
			return handle.Held, false, handle.ErrNotOwner
		} else if err != nil {
			return handle.Held, false, err
		}
	}
	var exists, own bool
	var after *time.Time
	err = tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM handles WHERE name = $2),
		EXISTS (SELECT 1 FROM handles WHERE name = $2 AND org_id = $1),
		EXISTS (SELECT 1 FROM handles WHERE name = $2 AND org_id = $1 AND current),
		(SELECT CASE WHEN count(*) > 1 AND max(taken_at) + make_interval(secs => $3) > now()
			THEN max(taken_at) + make_interval(secs => $3) END FROM handles WHERE org_id = $1)`,
		orgID, name, handle.RenameInterval.Seconds()).Scan(&exists, &own, &current, &after)
	switch {
	case err != nil:
		return handle.Held, false, err
	case current:
		return handle.Own, true, nil
	case after != nil:
		return handle.Held, false, &handle.TooSoon{After: *after}
	case own:
		return handle.Own, false, nil
	case exists:
		return handle.Held, false, nil
	}
	return handle.Free, false, nil
}

func (s *pgStore) Look(ctx context.Context, personID, orgID, name string) (state handle.State, err error) {
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) (err error) {
		state, _, err = look(ctx, tx, personID, orgID, name, false)
		return err
	})
	return state, err
}

func (s *pgStore) Rename(ctx context.Context, personID, orgID, name string) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		state, current, err := look(ctx, tx, personID, orgID, name, true)
		if err != nil || current {
			return err
		}
		if state == handle.Held {
			return handle.ErrUnavailable
		}
		if _, err := tx.Exec(ctx, `UPDATE handles SET current = false WHERE org_id = $1 AND current`, orgID); err != nil {
			return err
		}
		if state == handle.Own {
			_, err := tx.Exec(ctx, `UPDATE handles SET current = true, taken_at = now() WHERE name = $1`, name)
			return err
		}
		return claim(ctx, tx, orgID, name)
	})
}

func (s *pgStore) Hold(ctx context.Context, name string) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO handles (name) VALUES ($1) ON CONFLICT DO NOTHING`, name)
	return err
}
