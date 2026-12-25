package pgdb_test

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"

	"github.com/more-than-code/product-kit/server/pgdb"
	"github.com/more-than-code/product-kit/server/pgdb/pgtest"
)

const base = "postgres://u:s3cret@127.0.0.1:5432/d"

type limits struct {
	max                   int32
	idle, lifetime, check time.Duration
}

func limitsOf(c *pgxpool.Config) limits {
	return limits{c.MaxConns, c.MaxConnIdleTime, c.MaxConnLifetime, c.HealthCheckPeriod}
}

func TestPoolConfigLimits(t *testing.T) {
	kit := limits{4, 30 * time.Second, 5 * time.Minute, 30 * time.Second}
	own := limits{9, 7 * time.Second, 2 * time.Minute, 11 * time.Second}
	const settings = "pool_max_conns=9&pool_max_conn_idle_time=7s&pool_max_conn_lifetime=2m&pool_health_check_period=11s"
	cases := []struct {
		name, url string
		o         pgdb.PoolOptions
		want      limits
	}{
		{"defaults", base, pgdb.PoolOptions{}, kit},
		{"defaults, pooler", base, pgdb.PoolOptions{Pooler: true}, kit},
		{"serverless", base, pgdb.PoolOptions{Serverless: true}, limits{1, time.Second, 5 * time.Minute, 30 * time.Second}},
		{"the URL wins", base + "?" + settings, pgdb.PoolOptions{}, own},
		{"the URL wins over serverless", base + "?" + settings, pgdb.PoolOptions{Pooler: true, Serverless: true}, own},
		{"one setting in the URL", base + "?pool_max_conns=3", pgdb.PoolOptions{}, limits{3, kit.idle, kit.lifetime, kit.check}},
		{"keyword string", "host=127.0.0.1 user=u dbname=d " + strings.ReplaceAll(settings, "&", " "), pgdb.PoolOptions{}, own},
		// pgx's own default, asked for by name, is still the URL's word.
		{"the URL asks for pgx's default", base + "?pool_max_conn_idle_time=30m&pool_max_conn_lifetime=1h&pool_health_check_period=1m", pgdb.PoolOptions{}, limits{4, 30 * time.Minute, time.Hour, time.Minute}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cfg, err := pgdb.PoolConfig(c.url, c.o)
			if err != nil {
				t.Fatal(err)
			}
			if got := limitsOf(cfg); got != c.want {
				t.Errorf("limits %+v, want %+v", got, c.want)
			}
			if cfg.MinConns != 0 || cfg.MinIdleConns != 0 {
				t.Errorf("keeps %d/%d connections open, want none", cfg.MinConns, cfg.MinIdleConns)
			}
			for k := range cfg.ConnConfig.RuntimeParams {
				if strings.HasPrefix(k, "pool_") {
					t.Errorf("%s would be sent to Postgres", k)
				}
			}
			if pooled := cfg.ConnConfig.DefaultQueryExecMode == pgdb.PoolerMode; pooled != c.o.Pooler {
				t.Errorf("pooler mode %v, want %v", pooled, c.o.Pooler)
			}
		})
	}
}

func TestPoolConfigJIT(t *testing.T) {
	cases := []struct {
		name, url string
		o         pgdb.PoolOptions
		want      string // "" is not sent
	}{
		{"off on a direct connection", base, pgdb.PoolOptions{}, "off"},
		{"off for a direct function", base, pgdb.PoolOptions{Serverless: true}, "off"},
		{"not sent through a pooler", base, pgdb.PoolOptions{Pooler: true}, ""},
		{"kept", base, pgdb.PoolOptions{KeepJIT: true}, ""},
		{"the URL wins", base + "?jit=on", pgdb.PoolOptions{}, "on"},
		{"the URL's options win", base + "?options=-c%20jit%3Don", pgdb.PoolOptions{}, ""},
		{"other options", base + "?options=-c%20work_mem%3D4MB", pgdb.PoolOptions{}, "off"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cfg, err := pgdb.PoolConfig(c.url, c.o)
			if err != nil {
				t.Fatal(err)
			}
			if got := cfg.ConnConfig.RuntimeParams["jit"]; got != c.want {
				t.Errorf("jit = %q, want %q", got, c.want)
			}
		})
	}
}

// TestPoolErrorsNameTheSettingOnly: a wrong URL stops the server with an error that is safe to log.
func TestPoolErrorsNameTheSettingOnly(t *testing.T) {
	cases := []struct{ url, want string }{
		{"postgres://u:s3cret@127.0.0.1:port/d", "could not be parsed"},
		{base + "?pool_max_conns=many", "pool_ setting"},
		{base + "?pool_max_conns=0", "pool_ setting"},
		{base + "?pool_max_conn_idle_time=0", "pool_max_conn_idle_time"},
		{base + "?pool_max_conn_lifetime=0s", "pool_max_conn_lifetime"},
		{base + "?pool_health_check_period=-1s", "pool_health_check_period"},
	}
	for _, c := range cases {
		_, err := pgdb.PoolConfig(c.url, pgdb.PoolOptions{})
		_, sqlErr := pgdb.SQLLimits(c.url, pgdb.PoolOptions{})
		for _, err := range []error{err, sqlErr} {
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("%s: error %v, want one with %q", c.want, err, c.want)
			} else if strings.Contains(err.Error(), "s3cret") || strings.Contains(err.Error(), "127.0.0.1") {
				t.Errorf("the error holds a part of the URL: %v", err)
			}
		}
	}
	for _, s := range []string{"pool_min_conns=1", "pool_min_idle_conns=1", "pool_max_conn_lifetime_jitter=1s"} {
		if _, err := pgdb.SQLLimits(base+"?"+s, pgdb.PoolOptions{}); err == nil {
			t.Errorf("SQLLimits took %s, which database/sql cannot keep", s)
		}
	}
}

func testURL(t *testing.T) string {
	t.Helper()
	url := os.Getenv(envVar)
	if url == "" {
		t.Skip("not run: " + envVar + " is not set")
	}
	return url
}

// with adds settings to the test database's URL.
func with(url, settings string) string {
	if strings.Contains(url, "?") {
		return url + "&" + settings
	}
	return url + "?" + settings
}

func openSQL(t *testing.T, url string, o pgdb.PoolOptions) *sql.DB {
	t.Helper()
	l, err := pgdb.SQLLimits(url, o)
	if err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("pgx", l.DSN)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close(); stdlib.UnregisterConnConfig(l.DSN) })
	l.Apply(db)
	return db
}

func openPool(t *testing.T, url string, o pgdb.PoolOptions) *pgxpool.Pool {
	t.Helper()
	cfg, err := pgdb.PoolConfig(url, o)
	if err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// TestJITOnServer reads the setting back from Postgres, over both libraries.
func TestJITOnServer(t *testing.T) {
	url := testURL(t)
	for _, c := range []struct {
		name, url string
		o         pgdb.PoolOptions
		want      string
	}{
		{"default", url, pgdb.PoolOptions{}, "off"},
		{"kept", url, pgdb.PoolOptions{KeepJIT: true}, "on"},
		{"pooler", url, pgdb.PoolOptions{Pooler: true}, "on"},
		{"options in the URL", with(url, "options=-c%20jit%3Don"), pgdb.PoolOptions{}, "on"},
	} {
		t.Run(c.name, func(t *testing.T) {
			var got string
			if err := openPool(t, c.url, c.o).QueryRow(context.Background(), `SHOW jit`).Scan(&got); err != nil || got != c.want {
				t.Errorf("pgxpool: jit = %q, %v; want %q", got, err, c.want)
			}
			if err := openSQL(t, c.url, c.o).QueryRow(`SHOW jit`).Scan(&got); err != nil || got != c.want {
				t.Errorf("database/sql: jit = %q, %v; want %q", got, err, c.want)
			}
		})
	}
}

// TestPoolWaitsAtItsMaximum: past the maximum a request waits, and Stat says so the same way for
// both libraries. Opening a connection is not a wait.
func TestPoolWaitsAtItsMaximum(t *testing.T) {
	url := with(testURL(t), "pool_max_conns=2")
	ctx := context.Background()
	pool, db := openPool(t, url, pgdb.PoolOptions{}), openSQL(t, url, pgdb.PoolOptions{})
	for _, c := range []struct {
		name string
		hold func(ctx context.Context) (release func(), err error)
		stat func() pgdb.Stats
	}{
		{"pgxpool", func(ctx context.Context) (func(), error) {
			conn, err := pool.Acquire(ctx)
			if err != nil {
				return nil, err
			}
			return conn.Release, nil
		}, func() pgdb.Stats { return pgdb.Stat(pool) }},
		{"database/sql", func(ctx context.Context) (func(), error) {
			conn, err := db.Conn(ctx)
			if err != nil {
				return nil, err
			}
			return func() { _ = conn.Close() }, nil
		}, func() pgdb.Stats { return pgdb.StatSQL(db) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			var release [2]func()
			for i := range release {
				var err error
				if release[i], err = c.hold(ctx); err != nil {
					t.Fatal(err)
				}
			}
			if s := c.stat(); s.Max != 2 || s.Open != 2 || s.InUse != 2 || s.Idle != 0 || s.Waits != 0 {
				t.Errorf("both held: %+v", s)
			}
			before := c.stat().WaitTime
			time.AfterFunc(100*time.Millisecond, release[0])
			third, err := c.hold(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if s := c.stat(); s.Open != 2 || s.Waits != 1 || s.WaitTime-before < 50*time.Millisecond {
				t.Errorf("after a wait: %+v", s)
			}
			third()
			release[1]()
			// pgxpool takes a connection back in the background.
			eventually(t, func() bool { s := c.stat(); return s.InUse == 0 && s.Idle == 2 }, "both idle", c.stat)
		})
	}
}

// TestIdleConnectionsClose: the idle time from the URL closes connections in both libraries, and
// one held past its lifetime, such as a lock's, stays open.
func TestIdleConnectionsClose(t *testing.T) {
	url := with(testURL(t), "pool_max_conn_idle_time=100ms&pool_health_check_period=100ms&pool_max_conn_lifetime=200ms")
	ctx := context.Background()

	pool := openPool(t, url, pgdb.PoolOptions{})
	held, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Release()
	if _, err := pool.Exec(ctx, `SELECT 1`); err != nil {
		t.Fatal(err)
	}
	eventually(t, func() bool { s := pgdb.Stat(pool); return s.Open == 1 && s.InUse == 1 }, "only the held one", func() pgdb.Stats { return pgdb.Stat(pool) })
	if _, err := held.Exec(ctx, `SELECT 1`); err != nil {
		t.Errorf("pgxpool closed a held connection: %v", err)
	}

	db := openSQL(t, url, pgdb.PoolOptions{})
	conn, err := db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := db.ExecContext(ctx, `SELECT 1`); err != nil {
		t.Fatal(err)
	}
	eventually(t, func() bool { s := pgdb.StatSQL(db); return s.Open == 1 && s.InUse == 1 }, "only the held one", func() pgdb.Stats { return pgdb.StatSQL(db) })
	if _, err := conn.ExecContext(ctx, `SELECT 1`); err != nil {
		t.Errorf("database/sql closed a held connection: %v", err)
	}
}

func eventually(t *testing.T, ok func() bool, what string, stat func() pgdb.Stats) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); !ok(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("never %s: %+v", what, stat())
		}
	}
}

// TestCheck runs as a role with its own limit, which a superuser's would not be held to.
func TestCheck(t *testing.T) {
	admin := pgtest.Config(t, envVar, nil)
	ctx := context.Background()
	conn, err := pgx.ConnectConfig(ctx, admin.ConnConfig)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close(ctx) })
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	role := "kit_test_" + hex.EncodeToString(b)
	exec := func(q string) {
		t.Helper()
		if _, err := conn.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	exec(fmt.Sprintf(`CREATE ROLE %s LOGIN PASSWORD '%s' CONNECTION LIMIT 4`, role, role))
	t.Cleanup(func() { _, _ = conn.Exec(context.Background(), `DROP ROLE `+role) })
	var server int
	if err := conn.QueryRow(ctx, `SELECT current_setting('max_connections')::int - current_setting('superuser_reserved_connections')::int - current_setting('reserved_connections')::int`).Scan(&server); err != nil {
		t.Fatal(err)
	}

	check := func(t *testing.T, maxConns int, want string) {
		t.Helper()
		cfg, err := pgdb.PoolConfig(with(testURL(t), fmt.Sprintf("pool_max_conns=%d", maxConns)), pgdb.PoolOptions{})
		if err != nil {
			t.Fatal(err)
		}
		cfg.ConnConfig.User, cfg.ConnConfig.Password = role, role
		pool, err := pgxpool.NewWithConfig(ctx, cfg)
		if err != nil {
			t.Fatal(err)
		}
		defer pool.Close()
		db := stdlib.OpenDB(*cfg.ConnConfig)
		defer db.Close()
		db.SetMaxOpenConns(maxConns)
		got, err := pgdb.Check(ctx, pool)
		if err != nil || got != want {
			t.Errorf("Check = %q, %v; want %q", got, err, want)
		}
		if got, err := pgdb.CheckSQL(ctx, db); err != nil || got != want {
			t.Errorf("CheckSQL = %q, %v; want %q", got, err, want)
		}
		db.SetMaxOpenConns(0)
		if got, err := pgdb.CheckSQL(ctx, db); err != nil || !strings.Contains(got, "has no maximum") {
			t.Errorf("CheckSQL without a maximum = %q, %v", got, err)
		}
	}
	check(t, 4, "")
	check(t, 5, "the database pool may open 5 connections, but its database role allows 4")
	exec(`ALTER ROLE ` + role + ` CONNECTION LIMIT -1`)
	check(t, server, "")
	check(t, server+1, fmt.Sprintf("the database pool may open %d connections, but the server allows %d", server+1, server))
}
