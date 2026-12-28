package projecttest_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/more-than-code/product-kit/server/org"
	"github.com/more-than-code/product-kit/server/pgdb/pgtest"
	"github.com/more-than-code/product-kit/server/project"
	"github.com/more-than-code/product-kit/server/project/projecttest"
	"github.com/more-than-code/product-kit/server/token"
)

func TestMemStore(t *testing.T) {
	for name, offers := range map[string][]string{"all": nil, "view only": {project.Private, project.OrgView}} {
		t.Run(name, func(t *testing.T) {
			m := &projecttest.MemStore{Offers: offers}
			projecttest.Run(t, projecttest.Harness{Store: m, Orgs: m.Orgs(), Offers: offers,
				Person:  func(*testing.T) string { return token.New("usr_") },
				JoinOrg: m.JoinOrg, NewProject: m.NewProject, Invite: m.Invite, MarkOutside: m.MarkOutside,
				Access: m.Access, List: m.List, Move: m.Move})
		})
	}
}

// TestPostgresStore runs the suite against the reference store below, so the races meet real locks.
func TestPostgresStore(t *testing.T) {
	pool := pgtest.Schema(t, pgtest.Config(t, "KIT_TEST_DATABASE_URL", nil))
	if _, err := pool.Exec(t.Context(), schema); err != nil {
		t.Fatal(err)
	}
	s := &pgStore{pool}
	insert := func(ctx context.Context, sql string, args ...any) error {
		_, err := pool.Exec(ctx, sql, args...)
		return err
	}
	projecttest.Run(t, projecttest.Harness{
		Store: s, Orgs: pgOrgs{pool}, Access: s.Access, List: s.List, Move: s.Move,
		Person: func(t *testing.T) string {
			id := token.New("usr_")
			if err := insert(t.Context(), `INSERT INTO users (id) VALUES ($1)`, id); err != nil {
				t.Fatal(err)
			}
			return id
		},
		JoinOrg: func(ctx context.Context, orgID, personID, role string) error {
			return insert(ctx, `INSERT INTO org_members (org_id, user_id, role) VALUES ($1, $2, $3)`, orgID, personID, role)
		},
		NewProject: func(ctx context.Context, orgID, _ string) (string, error) {
			id := token.New("prj_")
			return id, insert(ctx, `INSERT INTO projects (id, org_id) VALUES ($1, $2)`, id, orgID)
		},
		Invite: func(ctx context.Context, fromID, projectID, role string) (string, error) {
			id := token.New("inv_")
			return id, insert(ctx, `INSERT INTO project_invites (id, project_id, from_id, role) VALUES ($1, $2, $3, $4)`, id, projectID, fromID, role)
		},
		MarkOutside: func(ctx context.Context, projectID, personID, role string) error {
			return insert(ctx, `INSERT INTO project_members (project_id, user_id, role, outside) VALUES ($1, $2, $3, true)`, projectID, personID, role)
		},
	})
}

// The organizations are those of orgtest's reference store, without their names.
const schema = `
CREATE TABLE users (id text PRIMARY KEY);
CREATE TABLE orgs (
  id          text PRIMARY KEY,
  account_of  text UNIQUE REFERENCES users (id)
);
CREATE TABLE org_members (
  org_id  text NOT NULL REFERENCES orgs (id) ON DELETE CASCADE,
  user_id text NOT NULL REFERENCES users (id),
  role    text NOT NULL CHECK (role IN ('owner', 'admin', 'member')),
  PRIMARY KEY (org_id, user_id)
);
CREATE INDEX org_members_user ON org_members (user_id);
CREATE TABLE projects (
  id          text PRIMARY KEY,
  org_id      text NOT NULL REFERENCES orgs (id),
  visibility  text NOT NULL DEFAULT 'private' CHECK (visibility IN ('private', 'org_view', 'org_work'))
);
CREATE INDEX projects_org ON projects (org_id);
CREATE TABLE project_members (
  project_id  text NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
  user_id     text NOT NULL REFERENCES users (id),
  role        text NOT NULL CHECK (role IN ('admin', 'member', 'viewer')),
  -- Set by an operator, by hand. No statement of the product writes true.
  outside     boolean NOT NULL DEFAULT false,
  PRIMARY KEY (project_id, user_id)
);
CREATE INDEX project_members_user ON project_members (user_id);
CREATE TABLE project_invites (
  id          text PRIMARY KEY,
  project_id  text NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
  from_id     text NOT NULL REFERENCES users (id),
  role        text NOT NULL
);`

type pgStore struct{ pool *pgxpool.Pool }

// person reads what is stored about one person for one project.
func person(ctx context.Context, tx pgx.Tx, orgID, projectID, personID string) (p project.Person, err error) {
	err = tx.QueryRow(ctx, `SELECT
		coalesce((SELECT role FROM org_members WHERE org_id = $1 AND user_id = $3), ''),
		coalesce((SELECT role FROM project_members WHERE project_id = $2 AND user_id = $3), ''),
		coalesce((SELECT outside FROM project_members WHERE project_id = $2 AND user_id = $3), false)`,
		orgID, projectID, personID).Scan(&p.OrgRole, &p.ProjectRole, &p.Outside)
	return p, err
}

// lock locks the project's organization and then the project, and reads the Facts.
func lock(ctx context.Context, tx pgx.Tx, actorID, projectID, personID string) (orgID string, f project.Facts, err error) {
	f = project.Facts{ActorID: actorID, TargetID: personID}
	err = tx.QueryRow(ctx, `SELECT org_id FROM projects WHERE id = $1`, projectID).Scan(&orgID)
	if err == nil {
		err = tx.QueryRow(ctx, `SELECT coalesce(account_of, '') FROM orgs WHERE id = $1 FOR UPDATE`, orgID).Scan(&f.AccountOf)
	}
	if err == nil { // the project may have moved while this waited for the organization
		err = tx.QueryRow(ctx, `SELECT visibility FROM projects WHERE id = $1 AND org_id = $2 FOR UPDATE`, projectID, orgID).Scan(&f.Visibility)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return "", f, project.ErrNotFound
	} else if err != nil {
		return "", f, err
	}
	// Statements of their own: they must see what the last holder of the locks changed.
	if f.Actor, err = person(ctx, tx, orgID, projectID, actorID); err != nil {
		return "", f, err
	}
	f.Target, err = person(ctx, tx, orgID, projectID, personID)
	return orgID, f, err
}

// change asks allowed and, when it says yes, runs sql.
func (s *pgStore) change(ctx context.Context, actorID, projectID, personID string, allowed func(project.Facts) error, sql string, args ...any) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		_, f, err := lock(ctx, tx, actorID, projectID, personID)
		if err != nil {
			return err
		}
		if err := allowed(f); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, sql, args...)
		return err
	})
}

func (s *pgStore) Add(ctx context.Context, actorID, projectID, personID, role string) error {
	return s.change(ctx, actorID, projectID, personID, func(f project.Facts) error { return f.Add(role) },
		`INSERT INTO project_members (project_id, user_id, role) VALUES ($1, $2, $3)
			ON CONFLICT (project_id, user_id) DO UPDATE SET role = excluded.role, outside = false`, projectID, personID, role)
}

func (s *pgStore) SetRole(ctx context.Context, actorID, projectID, personID, role string) error {
	return s.change(ctx, actorID, projectID, personID, func(f project.Facts) error { return f.SetRole(role) },
		`UPDATE project_members SET role = $3 WHERE project_id = $1 AND user_id = $2`, projectID, personID, role)
}

func (s *pgStore) Remove(ctx context.Context, actorID, projectID, personID string) error {
	return s.change(ctx, actorID, projectID, personID, project.Facts.Remove,
		`DELETE FROM project_members WHERE project_id = $1 AND user_id = $2`, projectID, personID)
}

func (s *pgStore) SetVisibility(ctx context.Context, actorID, projectID, visibility string) error {
	return s.change(ctx, actorID, projectID, "", func(f project.Facts) error { return f.SetVisibility(visibility, project.Visibilities) },
		`UPDATE projects SET visibility = $2 WHERE id = $1`, projectID, visibility)
}

// Join settles an invitation by deleting it, so it works once.
func (s *pgStore) Join(ctx context.Context, personID, inviteID string) (projectID string, err error) {
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var from, invited string
		err := tx.QueryRow(ctx, `SELECT project_id, from_id, role FROM project_invites WHERE id = $1`, inviteID).Scan(&projectID, &from, &invited)
		if errors.Is(err, pgx.ErrNoRows) {
			return project.ErrInvite
		} else if err != nil {
			return err
		}
		orgID, f, err := lock(ctx, tx, from, projectID, personID)
		if errors.Is(err, project.ErrNotFound) {
			return project.ErrInvite
		} else if err != nil {
			return err
		}
		// Under the locks: somebody else may have used it, or a move revoked it, meanwhile.
		tag, err := tx.Exec(ctx, `DELETE FROM project_invites WHERE id = $1`, inviteID)
		if err != nil {
			return err
		} else if tag.RowsAffected() == 0 {
			return project.ErrInvite
		}
		orgRole, projectRole, err := f.Join(invited)
		if err != nil {
			return err // which also keeps the invitation
		}
		if _, err := tx.Exec(ctx, `INSERT INTO org_members (org_id, user_id, role) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`, orgID, personID, orgRole); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO project_members (project_id, user_id, role) VALUES ($1, $2, $3)
			ON CONFLICT (project_id, user_id) DO UPDATE SET role = excluded.role, outside = false`, projectID, personID, projectRole)
		return err
	})
	if err != nil {
		return "", err
	}
	return projectID, nil
}

func (s *pgStore) Access(ctx context.Context, personID, projectID string) (a project.Access, err error) {
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var orgID, visibility string
		err := tx.QueryRow(ctx, `SELECT org_id, visibility FROM projects WHERE id = $1`, projectID).Scan(&orgID, &visibility)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		} else if err != nil {
			return err
		}
		p, err := person(ctx, tx, orgID, projectID, personID)
		a = p.Access(visibility)
		return err
	})
	return a, err
}

// List reads the rows and lets Person.Access decide, so the rule is not written a second time in SQL.
func (s *pgStore) List(ctx context.Context, personID, orgID string) (ids []string, err error) {
	rows, err := s.pool.Query(ctx, `SELECT p.id, p.visibility, coalesce(o.role, ''), coalesce(m.role, ''), coalesce(m.outside, false)
		FROM projects p
		LEFT JOIN org_members o ON o.org_id = p.org_id AND o.user_id = $2
		LEFT JOIN project_members m ON m.project_id = p.id AND m.user_id = $2
		WHERE p.org_id = $1`, orgID, personID)
	if err != nil {
		return nil, err
	}
	var (
		id, visibility string
		p              project.Person
	)
	_, err = pgx.ForEachRow(rows, []any{&id, &visibility, &p.OrgRole, &p.ProjectRole, &p.Outside}, func() error {
		if p.Access(visibility).Role != "" {
			ids = append(ids, id)
		}
		return nil
	})
	return ids, err
}

// Move is the part of a move that this suite checks; orgtest has the whole one.
func (s *pgStore) Move(ctx context.Context, m org.Move) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		for _, sql := range []string{
			`SELECT FROM orgs WHERE id IN ($1, $2) ORDER BY id FOR UPDATE`,
			`UPDATE projects SET org_id = $2, visibility = 'private' WHERE id = $3 AND org_id = $1`,
			`DELETE FROM project_members WHERE project_id = $3 AND $1 <> $2
				AND user_id NOT IN (SELECT user_id FROM org_members WHERE org_id = $2)`,
			`DELETE FROM project_invites WHERE project_id = $3 AND $1 <> $2`,
		} {
			args := []any{m.FromOrgID, m.ToOrgID, m.ProjectID}
			if sql[0] == 'S' {
				args = args[:2]
			}
			if _, err := tx.Exec(ctx, sql, args...); err != nil {
				return err
			}
		}
		return nil
	})
}

// pgOrgs is as much of an org.Store as this suite needs; orgtest has the whole one.
type pgOrgs struct{ pool *pgxpool.Pool }

func (s pgOrgs) insert(ctx context.Context, personID string, accountOf *string) (string, error) {
	id := token.New("org_")
	_, err := s.pool.Exec(ctx, `WITH o AS (INSERT INTO orgs (id, account_of) VALUES ($1, $3) RETURNING id)
		INSERT INTO org_members (org_id, user_id, role) SELECT id, $2, 'owner' FROM o`, id, personID, accountOf)
	return id, err
}

func (s pgOrgs) Account(ctx context.Context, personID, _ string) (string, error) {
	return s.insert(ctx, personID, &personID)
}

func (s pgOrgs) Create(ctx context.Context, personID, _ string) (string, error) {
	return s.insert(ctx, personID, nil)
}

func (s pgOrgs) change(ctx context.Context, actorID, orgID, personID string, allowed func(org.Facts) error, f func(pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT FROM orgs WHERE id = $1 FOR UPDATE`, orgID); err != nil {
			return err
		}
		facts := org.Facts{ActorID: actorID, TargetID: personID}
		if err := tx.QueryRow(ctx, `SELECT coalesce(max(role) FILTER (WHERE user_id = $2), ''),
			coalesce(max(role) FILTER (WHERE user_id = $3), ''), count(*) FILTER (WHERE role = 'owner')
			FROM org_members WHERE org_id = $1`, orgID, actorID, personID).Scan(&facts.ActorRole, &facts.TargetRole, &facts.Owners); err != nil {
			return err
		}
		if err := allowed(facts); err != nil {
			return err
		}
		return f(tx)
	})
}

func (s pgOrgs) SetRole(ctx context.Context, actorID, orgID, personID, role string) error {
	return s.change(ctx, actorID, orgID, personID, func(f org.Facts) error { return f.SetRole(role) }, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE org_members SET role = $3 WHERE org_id = $1 AND user_id = $2`, orgID, personID, role)
		return err
	})
}

// Remove ends the person's project roles in the same transaction.
func (s pgOrgs) Remove(ctx context.Context, actorID, orgID, personID string) error {
	return s.change(ctx, actorID, orgID, personID, org.Facts.Remove, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM project_members WHERE user_id = $2
			AND project_id IN (SELECT id FROM projects WHERE org_id = $1)`, orgID, personID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `DELETE FROM org_members WHERE org_id = $1 AND user_id = $2`, orgID, personID)
		return err
	})
}
