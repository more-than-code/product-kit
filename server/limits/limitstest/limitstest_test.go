package limitstest_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/more-than-code/product-kit/server/limits"
	"github.com/more-than-code/product-kit/server/limits/limitstest"
	"github.com/more-than-code/product-kit/server/pgdb/pgtest"
	"github.com/more-than-code/product-kit/server/token"
)

func list(t *testing.T) *limits.Limits {
	t.Helper()
	l, err := limits.New(limits.Config{Limits: []limits.Limit{
		{Code: "records_day", Max: 1000, Operator: 5000, Daily: true, What: "records a day", Help: "try again after midnight UTC"},
		{Code: "projects", Max: 20, Operator: 200, What: "projects", Help: "delete one first"},
		{Code: "file_bytes", Max: 50 << 20, Operator: 50 << 20, What: "files", Help: "delete some first"},
		{Code: "one", Max: 1, Operator: 1, What: "ones", Help: "delete it first"},
		{Code: "free", Max: limits.None, Operator: limits.None, What: "free things", Help: "nothing to do"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestMem(t *testing.T) { limitstest.Run(t, (&limitstest.Mem{Limits: list(t)}).Harness()) }

// TestPostgres runs the suite against the reference product below, so the races meet a real lock.
func TestPostgres(t *testing.T) {
	pool := pgtest.Schema(t, pgtest.Config(t, "KIT_TEST_DATABASE_URL", nil))
	if _, err := pool.Exec(t.Context(), schema); err != nil {
		t.Fatal(err)
	}
	p := &product{pool: pool, limits: list(t)}
	limitstest.Run(t, limitstest.Harness{
		Limits: p.limits, Counter: counter{pool},
		Account: func(*testing.T) string { return token.New("usr_") },
		Fill: func(ctx context.Context, account, code string, n int64) error {
			_, err := pool.Exec(ctx, `INSERT INTO things (account, code, amount) VALUES ($1, $2, $3)`, account, code, n)
			return err
		},
		Add: p.add,
	})
}

const schema = `
CREATE TABLE things (
  account    text        NOT NULL,
  code       text        NOT NULL,
  amount     bigint      NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX things_account ON things (account);`

type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// counter is a real product's shape: one query with a column for each limit.
type counter struct{ q querier }

func (c counter) Used(ctx context.Context, account string, day time.Time) (map[string]int64, error) {
	var today, projects, bytes, ones, free int64
	err := c.q.QueryRow(ctx, `SELECT
		coalesce(sum(amount) FILTER (WHERE code = 'records_day' AND created_at >= $2 AND created_at < $2 + interval '1 day'), 0)::bigint,
		coalesce(sum(amount) FILTER (WHERE code = 'projects'), 0)::bigint,
		coalesce(sum(amount) FILTER (WHERE code = 'file_bytes'), 0)::bigint,
		coalesce(sum(amount) FILTER (WHERE code = 'one'), 0)::bigint,
		coalesce(sum(amount) FILTER (WHERE code = 'free'), 0)::bigint
		FROM things WHERE account = $1`, account, day).Scan(&today, &projects, &bytes, &ones, &free)
	return map[string]int64{"records_day": today, "projects": projects, "file_bytes": bytes, "one": ones, "free": free}, err
}

type store struct {
	counter
	tx pgx.Tx
}

func (s store) Lock(ctx context.Context, account string) error {
	_, err := s.tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('limits:' || $1::text, 0))`, account)
	return err
}

type product struct {
	pool   *pgxpool.Pool
	limits *limits.Limits
}

func (p *product) add(ctx context.Context, account, code string) error {
	// Read committed, whatever the database's default (limits.Store).
	return pgx.BeginTxFunc(ctx, p.pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		_, err := p.limits.Room(ctx, store{counter{tx}, tx}, limits.Request{Account: account, By: account, Code: code, Add: 1})
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO things (account, code, amount) VALUES ($1, $2, 1)`, account, code)
		return err
	})
}
