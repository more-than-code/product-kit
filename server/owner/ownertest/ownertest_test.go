package ownertest_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/more-than-code/product-kit/server/owner/ownertest"
	"github.com/more-than-code/product-kit/server/pgdb/pgtest"
	"github.com/more-than-code/product-kit/server/token"
)

func TestMem(t *testing.T) {
	m := &ownertest.Mem{}
	ownertest.Run(t, ownertest.Harness{
		Lookup: m.IsOwner, Account: func(*testing.T) string { return m.NewAccount() },
		NoAccount: "usr_nobody", Set: m.Set, Clear: m.Clear,
	})
}

// TestPostgres runs the suite against the reference column and lookup below.
func TestPostgres(t *testing.T) {
	pool := pgtest.Schema(t, pgtest.Config(t, "KIT_TEST_DATABASE_URL", nil))
	exec := func(ctx context.Context, sql string, args ...any) error {
		_, err := pool.Exec(ctx, sql, args...)
		return err
	}
	if err := exec(t.Context(), schema); err != nil {
		t.Fatal(err)
	}
	ownertest.Run(t, ownertest.Harness{
		Lookup: isOwner(pool),
		Account: func(t *testing.T) string {
			id := token.New("usr_")
			if err := exec(t.Context(), `INSERT INTO users (id) VALUES ($1)`, id); err != nil {
				t.Fatal(err)
			}
			return id
		},
		NoAccount: "usr_nobody",
		Set: func(ctx context.Context, accountID string) error {
			return exec(ctx, `UPDATE users SET is_owner = true WHERE id = $1`, accountID)
		},
		Clear: func(ctx context.Context) error {
			return exec(ctx, `UPDATE users SET is_owner = false WHERE is_owner`)
		},
	})
}

// The index holds the rows where is_owner is true, so it has room for one. SQLite reads the same SQL.
const schema = `
CREATE TABLE users (
  id       text PRIMARY KEY,
  is_owner boolean NOT NULL DEFAULT false -- the product's owner; set by hand in SQL, never by the server
);
CREATE UNIQUE INDEX users_one_owner ON users (is_owner) WHERE is_owner;`

func isOwner(pool *pgxpool.Pool) func(context.Context, string) (bool, error) {
	return func(ctx context.Context, accountID string) (is bool, err error) {
		err = pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE id = $1 AND is_owner)`, accountID).Scan(&is)
		return is, err
	}
}
