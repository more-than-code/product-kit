package standingtest_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/more-than-code/product-kit/server/operator"
	"github.com/more-than-code/product-kit/server/pgdb/pgtest"
	"github.com/more-than-code/product-kit/server/standing"
	"github.com/more-than-code/product-kit/server/standing/standingtest"
	"github.com/more-than-code/product-kit/server/token"
)

func TestMem(t *testing.T) { standingtest.Run(t, standingtest.NewMem().Harness()) }

// A product that stores no files.
func TestNoFiles(t *testing.T) {
	h := standingtest.NewMem().Harness()
	h.AddFile, h.DeleteFiles = nil, nil
	standingtest.Run(t, h)
}

// TestPostgres runs the suite against the reference product below, so the races meet real locks.
func TestPostgres(t *testing.T) {
	pool := pgtest.Schema(t, pgtest.Config(t, "KIT_TEST_DATABASE_URL", nil))
	if _, err := pool.Exec(t.Context(), schema); err != nil {
		t.Fatal(err)
	}
	p := &product{pool: pool, files: map[string]bool{}}
	ops, err := operator.New(operators{pool}, nil)
	if err != nil {
		t.Fatal(err)
	}
	standingtest.Run(t, standingtest.Harness{
		Store: p, Operators: ops, DeleteFiles: p.deleteFiles,
		NewPerson: func(ctx context.Context, operator bool) (standingtest.Person, error) {
			who := standingtest.Person{ID: token.New("usr_"), Identity: token.New("github:")}
			return who, p.exec(ctx, `INSERT INTO users (id, identity, is_operator) VALUES ($1, $2, $3)`, who.ID, who.Identity, operator)
		},
		NewOrg: func(ctx context.Context, personal, owners bool, people ...string) (string, error) {
			id := token.New("org_")
			if err := p.exec(ctx, `INSERT INTO orgs (id, name, personal) VALUES ($1, 'Name', $2)`, id, personal); err != nil {
				return "", err
			}
			for i, person := range people {
				if err := p.exec(ctx, `INSERT INTO members (org_id, user_id, owner) VALUES ($1, $2, $3)`, id, person, i == 0 || owners); err != nil {
					return "", err
				}
			}
			return id, nil
		},
		SignIn: p.signIn,
		Connect: func(ctx context.Context, personID string) (string, error) {
			return credential(ctx, pool, "agent", personID)
		},
		NewToken: func(ctx context.Context, orgID string) (string, error) {
			tok := token.New("tok_")
			return tok, p.exec(ctx, `INSERT INTO tokens (hash, org_id) VALUES ($1, $2)`, token.HashHex(tok), orgID)
		},
		Session: func(ctx context.Context, c string) error { return p.use(ctx, "session", c) },
		Agent:   func(ctx context.Context, c string) error { return p.use(ctx, "agent", c) },
		Token:   p.useToken,
		Join:    p.join, MakeOwner: p.makeOwner,
		AddFile: p.addFile,
		Traces:  p.traces,
		Audited: func(ctx context.Context, personID string) ([]standing.Event, error) {
			rows, err := pool.Query(ctx, `SELECT action, coalesce(actor_id, ''), user_id, reason FROM audit WHERE user_id = $1 ORDER BY id`, personID)
			if err != nil {
				return nil, err
			}
			return pgx.CollectRows(rows, pgx.RowToStructByPos[standing.Event])
		},
	})
}

const schema = `
CREATE TABLE users (
  id              text        PRIMARY KEY,
  identity        text        NOT NULL UNIQUE, -- the provider and its id for the person
  is_operator     boolean,
  blocked_at      timestamptz,
  blocked_by      text        REFERENCES users ON DELETE SET NULL,
  blocked_reason  text,
  deletion_due_at timestamptz,
  deletion_tried_at timestamptz -- when the erase job last began on the account
);
CREATE INDEX users_due ON users (deletion_due_at) WHERE deletion_due_at IS NOT NULL;
-- Blocked people whose account is gone. An operator who lifts such a block deletes the row.
CREATE TABLE blocked_identities (
  identity   text        PRIMARY KEY,
  blocked_at timestamptz NOT NULL
);
CREATE TABLE orgs (id text PRIMARY KEY, name text NOT NULL, personal boolean NOT NULL);
CREATE TABLE members (
  org_id  text    NOT NULL REFERENCES orgs ON DELETE CASCADE,
  user_id text    NOT NULL REFERENCES users ON DELETE CASCADE,
  owner   boolean NOT NULL,
  PRIMARY KEY (org_id, user_id)
);
CREATE TABLE credentials (
  hash    text PRIMARY KEY,
  kind    text NOT NULL CHECK (kind IN ('session', 'agent')),
  user_id text NOT NULL REFERENCES users ON DELETE CASCADE
);
CREATE TABLE tokens (hash text PRIMARY KEY, org_id text NOT NULL REFERENCES orgs ON DELETE CASCADE);
CREATE TABLE files (
  name    text PRIMARY KEY,
  org_id  text REFERENCES orgs, -- no cascade: a row must not go before its file
  user_id text NOT NULL REFERENCES users
);
CREATE TABLE audit (
  id       bigserial PRIMARY KEY,
  action   text NOT NULL,
  actor_id text,
  user_id  text,
  reason   text NOT NULL DEFAULT ''
);`

type operators struct{ pool *pgxpool.Pool }

func (o operators) Is(ctx context.Context, personID string) (is bool, err error) {
	err = o.pool.QueryRow(ctx, `SELECT coalesce((SELECT is_operator FROM users WHERE id = $1), false)`, personID).Scan(&is)
	return is, err
}

func (o operators) Grant(ctx context.Context, personID string) (bool, error) {
	return o.Is(ctx, personID)
}

type product struct {
	pool *pgxpool.Pool

	mu    sync.Mutex
	files map[string]bool // the bucket
}

func (p *product) exec(ctx context.Context, sql string, args ...any) error {
	_, err := p.pool.Exec(ctx, sql, args...)
	return err
}

var errUnknown = errors.New("unknown credential")

type execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

func credential(ctx context.Context, q execer, kind, personID string) (string, error) {
	c := token.New(kind + "_")
	_, err := q.Exec(ctx, `INSERT INTO credentials (hash, kind, user_id) VALUES ($1, $2, $3)`, token.HashHex(c), kind, personID)
	return c, err
}

// signIn is one transaction. Making or finding the account waits for whoever holds its lock, and only
// then are the remembered blocks read, in a statement of their own.
func (p *product) signIn(ctx context.Context, identity string) (session string, err error) {
	err = pgx.BeginTxFunc(ctx, p.pool, readCommitted, func(tx pgx.Tx) error {
		var id string
		var s standing.State
		if err := tx.QueryRow(ctx, `INSERT INTO users (id, identity) VALUES ($1, $2)
			ON CONFLICT (identity) DO UPDATE SET identity = excluded.identity
			RETURNING id, blocked_at IS NOT NULL`, token.New("usr_"), identity).Scan(&id, &s.Blocked); err != nil {
			return err
		}
		var remembered bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM blocked_identities WHERE identity = $1)`, identity).Scan(&remembered); err != nil {
			return err
		}
		s.Blocked = s.Blocked || remembered
		if err := s.SignIn(); err != nil {
			return err // and the new account is rolled back
		}
		session, err = credential(ctx, tx, "session", id)
		return err
	})
	if err != nil {
		return "", err
	}
	return session, nil
}

// use reads the state with the credential, in one query.
func (p *product) use(ctx context.Context, kind, c string) error {
	rows, err := p.pool.Query(ctx, `SELECT u.blocked_at IS NOT NULL, coalesce(u.deletion_due_at, '0001-01-01Z')
		FROM credentials c JOIN users u ON u.id = c.user_id WHERE c.hash = $1 AND c.kind = $2`, token.HashHex(c), kind)
	if err != nil {
		return err
	}
	state, err := pgx.CollectOneRow(rows, pgx.RowToStructByPos[standing.State])
	if errors.Is(err, pgx.ErrNoRows) {
		return errUnknown
	}
	if err != nil {
		return err
	}
	return state.Act()
}

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// orgActs asks the gate about the organization's owners.
func orgActs(ctx context.Context, q querier, orgID string) error {
	rows, err := q.Query(ctx, `SELECT u.blocked_at IS NOT NULL, coalesce(u.deletion_due_at, '0001-01-01Z')
		FROM members m JOIN users u ON u.id = m.user_id WHERE m.org_id = $1 AND m.owner`, orgID)
	if err != nil {
		return err
	}
	owners, err := pgx.CollectRows(rows, pgx.RowToStructByPos[standing.State])
	if err != nil {
		return err
	}
	return standing.OrgActs(owners...)
}

func (p *product) useToken(ctx context.Context, tok string) error {
	var org string
	err := p.pool.QueryRow(ctx, `SELECT org_id FROM tokens WHERE hash = $1`, token.HashHex(tok)).Scan(&org)
	if errors.Is(err, pgx.ErrNoRows) {
		return errUnknown
	}
	if err != nil {
		return err
	}
	return orgActs(ctx, p.pool, org)
}

// readCommitted whatever the database's default: at repeatable read, what is read after a lock is from
// before the wait for it.
var readCommitted = pgx.TxOptions{IsoLevel: pgx.ReadCommitted}

func (p *product) join(ctx context.Context, orgID, personID string) error {
	return pgx.BeginTxFunc(ctx, p.pool, readCommitted, func(tx pgx.Tx) error {
		// The lock comes first and in a statement of its own, so the gate sees what its last holder did.
		if _, err := tx.Exec(ctx, `SELECT 1 FROM orgs WHERE id = $1 FOR UPDATE`, orgID); err != nil {
			return err
		}
		if err := orgActs(ctx, tx, orgID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO members (org_id, user_id, owner) VALUES ($1, $2, false)`, orgID, personID)
		return err
	})
}

// makeOwner locks the person first, then the organization, as standing does.
func (p *product) makeOwner(ctx context.Context, orgID, personID string) error {
	return pgx.BeginTxFunc(ctx, p.pool, readCommitted, func(tx pgx.Tx) error {
		f, err := pgTx{tx}.Lock(ctx, personID)
		if err != nil {
			return err
		}
		if err := f.Act(); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `SELECT 1 FROM orgs WHERE id = $1 FOR UPDATE`, orgID); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE members SET owner = true WHERE org_id = $1 AND user_id = $2`, orgID, personID)
		return err
	})
}

func (p *product) addFile(ctx context.Context, personID, orgID string) error {
	name := token.New("file_")
	if err := p.exec(ctx, `INSERT INTO files (name, org_id, user_id) VALUES ($1, nullif($2, ''), $3)`, name, orgID, personID); err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.files[name] = true
	return nil
}

func (p *product) deleteFiles(_ context.Context, names []string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, n := range names {
		delete(p.files, n)
	}
	return nil
}

func (p *product) traces(ctx context.Context, id string) (n int, err error) {
	err = p.pool.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM users WHERE $1 IN (id, blocked_by, blocked_reason)) +
		(SELECT count(*) FROM orgs WHERE id = $1) +
		(SELECT count(*) FROM members WHERE $1 IN (org_id, user_id)) +
		(SELECT count(*) FROM credentials WHERE user_id = $1) +
		(SELECT count(*) FROM tokens WHERE org_id = $1) +
		(SELECT count(*) FROM audit WHERE $1 IN (actor_id, user_id, reason))`, id).Scan(&n)
	if err != nil {
		return 0, err
	}
	rows, err := p.pool.Query(ctx, `SELECT name FROM files WHERE org_id = $1 OR user_id = $1`, id)
	if err != nil {
		return 0, err
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return 0, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, name := range names {
		n++
		if p.files[name] {
			n++
		}
	}
	return n, nil
}

func (p *product) Due(ctx context.Context, now time.Time, limit int) ([]standing.Person, error) {
	rows, err := p.pool.Query(ctx, `SELECT id, deletion_due_at FROM users WHERE deletion_due_at <= $1
		ORDER BY deletion_tried_at NULLS FIRST, deletion_due_at, id LIMIT $2`, now, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[standing.Person])
}

func (p *product) Tried(ctx context.Context, personID string, at time.Time) error {
	return p.exec(ctx, `UPDATE users SET deletion_tried_at = $2 WHERE id = $1`, personID, at)
}

func (p *product) Tx(ctx context.Context, f func(standing.Tx) error) error {
	return pgx.BeginTxFunc(ctx, p.pool, readCommitted, func(tx pgx.Tx) error { return f(pgTx{tx}) })
}

type pgTx struct{ tx pgx.Tx }

func (t pgTx) exec(ctx context.Context, sql string, args ...any) error {
	_, err := t.tx.Exec(ctx, sql, args...)
	return err
}

func (t pgTx) Lock(ctx context.Context, personID string) (f standing.Facts, err error) {
	err = t.tx.QueryRow(ctx, `SELECT blocked_at IS NOT NULL, coalesce(deletion_due_at, '0001-01-01Z'), coalesce(is_operator, false)
		FROM users WHERE id = $1 FOR UPDATE`, personID).Scan(&f.Blocked, &f.Due, &f.Operator)
	if errors.Is(err, pgx.ErrNoRows) {
		return standing.Facts{}, nil
	}
	f.Exists = true
	return f, err
}

func (t pgTx) SetBlocked(ctx context.Context, personID string, by *standing.Event) error {
	if by == nil {
		return t.exec(ctx, `UPDATE users SET blocked_at = NULL, blocked_by = NULL, blocked_reason = NULL WHERE id = $1`, personID)
	}
	return t.exec(ctx, `UPDATE users SET blocked_at = now(), blocked_by = $2, blocked_reason = $3 WHERE id = $1`, personID, by.ActorID, by.Reason)
}

func (t pgTx) SetDue(ctx context.Context, personID string, due time.Time) error {
	if due.IsZero() {
		return t.exec(ctx, `UPDATE users SET deletion_due_at = NULL, deletion_tried_at = NULL WHERE id = $1`, personID)
	}
	return t.exec(ctx, `UPDATE users SET deletion_due_at = $2 WHERE id = $1`, personID, due)
}

func (t pgTx) EndAccess(ctx context.Context, personID string) error {
	return t.exec(ctx, `DELETE FROM credentials WHERE user_id = $1`, personID)
}

func (t pgTx) Orgs(ctx context.Context, personID string) ([]standing.Org, error) {
	// The lock comes first and in a statement of its own, so the counts see what its last holder did.
	if err := t.exec(ctx, `SELECT 1 FROM orgs WHERE id IN (SELECT org_id FROM members WHERE user_id = $1 AND owner) ORDER BY id FOR UPDATE`, personID); err != nil {
		return nil, err
	}
	rows, err := t.tx.Query(ctx, `SELECT o.id, o.name, o.personal, count(u.id), count(u.id) FILTER (WHERE m.owner),
			count(u.id) FILTER (WHERE m.owner AND u.blocked_at IS NULL AND u.deletion_due_at IS NULL)
		FROM members me JOIN orgs o ON o.id = me.org_id
		LEFT JOIN members m ON m.org_id = o.id AND m.user_id <> me.user_id
		LEFT JOIN users u ON u.id = m.user_id
		WHERE me.user_id = $1 AND me.owner GROUP BY o.id ORDER BY o.id`, personID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[standing.Org])
}

func (t pgTx) Files(ctx context.Context, personID string, orgIDs []string) ([]string, error) {
	rows, err := t.tx.Query(ctx, `SELECT name FROM files WHERE user_id = $1 OR org_id = ANY($2)`, personID, orgIDs)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

func (t pgTx) KeepBlock(ctx context.Context, personID string) error {
	return t.exec(ctx, `INSERT INTO blocked_identities (identity, blocked_at) SELECT identity, blocked_at FROM users WHERE id = $1
		ON CONFLICT DO NOTHING`, personID)
}

func (t pgTx) Erase(ctx context.Context, personID string, orgIDs []string) error {
	return errors.Join(
		t.exec(ctx, `DELETE FROM files WHERE user_id = $1 OR org_id = ANY($2)`, personID, orgIDs),
		t.exec(ctx, `DELETE FROM orgs WHERE id = ANY($1)`, orgIDs), // with their members and tokens
		t.exec(ctx, `UPDATE audit SET user_id = NULL, reason = '' WHERE user_id = $1`, personID),
		t.exec(ctx, `UPDATE audit SET actor_id = NULL WHERE actor_id = $1`, personID),
		t.exec(ctx, `DELETE FROM users WHERE id = $1`, personID), // with their places and credentials
	)
}

func (t pgTx) Audit(ctx context.Context, e standing.Event) error {
	if e.Action == standing.Erased {
		e.PersonID = ""
	}
	return t.exec(ctx, `INSERT INTO audit (action, actor_id, user_id, reason) VALUES ($1, nullif($2, ''), nullif($3, ''), $4)`,
		string(e.Action), e.ActorID, e.PersonID, e.Reason)
}
