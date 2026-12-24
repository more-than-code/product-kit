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
	h := handletest.Harness{Store: m, Person: person, NewOrg: m.NewOrg, DeleteOrg: m.DeleteOrg, Age: m.Age,
		Current: m.Current, AgeNotice: m.AgeNotice}
	handletest.Run(t, h)
	handletest.RunVerified(t, h)
}

// TestPostgresStore runs the suites against the reference store below, so the races meet a real unique
// key and row lock.
func TestPostgresStore(t *testing.T) {
	pool := pgtest.Schema(t, pgtest.Config(t, "KIT_TEST_DATABASE_URL", nil))
	if _, err := pool.Exec(t.Context(), schema); err != nil {
		t.Fatal(err)
	}
	s := &pgStore{pool}
	h := handletest.Harness{
		Store: s, Person: person, NewOrg: s.newOrg,
		DeleteOrg: func(ctx context.Context, orgID string) error {
			_, err := pool.Exec(ctx, `DELETE FROM orgs WHERE id = $1`, orgID)
			return err
		},
		Age: func(ctx context.Context, orgID string, d time.Duration) error {
			_, err := pool.Exec(ctx, `UPDATE handles SET taken_at = taken_at - make_interval(secs => $2) WHERE org_id = $1`, orgID, d.Seconds())
			return err
		},
		Current: s.current,
		AgeNotice: func(ctx context.Context, name string, d time.Duration) error {
			_, err := pool.Exec(ctx, `UPDATE handles SET next_due = next_due - make_interval(secs => $2) WHERE name = $1`, name, d.Seconds())
			return err
		},
	}
	handletest.Run(t, h)
	handletest.RunVerified(t, h)
}

const schema = `
CREATE TABLE orgs (id text PRIMARY KEY, owner_id text NOT NULL);
CREATE TABLE handles (
  name     text        PRIMARY KEY CHECK (length(name) <= 39 AND name ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
  -- NULL: held, or its organization is deleted. The row stays, so nobody gets the name.
  org_id   text        REFERENCES orgs (id) ON DELETE SET NULL,
  current  boolean     NOT NULL DEFAULT false, -- false: an old name, still the organization's own; no meaning without org_id
  taken_at timestamptz NOT NULL DEFAULT now(), -- by its first claim or a rename back to it
  -- Taken by a rename, so the interval runs from taken_at; false for a first name and a forced one.
  renamed  boolean     NOT NULL DEFAULT false,
  -- From here on for a handle.VerifyStore.
  proof_kind     text,                           -- NULL: not verified. The name is locked while org_id is set too
  proof_evidence text,
  next_org_id    text REFERENCES orgs (id) ON DELETE SET NULL, -- who takes the name over; NULL: nobody
  next_kind      text,
  next_evidence  text,
  next_due       timestamptz
);
CREATE INDEX handles_next ON handles (next_org_id);
CREATE UNIQUE INDEX handles_one_current ON handles (org_id) WHERE current;
CREATE INDEX handles_org ON handles (org_id);`

type pgStore struct{ pool *pgxpool.Pool }

func (s *pgStore) newOrg(ctx context.Context, personID, name string) (string, error) {
	id := token.New("org_")
	return id, pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO orgs (id, owner_id) VALUES ($1, $2)`, id, personID); err != nil || name == "" {
			return err
		}
		return claim(ctx, tx, id, name, false)
	})
}

// claim gives a new name to the organization; the primary key lets one of two win.
func claim(ctx context.Context, tx pgx.Tx, orgID, name string, renamed bool) error {
	tag, err := tx.Exec(ctx, `INSERT INTO handles (name, org_id, current, renamed) VALUES ($1, $2, true, $3) ON CONFLICT DO NOTHING`, name, orgID, renamed)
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
		(SELECT taken_at + make_interval(secs => $3) FROM handles WHERE org_id = $1 AND current AND renamed
			AND next_org_id IS NULL AND taken_at + make_interval(secs => $3) > now())`,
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
		before, err := tx.Exec(ctx, `UPDATE handles SET current = false WHERE org_id = $1 AND current`, orgID)
		if err != nil {
			return err
		}
		renamed := before.RowsAffected() > 0 // else it is the first name
		if state == handle.Own {
			_, err := tx.Exec(ctx, `UPDATE handles SET current = true, renamed = $2, taken_at = now() WHERE name = $1`, name, renamed)
			return err
		}
		return claim(ctx, tx, orgID, name, renamed)
	})
}

func (s *pgStore) Hold(ctx context.Context, name string) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO handles (name) VALUES ($1) ON CONFLICT DO NOTHING`, name)
	return err
}

func (s *pgStore) current(ctx context.Context, orgID string) (name string, p handle.Proof, err error) {
	err = s.pool.QueryRow(ctx, `SELECT name, coalesce(proof_kind, ''), coalesce(proof_evidence, '') FROM handles WHERE org_id = $1 AND current`,
		orgID).Scan(&name, &p.Kind, &p.Evidence)
	if errors.Is(err, pgx.ErrNoRows) {
		err = nil
	}
	return name, p, err
}

const endTakeover = `next_org_id = NULL, next_kind = NULL, next_evidence = NULL, next_due = NULL`

func (s *pgStore) SetProof(ctx context.Context, orgID, name string, p handle.Proof) error {
	tag, err := s.pool.Exec(ctx, `UPDATE handles SET proof_kind = $3, proof_evidence = $4, `+endTakeover+`
		WHERE name = $1 AND org_id = $2`, name, orgID, p.Kind, p.Evidence)
	if err == nil && tag.RowsAffected() == 0 {
		err = handle.ErrNotOwn
	}
	return err
}

func (s *pgStore) RemoveProof(ctx context.Context, name string) error {
	_, err := s.pool.Exec(ctx, `UPDATE handles SET proof_kind = NULL, proof_evidence = NULL WHERE name = $1`, name)
	return err
}

// Every transaction locks organizations before names, and two organizations in the order of their
// ids, so none waits for another in a circle.
func (s *pgStore) StartTakeover(ctx context.Context, orgID, name string, p handle.Proof) (n handle.Notice, err error) {
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var one int
		if err := tx.QueryRow(ctx, `SELECT 1 FROM orgs WHERE id = $1 FOR KEY SHARE`, orgID).Scan(&one); errors.Is(err, pgx.ErrNoRows) {
			return handle.ErrNoOrg
		} else if err != nil {
			return err
		}
		var holder *string
		var proved, pending bool
		err := tx.QueryRow(ctx, `SELECT org_id, proof_kind IS NOT NULL, next_org_id IS NOT NULL FROM handles WHERE name = $1 FOR UPDATE`,
			name).Scan(&holder, &proved, &pending)
		switch {
		case errors.Is(err, pgx.ErrNoRows) || err == nil && holder != nil && *holder == orgID:
			return handle.ErrNotTaken
		case err != nil:
			return err
		case proved && holder != nil:
			return handle.ErrVerified
		case pending:
			return handle.ErrTakeoverPending
		}
		var wait time.Duration
		if holder != nil {
			n.HolderOrgID, wait = *holder, handle.NoticePeriod
		}
		return tx.QueryRow(ctx, `UPDATE handles SET next_org_id = $2, next_kind = $3, next_evidence = $4,
			next_due = now() + make_interval(secs => $5) WHERE name = $1 RETURNING next_due`,
			name, orgID, p.Kind, p.Evidence, wait.Seconds()).Scan(&n.Due)
	})
	if err != nil {
		return handle.Notice{}, err
	}
	return n, nil
}

func (s *pgStore) CancelTakeover(ctx context.Context, name string) error {
	tag, err := s.pool.Exec(ctx, `UPDATE handles SET `+endTakeover+` WHERE name = $1 AND next_org_id IS NOT NULL`, name)
	if err == nil && tag.RowsAffected() == 0 {
		err = handle.ErrNoTakeover
	}
	return err
}

// errMoved: the takeover changed before the organizations were locked, so others would be written.
var errMoved = errors.New("the takeover changed meanwhile")

func (s *pgStore) FinishTakeover(ctx context.Context, name, newName string) (done handle.Taken, err error) {
	for {
		if done, err = s.finishTakeover(ctx, name, newName); !errors.Is(err, errMoved) {
			return done, err
		}
	}
}

func (s *pgStore) finishTakeover(ctx context.Context, name, newName string) (done handle.Taken, err error) {
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// The first read is only to know which organizations to lock.
		var holder, next string
		if err := tx.QueryRow(ctx, `SELECT coalesce(org_id, ''), next_org_id FROM handles WHERE name = $1 AND next_org_id IS NOT NULL`,
			name).Scan(&holder, &next); errors.Is(err, pgx.ErrNoRows) {
			return handle.ErrNoTakeover
		} else if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `SELECT 1 FROM orgs WHERE id IN ($1, $2) ORDER BY id FOR UPDATE`, holder, next); err != nil {
			return err
		}
		var current, isDue bool
		var due time.Time
		err := tx.QueryRow(ctx, `SELECT coalesce(org_id, ''), next_org_id, current AND org_id IS NOT NULL, next_due, next_due <= now()
			FROM handles WHERE name = $1 AND next_org_id IS NOT NULL FOR UPDATE`,
			name).Scan(&done.HolderOrgID, &done.OrgID, &current, &due, &isDue)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return handle.ErrNoTakeover
		case err != nil:
			return err
		case done.HolderOrgID != holder || done.OrgID != next:
			return errMoved
		case !isDue:
			return &handle.NotDue{Due: due}
		}
		if _, err := tx.Exec(ctx, `UPDATE handles SET current = false WHERE current AND org_id = $1 OR name = $2`, done.OrgID, name); err != nil {
			return err
		}
		if current {
			if err := claim(ctx, tx, done.HolderOrgID, newName, false); err != nil {
				return err
			}
			done.NewName = newName
		}
		_, err = tx.Exec(ctx, `UPDATE handles SET org_id = next_org_id, current = true, renamed = true, taken_at = now(),
			proof_kind = next_kind, proof_evidence = next_evidence, `+endTakeover+` WHERE name = $1`, name)
		return err
	})
	if err != nil {
		return handle.Taken{}, err
	}
	return done, nil
}
