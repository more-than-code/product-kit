package orgtest_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/more-than-code/product-kit/server/org"
	"github.com/more-than-code/product-kit/server/org/orgtest"
	"github.com/more-than-code/product-kit/server/pgdb/pgtest"
	"github.com/more-than-code/product-kit/server/token"
)

func TestMemMove(t *testing.T) {
	m := &orgtest.MemStore{}
	orgtest.RunMove(t, orgtest.MoveHarness{Store: m, Person: func(*testing.T) string { return token.New("usr_") },
		NewOrg: func(ctx context.Context, personID string) (string, error) {
			return m.Create(ctx, personID, "t-"+token.HashHex(token.New(""))[:20])
		},
		Join: m.Join, NewProject: m.NewProject, ProjectOrg: m.ProjectOrg, Block: m.Block,
		AddPerson: m.AddPerson, Invite: m.Invite, Access: m.Access, Audited: m.Audited})
}

// moveSchema is beside schema in orgtest_test.go: what a product with projects might have. runs stands
// for its own rows that store the organization beside the project.
const moveSchema = `
CREATE TABLE projects (
  id     text PRIMARY KEY,
  org_id text NOT NULL REFERENCES orgs (id),
  name   text NOT NULL,
  UNIQUE (org_id, name)
);
CREATE TABLE runs (
  id         text PRIMARY KEY,
  org_id     text NOT NULL REFERENCES orgs (id),
  project_id text NOT NULL REFERENCES projects (id),
  running    boolean NOT NULL
);
CREATE TABLE project_members (
  project_id text NOT NULL REFERENCES projects (id),
  user_id    text NOT NULL REFERENCES users (id),
  PRIMARY KEY (project_id, user_id)
);
CREATE TABLE project_invites (
  id         text PRIMARY KEY,
  project_id text NOT NULL REFERENCES projects (id),
  revoked_at timestamptz
);
CREATE TABLE audit_log (
  org_id text NOT NULL, project_id text NOT NULL, actor_id text NOT NULL, action text NOT NULL,
  at timestamptz NOT NULL DEFAULT now()
);`

func TestPostgresMove(t *testing.T) {
	pool := pgtest.Schema(t, pgtest.Config(t, "KIT_TEST_DATABASE_URL", nil))
	if _, err := pool.Exec(t.Context(), schema+moveSchema); err != nil {
		t.Fatal(err)
	}
	exec := func(ctx context.Context, sql string, args ...any) error {
		_, err := pool.Exec(ctx, sql, args...)
		return err
	}
	orgtest.RunMove(t, orgtest.MoveHarness{
		Store: pgMoves{pool},
		Person: func(t *testing.T) string {
			id := token.New("usr_")
			if err := exec(t.Context(), `INSERT INTO users (id) VALUES ($1)`, id); err != nil {
				t.Fatal(err)
			}
			return id
		},
		NewOrg: func(ctx context.Context, personID string) (string, error) {
			return (&pgStore{pool}).Create(ctx, personID, "t-"+token.HashHex(token.New(""))[:20])
		},
		Join: func(ctx context.Context, orgID, personID, role string) error {
			return exec(ctx, `INSERT INTO org_members (org_id, user_id, role) VALUES ($1, $2, $3)`, orgID, personID, role)
		},
		NewProject: func(ctx context.Context, orgID, name string) (string, error) {
			id := token.New("prj_")
			return id, pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
				// The unique key alone would do for the name; the lock is the rule for every product.
				if _, err := tx.Exec(ctx, `SELECT 1 FROM orgs WHERE id = $1 FOR UPDATE`, orgID); err != nil {
					return err
				}
				if _, err := tx.Exec(ctx, `INSERT INTO projects (id, org_id, name) VALUES ($1, $2, $3)`, id, orgID, name); err != nil {
					return err
				}
				_, err := tx.Exec(ctx, `INSERT INTO runs (id, org_id, project_id, running) VALUES ($1, $2, $3, false)`, token.New("run_"), orgID, id)
				return err
			})
		},
		ProjectOrg: func(ctx context.Context, projectID string) (orgID string, err error) {
			// No rows, and so an error, when a run was left behind.
			err = pool.QueryRow(ctx, `SELECT org_id FROM projects p WHERE id = $1
				AND NOT EXISTS (SELECT 1 FROM runs r WHERE r.project_id = p.id AND r.org_id <> p.org_id)`, projectID).Scan(&orgID)
			return orgID, err
		},
		Block: func(ctx context.Context, projectID string) error {
			return exec(ctx, `UPDATE runs SET running = true WHERE project_id = $1`, projectID)
		},
		AddPerson: func(ctx context.Context, projectID, personID string) error {
			return exec(ctx, `INSERT INTO project_members (project_id, user_id) VALUES ($1, $2)`, projectID, personID)
		},
		Invite: func(ctx context.Context, projectID string) error {
			return exec(ctx, `INSERT INTO project_invites (id, project_id) VALUES ($1, $2)`, token.New("inv_"), projectID)
		},
		Access: func(ctx context.Context, projectID string) (people, invites int, err error) {
			err = pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM project_members WHERE project_id = $1),
				(SELECT count(*) FROM project_invites WHERE project_id = $1 AND revoked_at IS NULL)`, projectID).Scan(&people, &invites)
			return people, invites, err
		},
		Audited: func(ctx context.Context, orgID, projectID string) (n int, err error) {
			err = pool.QueryRow(ctx, `SELECT count(*) FROM audit_log WHERE org_id = $1 AND project_id = $2 AND action = 'project.move'`, orgID, projectID).Scan(&n)
			return n, err
		},
	})
}

// pgMoves is a reference org.MoveStore.
type pgMoves struct{ pool *pgxpool.Pool }

func (s pgMoves) MoveTx(ctx context.Context, f func(org.MoveTx) error) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error { return f(pgMove{tx}) })
}

type pgMove struct{ tx pgx.Tx }

func (t pgMove) Lock(ctx context.Context, m org.Move) (f org.MoveFacts, err error) {
	for _, lock := range []struct {
		sql  string
		args []any
	}{
		{`SELECT 1 FROM orgs WHERE id = ANY ($1) ORDER BY id FOR UPDATE`, []any{[]string{m.FromOrgID, m.ToOrgID}}},
		{`SELECT 1 FROM projects WHERE id = $1 FOR UPDATE`, []any{m.ProjectID}},
	} {
		if _, err := t.tx.Exec(ctx, lock.sql, lock.args...); err != nil {
			return f, err
		}
	}
	// A statement of its own: it must see what the last holder of the locks changed.
	err = t.tx.QueryRow(ctx, `SELECT
		coalesce((SELECT role FROM org_members WHERE org_id = $1 AND user_id = $3), ''),
		coalesce((SELECT role FROM org_members WHERE org_id = $2 AND user_id = $3), ''),
		EXISTS (SELECT 1 FROM projects WHERE id = $4 AND org_id = $1)`,
		m.FromOrgID, m.ToOrgID, m.PersonID, m.ProjectID).Scan(&f.FromRole, &f.ToRole, &f.InFrom)
	return f, err
}

func (t pgMove) Blockers(ctx context.Context, m org.Move) (b org.Blockers, err error) {
	var running int
	err = t.tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM runs WHERE project_id = $1 AND running),
		EXISTS (SELECT 1 FROM projects t JOIN projects p ON p.name = t.name WHERE p.id = $1 AND t.org_id = $2)`,
		m.ProjectID, m.ToOrgID).Scan(&running, &b.NameTaken)
	b.Counts = map[string]int{"runs": running}
	return b, err
}

func (t pgMove) Leaving(ctx context.Context, m org.Move) (l org.Leaving, err error) {
	err = t.tx.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM (SELECT user_id FROM org_members WHERE org_id = $1
			UNION SELECT user_id FROM project_members WHERE project_id = $3
			EXCEPT SELECT user_id FROM org_members WHERE org_id = $2) lost),
		(SELECT count(*) FROM project_invites WHERE project_id = $3 AND revoked_at IS NULL)`,
		m.FromOrgID, m.ToOrgID, m.ProjectID).Scan(&l.People, &l.Invites)
	return l, err
}

func (t pgMove) Rewrite(ctx context.Context, m org.Move) ([]org.Warning, error) {
	for _, s := range []struct {
		sql  string
		args []any
	}{
		{`UPDATE projects SET org_id = $2 WHERE id = $1`, []any{m.ProjectID, m.ToOrgID}},
		{`UPDATE runs SET org_id = $2 WHERE project_id = $1`, []any{m.ProjectID, m.ToOrgID}},
		{`DELETE FROM project_members WHERE project_id = $1`, []any{m.ProjectID}},
		{`UPDATE project_invites SET revoked_at = now() WHERE project_id = $1 AND revoked_at IS NULL`, []any{m.ProjectID}},
	} {
		if _, err := t.tx.Exec(ctx, s.sql, s.args...); err != nil {
			return nil, err
		}
	}
	return nil, nil
}

func (t pgMove) Audit(ctx context.Context, m org.Move, orgID string) error {
	_, err := t.tx.Exec(ctx, `INSERT INTO audit_log (org_id, project_id, actor_id, action) VALUES ($1, $2, $3, 'project.move')`,
		orgID, m.ProjectID, m.PersonID)
	return err
}
