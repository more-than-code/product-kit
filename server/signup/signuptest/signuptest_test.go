package signuptest_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/more-than-code/product-kit/server/pgdb/pgtest"
	"github.com/more-than-code/product-kit/server/signup"
	"github.com/more-than-code/product-kit/server/signup/signuptest"
	"github.com/more-than-code/product-kit/server/token"
)

func TestMem(t *testing.T) { signuptest.Run(t, (&signuptest.Mem{}).Harness()) }

// TestPostgres runs the suite against the reference sign-in below, so the races meet a real lock.
func TestPostgres(t *testing.T) {
	pool := pgtest.Schema(t, pgtest.Config(t, "KIT_TEST_DATABASE_URL", nil))
	if _, err := pool.Exec(t.Context(), schema); err != nil {
		t.Fatal(err)
	}
	p := &product{pool}
	count := func(where string) func(context.Context) (int, error) {
		return func(ctx context.Context) (n int, err error) {
			err = pool.QueryRow(ctx, `SELECT count(*) FROM users WHERE created_at >= `+where).Scan(&n)
			return n, err
		}
	}
	signuptest.Run(t, signuptest.Harness{
		SetRule:  p.setRule,
		Identity: func(*testing.T) string { return token.New("github:") },
		Invite: func(ctx context.Context, identity string) error {
			_, err := pool.Exec(ctx, `INSERT INTO invites (identity) VALUES ($1)`, identity)
			return err
		},
		SignIn:   p.signIn,
		Accounts: count(`'-infinity'`),
		Today:    count(`date_trunc('day', now(), 'UTC')`),
		Yesterday: func(ctx context.Context, personID string) error {
			_, err := pool.Exec(ctx, `UPDATE users SET created_at = date_trunc('day', now(), 'UTC') - interval '1 second' WHERE id = $1`, personID)
			return err
		},
	})
}

const schema = `
CREATE TABLE users (
  id         text        PRIMARY KEY,
  identity   text        NOT NULL UNIQUE, -- the provider and its id for the person
  created_at timestamptz NOT NULL -- no default: now() is the transaction's start, before the lock
);
CREATE INDEX users_created ON users (created_at);
CREATE TABLE invites (identity text PRIMARY KEY);
-- One row. A new server starts by invitation.
CREATE TABLE signup_rule (
  one     boolean PRIMARY KEY DEFAULT true CHECK (one),
  mode    text    NOT NULL CHECK (mode IN ('invited', 'open', 'closed')),
  per_day integer NOT NULL DEFAULT 0 CHECK (per_day >= 0)
);
INSERT INTO signup_rule (mode) VALUES ('invited');`

type product struct{ pool *pgxpool.Pool }

func (p *product) setRule(ctx context.Context, r signup.Rule) error {
	if err := r.Validate(); err != nil {
		return err
	}
	_, err := p.pool.Exec(ctx, `UPDATE signup_rule SET mode = $1, per_day = $2`, string(r.Mode), r.PerDay)
	return err
}

type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// find is "" for a person with no account.
func find(ctx context.Context, q querier, identity string) (id string, err error) {
	err = q.QueryRow(ctx, `SELECT id FROM users WHERE identity = $1`, identity).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		err = nil
	}
	return id, err
}

func (p *product) signIn(ctx context.Context, identity string) (string, error) {
	id, err := find(ctx, p.pool, identity)
	if id != "" || err != nil {
		return id, err
	}
	// Read committed, whatever the database's default: at repeatable read the count would miss the
	// accounts made while this one waited for the lock.
	err = pgx.BeginTxFunc(ctx, p.pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		var f signup.Facts
		// The lock comes first and in a statement of its own: the count below must see every account
		// that an earlier holder of the lock made.
		if err := tx.QueryRow(ctx, `SELECT mode, per_day FROM signup_rule FOR UPDATE`).Scan(&f.Rule.Mode, &f.Rule.PerDay); err != nil {
			return err
		}
		now := time.Now() // after the lock, for the count and the account: they are in one day
		if id, err = find(ctx, tx, identity); id != "" || err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM invites WHERE identity = $1),
			(SELECT count(*) FROM users WHERE created_at >= $2)`, identity, signup.Day(now)).Scan(&f.Invited, &f.Today); err != nil {
			return err
		}
		if err := f.Check(); err != nil {
			return err
		}
		id = token.New("usr_")
		_, err := tx.Exec(ctx, `INSERT INTO users (id, identity, created_at) VALUES ($1, $2, $3)`, id, identity, now)
		return err
	})
	if err != nil {
		return "", err
	}
	return id, nil
}
