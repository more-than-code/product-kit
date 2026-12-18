// Package pgtest gives a product's database tests a pool built the way production builds its own,
// so the tests run in production's exec mode and catch what only that mode refuses (a []byte
// bound to jsonb through a transaction pooler, see server/pgdb). Import it from tests only.
package pgtest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/more-than-code/product-kit/server/pgdb"
)

// Open builds a pool config from a database URL. Pass the product's own production function
// (the one its server calls), so the mode, caches and runtime parameters are production's and only
// the address is the test's.
type Open func(url string) (*pgxpool.Config, error)

// Config is the config for the test database whose URL is in the environment variable envVar.
// Without it the test is skipped; a skip is not a pass, so CI must set it. A nil open parses the
// URL and applies pgdb.Pooler, the strictest mode, so a product that has not said otherwise tests
// as a pooled production would run. The default open never echoes the URL in an error.
func Config(t testing.TB, envVar string, open Open) *pgxpool.Config {
	t.Helper()
	url := strings.TrimSpace(os.Getenv(envVar))
	if url == "" {
		t.Skip("not run: " + envVar + " is not set")
	}
	if open == nil {
		open = poolerOpen
	}
	cfg, err := open(url)
	if err != nil {
		t.Fatalf("pgtest: %s: config: %v", envVar, err)
	}
	return cfg
}

var errParse = errors.New("the URL could not be parsed")

func poolerOpen(url string) (*pgxpool.Config, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, errParse
	}
	pgdb.Pooler(cfg.ConnConfig)
	return cfg, nil
}

// Schema creates a fresh schema with a random name in the database cfg points at, and returns a
// pool on a copy of cfg whose search_path is that schema (everything else kept, the exec mode
// too). The schema is dropped, with everything in it, when the test ends. The product applies
// its own migrations to the returned pool.
func Schema(t testing.TB, cfg *pgxpool.Config) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	name := "kit_test_" + hex.EncodeToString(b)
	admin, err := pgx.ConnectConfig(ctx, cfg.ConnConfig.Copy())
	if err != nil {
		t.Fatalf("pgtest: connect: %v", err)
	}
	ident := pgx.Identifier{name}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+ident); err != nil {
		_ = admin.Close(ctx)
		t.Fatalf("pgtest: create schema: %v", err)
	}
	t.Cleanup(func() {
		_, _ = admin.Exec(context.Background(), "DROP SCHEMA "+ident+" CASCADE")
		_ = admin.Close(context.Background())
	})
	pc := cfg.Copy()
	pc.ConnConfig.RuntimeParams["search_path"] = name
	pool, err := pgxpool.NewWithConfig(ctx, pc)
	if err != nil {
		t.Fatalf("pgtest: pool: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}
