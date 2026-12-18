package pgdb_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/more-than-code/product-kit/server/pgdb"
	"github.com/more-than-code/product-kit/server/pgdb/pgtest"
)

// The kit's own database tests read this variable; CI sets it to a throwaway Postgres.
const envVar = "KIT_TEST_DATABASE_URL"

var modes = []pgx.QueryExecMode{
	pgx.QueryExecModeCacheStatement,
	pgx.QueryExecModeCacheDescribe,
	pgx.QueryExecModeDescribeExec,
	pgx.QueryExecModeExec,
	pgx.QueryExecModeSimpleProtocol,
}

func withMode(m pgx.QueryExecMode) pgtest.Open {
	return func(url string) (*pgxpool.Config, error) {
		cfg, err := pgxpool.ParseConfig(url)
		if err != nil {
			return nil, err
		}
		cfg.ConnConfig.DefaultQueryExecMode = m
		return cfg, nil
	}
}

// TestRawBytesFailOnlyInPoolerModes is the bug this package exists for (Briefed's CV Score,
// 2026-12): a []byte bound to jsonb works in pgx's default mode and fails with 22P02 in the modes a
// transaction pooler needs. A test pool in the default mode would never see it.
func TestRawBytesFailOnlyInPoolerModes(t *testing.T) {
	for _, m := range modes {
		t.Run(m.String(), func(t *testing.T) {
			pool := pgtest.Schema(t, pgtest.Config(t, envVar, withMode(m)))
			ctx := context.Background()
			mustExec(t, pool, `CREATE TABLE doc (j jsonb)`)
			_, err := pool.Exec(ctx, `INSERT INTO doc (j) VALUES ($1)`, []byte(`{"a":1}`))
			pooled := m == pgx.QueryExecModeExec || m == pgx.QueryExecModeSimpleProtocol
			var pe *pgconn.PgError
			switch {
			case pooled && !(errors.As(err, &pe) && pe.Code == "22P02"):
				t.Fatalf("[]byte into jsonb: err = %v, want 22P02", err)
			case !pooled && err != nil:
				t.Fatalf("[]byte into jsonb: %v", err)
			}
		})
	}
}

// TestJSONWorksInEveryMode: what pgdb.JSON returns reaches json and jsonb columns, bare or cast,
// in a comparison too, in all five exec modes.
func TestJSONWorksInEveryMode(t *testing.T) {
	inputs := []any{[]byte(`{"a":1,"b":"x"}`), json.RawMessage(`{"a":1,"b":"x"}`), `{"a":1,"b":"x"}`, map[string]any{"a": 1, "b": "x"}}
	for _, m := range modes {
		t.Run(m.String(), func(t *testing.T) {
			pool := pgtest.Schema(t, pgtest.Config(t, envVar, withMode(m)))
			ctx := context.Background()
			mustExec(t, pool, `CREATE TABLE doc (j jsonb, k json)`)
			for i, in := range inputs {
				arg, err := pgdb.JSON(in)
				if err != nil {
					t.Fatal(err)
				}
				for _, q := range []string{
					`INSERT INTO doc (j, k) VALUES ($1, $2)`,
					`INSERT INTO doc (j, k) SELECT $1::jsonb, $2::json WHERE true`,
				} {
					if _, err := pool.Exec(ctx, q, arg, arg); err != nil {
						t.Fatalf("input %d, %q: %v", i, q, err)
					}
				}
				var n int
				if err := pool.QueryRow(ctx, `SELECT count(*) FROM doc WHERE j @> $1 AND k::jsonb = j`, arg).Scan(&n); err != nil {
					t.Fatalf("input %d, select: %v", i, err)
				}
				if want := 2 * (i + 1); n != want {
					t.Fatalf("input %d: %d rows match, want %d", i, n, want)
				}
			}
		})
	}
}

func mustExec(t *testing.T, pool *pgxpool.Pool, sql string) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql); err != nil {
		t.Fatal(err)
	}
}
