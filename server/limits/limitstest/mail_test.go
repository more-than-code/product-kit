package limitstest_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/more-than-code/product-kit/server/limits"
	"github.com/more-than-code/product-kit/server/limits/limitstest"
	"github.com/more-than-code/product-kit/server/pgdb/pgtest"
	"github.com/more-than-code/product-kit/server/token"
)

func newAccount(*testing.T) string { return token.New("usr_") }

func TestMemMails(t *testing.T) { limitstest.RunMails(t, &limitstest.MemMails{}, newAccount) }

// TestPostgresMails runs the suite against the store the README shows.
func TestPostgresMails(t *testing.T) {
	pool := pgtest.Schema(t, pgtest.Config(t, "KIT_TEST_DATABASE_URL", nil))
	if _, err := pool.Exec(t.Context(), mailSchema); err != nil {
		t.Fatal(err)
	}
	limitstest.RunMails(t, mailStore{pool}, newAccount)
}

const mailSchema = `
CREATE TABLE limit_mails (
  account text        NOT NULL, -- '' for the server's own
  code    text        NOT NULL,
  level   text        NOT NULL,
  at      timestamptz NOT NULL,
  sent    boolean     NOT NULL,
  PRIMARY KEY (account, code)
);`

type mailStore struct{ pool *pgxpool.Pool }

func (s mailStore) Mailed(ctx context.Context, account string) (map[string]limits.Mailed, error) {
	rows, err := s.pool.Query(ctx, `SELECT code, level, at, sent FROM limit_mails WHERE account = $1`, account)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]limits.Mailed{}
	for rows.Next() {
		var code string
		var m limits.Mailed
		if err := rows.Scan(&code, &m.Level, &m.At, &m.Sent); err != nil {
			return nil, err
		}
		m.At = m.At.UTC()
		out[code] = m
	}
	return out, rows.Err()
}

func (s mailStore) Swap(ctx context.Context, account, code string, old, new limits.Mailed) (bool, error) {
	none := limits.Mailed{}
	sql, args := `UPDATE limit_mails SET level = $6, at = $7, sent = $8 WHERE account = $1 AND code = $2 AND level = $3 AND at = $4 AND sent = $5`,
		[]any{account, code, string(old.Level), old.At, old.Sent, string(new.Level), new.At, new.Sent}
	switch {
	case old == none:
		sql, args = `INSERT INTO limit_mails (account, code, level, at, sent) VALUES ($1, $2, $3, $4, $5) ON CONFLICT DO NOTHING`,
			[]any{account, code, string(new.Level), new.At, new.Sent}
	case new == none:
		sql, args = `DELETE FROM limit_mails WHERE account = $1 AND code = $2 AND level = $3 AND at = $4 AND sent = $5`, args[:5]
	}
	tag, err := s.pool.Exec(ctx, sql, args...)
	return tag.RowsAffected() == 1, err
}
