package orgtest_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/more-than-code/product-kit/server/handle"
	"github.com/more-than-code/product-kit/server/org"
	"github.com/more-than-code/product-kit/server/org/orgtest"
	"github.com/more-than-code/product-kit/server/pgdb/pgtest"
	"github.com/more-than-code/product-kit/server/token"
)

func TestMemStore(t *testing.T) {
	m := &orgtest.MemStore{}
	h := orgtest.Harness{Store: m, Names: &m.Names, Join: m.Join, Before: m.Before, Role: m.Role,
		Person: func(*testing.T) string { return token.New("usr_") }}
	orgtest.Run(t, h)
	orgtest.RunConvert(t, h, m)
}

// TestPostgresStore runs the suite against the reference store below, so the races meet real locks.
func TestPostgresStore(t *testing.T) {
	pool := pgtest.Schema(t, pgtest.Config(t, "KIT_TEST_DATABASE_URL", nil))
	if _, err := pool.Exec(t.Context(), schema); err != nil {
		t.Fatal(err)
	}
	store := &pgStore{pool}
	h := orgtest.Harness{
		Store: store, Names: pgNames{pool},
		Person: func(t *testing.T) string {
			id := token.New("usr_")
			if _, err := pool.Exec(t.Context(), `INSERT INTO users (id) VALUES ($1)`, id); err != nil {
				t.Fatal(err)
			}
			return id
		},
		Join: func(ctx context.Context, orgID, personID, role string) error {
			return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
				var f org.Facts
				if err := tx.QueryRow(ctx, `SELECT coalesce(account_of, '') FROM orgs WHERE id = $1 FOR UPDATE`, orgID).Scan(&f.AccountOf); err != nil {
					return err
				}
				if err := f.Join(role); err != nil {
					return err
				}
				_, err := tx.Exec(ctx, `INSERT INTO org_members (org_id, user_id, role) VALUES ($1, $2, $3)`, orgID, personID, role)
				return err
			})
		},
		Before: func(ctx context.Context, orgID, personID, role string) error {
			_, err := pool.Exec(ctx, `INSERT INTO org_members (org_id, user_id, role) VALUES ($1, $2, $3)`, orgID, personID, role)
			return err
		},
		Role: func(ctx context.Context, orgID, personID string) (role string, err error) {
			err = pool.QueryRow(ctx, `SELECT coalesce((SELECT role FROM org_members WHERE org_id = $1 AND user_id = $2), '')`, orgID, personID).Scan(&role)
			return role, err
		},
	}
	orgtest.Run(t, h)
	orgtest.RunConvert(t, h, store)
}

const schema = `
CREATE TABLE users (id text PRIMARY KEY);
CREATE TABLE orgs (
  id          text PRIMARY KEY,
  -- The person whose account this is; NULL for any other organization. "personal" is account_of IS NOT
  -- NULL. Deleting the person fails until the product has deleted their account.
  account_of  text UNIQUE REFERENCES users (id),
  renamed_at  timestamptz -- NULL until a rename; the first name is none
);
CREATE TABLE org_members (
  org_id  text NOT NULL REFERENCES orgs (id) ON DELETE CASCADE,
  user_id text NOT NULL REFERENCES users (id),
  role    text NOT NULL CHECK (role IN ('owner', 'admin', 'member')),
  PRIMARY KEY (org_id, user_id)
);
CREATE INDEX org_members_user ON org_members (user_id);
-- The names; handletest's reference store has the whole of their rules.
CREATE TABLE handles (
  name    text    PRIMARY KEY,
  org_id  text    REFERENCES orgs (id) ON DELETE SET NULL,
  current boolean NOT NULL DEFAULT false
);`

type pgStore struct{ pool *pgxpool.Pool }

// makeOrg makes the organization, its owner and its name in tx; accountOf is nil or the person.
func makeOrg(ctx context.Context, tx pgx.Tx, personID, name string, accountOf *string) (string, error) {
	id := token.New("org_")
	if _, err := tx.Exec(ctx, `INSERT INTO orgs (id, account_of) VALUES ($1, $2)`, id, accountOf); err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO org_members (org_id, user_id, role) VALUES ($1, $2, 'owner')`, id, personID); err != nil {
		return "", err
	}
	if name == "" {
		return id, nil
	}
	tag, err := tx.Exec(ctx, `INSERT INTO handles (name, org_id, current) VALUES ($1, $2, true) ON CONFLICT DO NOTHING`, name, id)
	if err == nil && tag.RowsAffected() == 0 {
		err = handle.ErrUnavailable
	}
	return id, err
}

// lockPerson makes one person's new organizations wait for each other.
func lockPerson(ctx context.Context, tx pgx.Tx, personID string) error {
	var id string
	return tx.QueryRow(ctx, `SELECT id FROM users WHERE id = $1 FOR UPDATE`, personID).Scan(&id)
}

func (s *pgStore) Account(ctx context.Context, personID, name string) (id string, err error) {
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := lockPerson(ctx, tx, personID); err != nil {
			return err
		}
		err := tx.QueryRow(ctx, `SELECT id FROM orgs WHERE account_of = $1`, personID).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			id, err = makeOrg(ctx, tx, personID, name, &personID)
		}
		return err
	})
	return id, err
}

// Convert locks the person, which also settles two at once, and then the organization.
func (s *pgStore) Convert(ctx context.Context, personID, orgID, name string) (accountID string, err error) {
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := lockPerson(ctx, tx, personID); err != nil {
			return err
		}
		f := org.ConvertFacts{PersonID: personID}
		err := tx.QueryRow(ctx, `SELECT coalesce(account_of, '') FROM orgs WHERE id = $1 FOR UPDATE`, orgID).Scan(&f.AccountOf)
		if errors.Is(err, pgx.ErrNoRows) {
			return org.ErrForbidden
		} else if err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT coalesce(max(role) FILTER (WHERE org_id = $1), ''), count(*) FILTER (WHERE role = 'owner')
			FROM org_members WHERE user_id = $2`, orgID, personID).Scan(&f.Role, &f.Owned); err != nil {
			return err
		}
		if err := f.Convert(); err != nil {
			return err
		}
		if err := rename(ctx, tx, orgID, name); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE orgs SET account_of = NULL WHERE id = $1`, orgID); err != nil {
			return err
		}
		accountID, err = makeOrg(ctx, tx, personID, "", &personID)
		return err
	})
	return accountID, err
}

func (s *pgStore) Create(ctx context.Context, personID, name string) (id string, err error) {
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := lockPerson(ctx, tx, personID); err != nil {
			return err
		}
		var owned int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM org_members WHERE user_id = $1 AND role = 'owner'`, personID).Scan(&owned); err != nil {
			return err
		}
		if owned >= org.MaxOwned {
			return org.ErrLimit
		}
		id, err = makeOrg(ctx, tx, personID, name, nil)
		return err
	})
	return id, err
}

// change locks the organization, asks allowed and, when it says yes, runs sql.
func (s *pgStore) change(ctx context.Context, actorID, orgID, personID string, allowed func(org.Facts) error, sql string, args ...any) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		f := org.Facts{ActorID: actorID, TargetID: personID}
		err := tx.QueryRow(ctx, `SELECT coalesce(account_of, '') FROM orgs WHERE id = $1 FOR UPDATE`, orgID).Scan(&f.AccountOf)
		if errors.Is(err, pgx.ErrNoRows) {
			return org.ErrForbidden
		} else if err != nil {
			return err
		}
		// A statement of its own: it must see what the last holder of the lock changed.
		if err := tx.QueryRow(ctx, `SELECT coalesce(max(role) FILTER (WHERE user_id = $2), ''),
			coalesce(max(role) FILTER (WHERE user_id = $3), ''), count(*) FILTER (WHERE role = 'owner')
			FROM org_members WHERE org_id = $1`, orgID, actorID, personID).Scan(&f.ActorRole, &f.TargetRole, &f.Owners); err != nil {
			return err
		}
		if err := allowed(f); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, sql, append([]any{orgID, personID}, args...)...)
		return err
	})
}

func (s *pgStore) SetRole(ctx context.Context, actorID, orgID, personID, role string) error {
	return s.change(ctx, actorID, orgID, personID, func(f org.Facts) error { return f.SetRole(role) },
		`UPDATE org_members SET role = $3 WHERE org_id = $1 AND user_id = $2`, role)
}

func (s *pgStore) Remove(ctx context.Context, actorID, orgID, personID string) error {
	return s.change(ctx, actorID, orgID, personID, org.Facts.Remove,
		`DELETE FROM org_members WHERE org_id = $1 AND user_id = $2`)
}

// pgNames is as much of a handle.Store as this suite needs; handletest has the whole one.
type pgNames struct{ pool *pgxpool.Pool }

func (s pgNames) Look(ctx context.Context, _, orgID, name string) (handle.State, error) {
	var owner *string
	err := s.pool.QueryRow(ctx, `SELECT org_id FROM handles WHERE name = $1`, name).Scan(&owner)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return handle.Free, nil
	case err != nil || owner == nil || *owner != orgID:
		return handle.Held, err
	}
	return handle.Own, nil
}

func (s pgNames) Rename(ctx context.Context, _, orgID, name string) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error { return rename(ctx, tx, orgID, name) })
}

// rename gives the organization a name in tx, which has checked its owner.
func rename(ctx context.Context, tx pgx.Tx, orgID, name string) error {
	var current string
	var renamed *time.Time
	if err := tx.QueryRow(ctx, `SELECT coalesce((SELECT name FROM handles WHERE org_id = $1 AND current), ''), renamed_at
		FROM orgs WHERE id = $1 FOR UPDATE`, orgID).Scan(&current, &renamed); err != nil {
		return err
	}
	if current == name {
		return nil
	}
	if renamed != nil && time.Since(*renamed) < handle.RenameInterval {
		return &handle.TooSoon{After: renamed.Add(handle.RenameInterval)}
	}
	if _, err := tx.Exec(ctx, `UPDATE handles SET current = false WHERE org_id = $1`, orgID); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `INSERT INTO handles (name, org_id, current) VALUES ($1, $2, true)
		ON CONFLICT (name) DO UPDATE SET current = true WHERE handles.org_id = excluded.org_id`, name, orgID)
	if err != nil {
		return err
	} else if tag.RowsAffected() == 0 {
		return handle.ErrUnavailable
	}
	if current != "" {
		_, err = tx.Exec(ctx, `UPDATE orgs SET renamed_at = now() WHERE id = $1`, orgID)
	}
	return err
}

func (s pgNames) Hold(ctx context.Context, name string) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO handles (name) VALUES ($1) ON CONFLICT DO NOTHING`, name)
	return err
}
