// Package pgdb holds the Postgres connection rules every product must get the same: the pool's
// limits (PoolConfig for pgxpool, SQLLimits for database/sql, Check and Stat for both), the pgx
// exec mode a transaction pooler needs, and the one safe way to pass JSON to a json or jsonb
// parameter in any exec mode.
//
// Why the exec mode matters: pgx's default mode (cache_statement) asks the server for each parameter's type,
// so a []byte bound to a jsonb column is sent as JSON. A transaction pooler (Supabase's pooler,
// PgBouncer in transaction mode) needs Pooler's mode instead, where pgx takes the type from the Go
// value, so the same []byte goes as bytea hex text and Postgres refuses it (22P02). Tests on a
// direct connection in the default mode pass; production fails. Build test pools with the same
// function production uses (server/pgdb/pgtest), and pass JSON through JSON.
package pgdb

import (
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
)

// PoolerMode is the exec mode for a transaction pooler: the extended protocol with unnamed
// statements, parameter types taken from the Go values, one round trip.
const PoolerMode = pgx.QueryExecModeExec

// Pooler sets cc for a transaction pooler: PoolerMode and no statement or description cache,
// since the pooler hands each transaction a different server connection. Simple protocol works
// through a pooler too; set it instead if the product needs it, the JSON rule is the same. Below
// pgx v5.9.2 the simple protocol can be injected through dollar-quoted literals (GO-2026-5004),
// so this module requires v5.9.2.
func Pooler(cc *pgx.ConnConfig) {
	cc.DefaultQueryExecMode = PoolerMode
	cc.StatementCacheCapacity = 0
	cc.DescriptionCacheCapacity = 0
}

// ErrInvalidJSON is JSON's error for []byte, json.RawMessage or string that is not valid JSON.
var ErrInvalidJSON = errors.New("pgdb: not valid JSON")

// JSON is v as an argument for a json or jsonb parameter that works in every pgx exec mode,
// pooler or not, with or without a ::jsonb cast. Never bind a []byte to a json or jsonb
// parameter: through a pooler it is sent as bytea.
//
// []byte, json.RawMessage and string are taken as JSON text already written (json.Marshal's
// output) and checked, never encoded again (json.Marshal would turn a []byte into a base64
// string). nil is JSON null text, not SQL NULL: bind a nil interface or a typed nil pointer for
// NULL. Anything else is json.Marshal'd.
func JSON(v any) (json.RawMessage, error) {
	var raw []byte
	switch x := v.(type) {
	case json.RawMessage:
		raw = x
	case []byte:
		raw = x
	case string:
		raw = []byte(x)
	default:
		b, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		return b, nil
	}
	if !json.Valid(raw) {
		return nil, ErrInvalidJSON
	}
	return json.RawMessage(raw), nil
}
