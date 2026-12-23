package operatortest_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/more-than-code/product-kit/server/operator/operatortest"
	"github.com/more-than-code/product-kit/server/pgdb/pgtest"
	"github.com/more-than-code/product-kit/server/token"
)

func TestMemStore(t *testing.T) {
	m := &operatortest.MemStore{}
	operatortest.Run(t, operatortest.Harness{
		Store: m, Person: func(*testing.T) string { return m.NewPerson() },
		NoPerson: "usr_nobody", TakeAway: m.TakeAway,
	})
}

// TestPostgresStore runs the suite against the reference store below.
func TestPostgresStore(t *testing.T) {
	pool := pgtest.Schema(t, pgtest.Config(t, "KIT_TEST_DATABASE_URL", nil))
	if _, err := pool.Exec(t.Context(), schema); err != nil {
		t.Fatal(err)
	}
	operatortest.Run(t, operatortest.Harness{
		Store: &pgStore{pool},
		Person: func(t *testing.T) string {
			id := token.New("usr_")
			if _, err := pool.Exec(t.Context(), `INSERT INTO users (id) VALUES ($1)`, id); err != nil {
				t.Fatal(err)
			}
			return id
		},
		NoPerson: "usr_nobody",
		TakeAway: func(ctx context.Context, personID string) error {
			_, err := pool.Exec(ctx, `UPDATE users SET is_operator = false WHERE id = $1`, personID)
			return err
		},
	})
}

const schema = `
CREATE TABLE users (
  id          text PRIMARY KEY,
  is_operator boolean -- NULL: nobody decided; false: taken away, and signing in does not give it back
);`

type pgStore struct{ pool *pgxpool.Pool }

func (s *pgStore) Grant(ctx context.Context, personID string) (is bool, err error) {
	err = s.pool.QueryRow(ctx, `UPDATE users SET is_operator = COALESCE(is_operator, true) WHERE id = $1 RETURNING is_operator`, personID).Scan(&is)
	return is, nobody(err)
}

func (s *pgStore) Is(ctx context.Context, personID string) (is bool, err error) {
	err = s.pool.QueryRow(ctx, `SELECT COALESCE(is_operator, false) FROM users WHERE id = $1`, personID).Scan(&is)
	return is, nobody(err)
}

func nobody(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	return err
}
