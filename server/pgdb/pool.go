package pgdb

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
)

// The pool defaults, sized for several products on one small host: a connection keeps the memory
// of its last heavy read until it closes, so few are opened and an idle one closes soon.
const (
	DefaultMaxConns          = 4
	DefaultMaxConnIdleTime   = 30 * time.Second
	DefaultMaxConnLifetime   = 5 * time.Minute
	DefaultHealthCheckPeriod = 30 * time.Second // pgxpool closes idle connections only at this check

	ServerlessMaxConns        = 1
	ServerlessMaxConnIdleTime = time.Second
)

// PoolOptions says how the process reaches Postgres. The zero value is a long-running server on a
// direct connection.
type PoolOptions struct {
	// Pooler: the URL points at a transaction pooler. Applies Pooler, and sends no jit setting,
	// since the server connection behind the pooler is shared.
	Pooler bool
	// Serverless: a function that may be frozen between requests. One connection, closed after a
	// second idle.
	Serverless bool
	// KeepJIT leaves jit as the server has it, for a product with long report queries. Otherwise a
	// direct connection opens with jit off.
	KeepJIT bool
}

var (
	errURL         = errors.New("pgdb: the database URL could not be parsed")
	errPoolSetting = errors.New("pgdb: a pool_ setting in the database URL is not valid")
	errSQLSetting  = errors.New("pgdb: database/sql has no pool_min_conns, pool_min_idle_conns or pool_max_conn_lifetime_jitter; remove it from the database URL")
)

// PoolConfig is the pgxpool config for a database URL (or a keyword string) with the kit's
// defaults. The pool settings pgx reads from the URL win over them: pool_max_conns,
// pool_max_conn_idle_time, pool_max_conn_lifetime, pool_health_check_period and the rest; so does
// a jit setting there. The product adds its own settings to the result (schema, time zone, TLS) and
// opens the pool itself. Errors never hold any part of the URL.
func PoolConfig(url string, o PoolOptions) (*pgxpool.Config, error) {
	// pgxpool.ParseConfig removes the pool settings it has read, so what the URL sets is read first.
	cc, err := pgx.ParseConfig(url)
	if err != nil {
		return nil, errURL
	}
	set := cc.RuntimeParams
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, errPoolSetting
	}

	maxConns, idle := int32(DefaultMaxConns), DefaultMaxConnIdleTime
	if o.Serverless {
		maxConns, idle = ServerlessMaxConns, ServerlessMaxConnIdleTime
	}
	if _, ok := set["pool_max_conns"]; !ok {
		cfg.MaxConns = maxConns
	}
	for _, d := range []struct {
		name string
		to   *time.Duration
		def  time.Duration
	}{
		{"pool_max_conn_idle_time", &cfg.MaxConnIdleTime, idle},
		{"pool_max_conn_lifetime", &cfg.MaxConnLifetime, DefaultMaxConnLifetime},
		{"pool_health_check_period", &cfg.HealthCheckPeriod, DefaultHealthCheckPeriod},
	} {
		if _, ok := set[d.name]; !ok {
			*d.to = d.def
		}
		// Zero is not "never": pgxpool closes such a connection at once, database/sql never does,
		// and a zero check period panics.
		if *d.to <= 0 {
			return nil, fmt.Errorf("pgdb: %s in the database URL must be above zero", d.name)
		}
	}

	if o.Pooler {
		Pooler(cfg.ConnConfig)
	} else if _, ok := set["jit"]; !ok && !o.KeepJIT && !strings.Contains(set["options"], "jit") {
		cfg.ConnConfig.RuntimeParams["jit"] = "off"
	}
	return cfg, nil
}

// Limits are PoolConfig's settings for a product that uses database/sql.
type Limits struct {
	// DSN is the name to give sql.Open with pgx's stdlib driver, or a driver that wraps it. It
	// stands for the URL's connection settings, without the pool settings, and holds no secret.
	DSN string

	MaxConns        int
	MaxConnIdleTime time.Duration
	MaxConnLifetime time.Duration
}

// SQLLimits reads a database URL as PoolConfig does, for database/sql: open the pool with DSN, then
// Apply. Call it once per pool, since each DSN stays registered with the driver.
// pool_health_check_period is not used: database/sql runs its own check.
func SQLLimits(url string, o PoolOptions) (Limits, error) {
	cfg, err := PoolConfig(url, o)
	if err != nil {
		return Limits{}, err
	}
	if cfg.MinConns > 0 || cfg.MinIdleConns > 0 || cfg.MaxConnLifetimeJitter > 0 {
		return Limits{}, errSQLSetting
	}
	return Limits{
		DSN:             stdlib.RegisterConnConfig(cfg.ConnConfig),
		MaxConns:        int(cfg.MaxConns),
		MaxConnIdleTime: cfg.MaxConnIdleTime,
		MaxConnLifetime: cfg.MaxConnLifetime,
	}, nil
}

// Apply sets the limits on db. As in pgxpool, any connection may wait idle until its idle time is
// over; database/sql alone keeps two and closes the rest at once.
func (l Limits) Apply(db *sql.DB) {
	db.SetMaxOpenConns(l.MaxConns)
	db.SetMaxIdleConns(l.MaxConns)
	db.SetConnMaxIdleTime(l.MaxConnIdleTime)
	db.SetConnMaxLifetime(l.MaxConnLifetime)
}

// Check compares the pool's maximum with what Postgres lets its role open: the role's own
// connection limit, and max_connections less the connections Postgres keeps back. The warning is
// "" when the pool fits; otherwise log it at start, because past the limit a request gets an error
// where it should wait. It is for direct connections: through a pooler the role's limit is not the
// one that applies.
func Check(ctx context.Context, pool *pgxpool.Pool) (warning string, err error) {
	return check(int(pool.Config().MaxConns), func(dst ...any) error {
		return pool.QueryRow(ctx, limitsQuery).Scan(dst...)
	})
}

// CheckSQL is Check for a database/sql pool. A pool with no maximum always gets a warning.
func CheckSQL(ctx context.Context, db *sql.DB) (warning string, err error) {
	return check(db.Stats().MaxOpenConnections, func(dst ...any) error {
		return db.QueryRowContext(ctx, limitsQuery).Scan(dst...)
	})
}

// session_user is the role that signed in, which is the one Postgres counts. Its limit does not
// hold for a superuser. reserved_connections is from Postgres 16 on.
const limitsQuery = `SELECT CASE WHEN rolsuper THEN -1 ELSE rolconnlimit END,
	current_setting('max_connections')::int -
		CASE WHEN rolsuper THEN 0 ELSE current_setting('superuser_reserved_connections')::int +
			coalesce(current_setting('reserved_connections', true), '0')::int END
	FROM pg_catalog.pg_roles WHERE rolname = session_user`

func check(maxConns int, scan func(dst ...any) error) (string, error) {
	var role, server int // role is -1 without a limit
	if err := scan(&role, &server); err != nil {
		return "", fmt.Errorf("pgdb: read the connection limits: %w", err)
	}
	limit, whose := server, "the server allows"
	if role >= 0 && role < server {
		limit, whose = role, "its database role allows"
	}
	switch {
	case maxConns <= 0:
		return fmt.Sprintf("the database pool has no maximum, and %s %d connections", whose, limit), nil
	case maxConns > limit:
		return fmt.Sprintf("the database pool may open %d connections, but %s %d", maxConns, whose, limit), nil
	}
	return "", nil
}

// Stats is one pool's numbers, the same for both libraries.
type Stats struct {
	Max   int // 0 for a database/sql pool with no maximum
	Open  int // in use, idle and being opened
	InUse int
	Idle  int
	// Waits counts, since the start, the requests that waited because every connection was in use.
	// Above zero, the pool is too small or something holds connections too long. For pgxpool it is
	// the least it can be: failed connects and those opened for pool_min_conns lower it, and a
	// request that gave up waiting is not in it.
	Waits int64
	// WaitTime is the time spent waiting. pgxpool's also holds the time spent opening connections,
	// so there it is above zero without any Waits.
	WaitTime time.Duration
}

// Stat reads a pgxpool pool's numbers.
func Stat(pool *pgxpool.Pool) Stats {
	s := pool.Stat()
	return Stats{
		Max:   int(s.MaxConns()),
		Open:  int(s.TotalConns()),
		InUse: int(s.AcquiredConns()),
		Idle:  int(s.IdleConns()),
		// pgxpool counts opening a connection for a request as a wait too, so those are taken off.
		Waits:    max(0, s.EmptyAcquireCount()-s.NewConnsCount()),
		WaitTime: s.EmptyAcquireWaitTime(),
	}
}

// StatSQL reads a database/sql pool's numbers.
func StatSQL(db *sql.DB) Stats {
	s := db.Stats()
	return Stats{
		Max:      s.MaxOpenConnections,
		Open:     s.OpenConnections,
		InUse:    s.InUse,
		Idle:     s.Idle,
		Waits:    s.WaitCount,
		WaitTime: s.WaitDuration,
	}
}
