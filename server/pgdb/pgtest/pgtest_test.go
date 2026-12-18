package pgtest_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/more-than-code/product-kit/server/pgdb"
	"github.com/more-than-code/product-kit/server/pgdb/pgtest"
)

const envVar = "KIT_TEST_DATABASE_URL"

func TestConfigDefaultsToPooler(t *testing.T) {
	cfg := pgtest.Config(t, envVar, nil)
	cc := cfg.ConnConfig
	if cc.DefaultQueryExecMode != pgdb.PoolerMode || cc.StatementCacheCapacity != 0 || cc.DescriptionCacheCapacity != 0 {
		t.Fatalf("mode %v, caches %d/%d", cc.DefaultQueryExecMode, cc.StatementCacheCapacity, cc.DescriptionCacheCapacity)
	}
}

func TestConfigUsesProductOpen(t *testing.T) {
	var got string
	cfg := pgtest.Config(t, envVar, func(url string) (*pgxpool.Config, error) {
		got = url
		c, err := pgxpool.ParseConfig(url)
		if err != nil {
			return nil, err
		}
		c.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
		c.ConnConfig.RuntimeParams["application_name"] = "product"
		return c, nil
	})
	if got == "" || cfg.ConnConfig.DefaultQueryExecMode != pgx.QueryExecModeSimpleProtocol {
		t.Fatalf("open not used: url %q, mode %v", got, cfg.ConnConfig.DefaultQueryExecMode)
	}
	// Schema keeps the product's settings and only sets search_path.
	pool := pgtest.Schema(t, cfg)
	var app string
	if err := pool.QueryRow(context.Background(), `SELECT current_setting('application_name')`).Scan(&app); err != nil || app != "product" {
		t.Fatalf("application_name = %q, %v", app, err)
	}
	if cfg.ConnConfig.RuntimeParams["search_path"] != "" {
		t.Fatal("Schema changed the caller's config")
	}
}

func TestSchemaIsFreshAndDropped(t *testing.T) {
	cfg := pgtest.Config(t, envVar, nil)
	var name string
	t.Run("use", func(t *testing.T) {
		pool := pgtest.Schema(t, cfg)
		ctx := context.Background()
		if err := pool.QueryRow(ctx, `SELECT current_schema()`).Scan(&name); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `CREATE TABLE t (id int)`); err != nil {
			t.Fatal(err)
		}
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM t`).Scan(&n); err != nil || n != 0 {
			t.Fatalf("fresh table: %d rows, %v", n, err)
		}
	})
	if name == "" {
		t.Fatal("no schema")
	}
	conn, err := pgx.ConnectConfig(context.Background(), cfg.ConnConfig)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(context.Background())
	var exists bool
	if err := conn.QueryRow(context.Background(), `SELECT EXISTS (SELECT 1 FROM pg_namespace WHERE nspname = $1)`, name).Scan(&exists); err != nil || exists {
		t.Fatalf("schema %s still exists after the test (%v)", name, err)
	}
}
