package versionstest_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/more-than-code/product-kit/server/pgdb/pgtest"
	"github.com/more-than-code/product-kit/server/token"
	"github.com/more-than-code/product-kit/server/versions"
	"github.com/more-than-code/product-kit/server/versions/versionstest"
)

func newRecord(*testing.T) versions.Record {
	return versions.Record{Kind: "note", ID: token.New("")}
}
func newUser(*testing.T) string { return token.New("usr_") }

func TestMem(t *testing.T) {
	mem := &versionstest.Mem{}
	versionstest.Run(t, versionstest.Harness[*versionstest.Mem]{
		Store: versionstest.MemStore{}, DB: mem, InTx: mem.InTx, Record: newRecord, UserID: newUser,
	})
}

// TestPostgres runs the suite against the store the README shows, in the transaction pooler's mode.
func TestPostgres(t *testing.T) {
	pool := pgtest.Schema(t, pgtest.Config(t, "KIT_TEST_DATABASE_URL", nil))
	if _, err := pool.Exec(t.Context(), schema); err != nil {
		t.Fatal(err)
	}
	versionstest.Run(t, versionstest.Harness[db]{
		Store: versionStore{}, DB: pool, Record: newRecord, UserID: newUser,
		InTx: func(ctx context.Context, fn func(db) error) error {
			return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error { return fn(tx) })
		},
	})
}

const schema = `
CREATE TABLE record_versions (
  kind          text        NOT NULL,
  record_id     text        NOT NULL,
  number        integer     NOT NULL CHECK (number > 0),
  document      bytea       NOT NULL,
  hash          text        NOT NULL,
  user_id       text        NOT NULL,
  client_id     text        NOT NULL,
  client_name   text        NOT NULL,
  created_at    timestamptz NOT NULL,
  note          text        NOT NULL,
  restored_from integer     NOT NULL,
  PRIMARY KEY (kind, record_id, number)
);`

// db is what a pool and a transaction both have.
type db interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type versionStore struct{}

const versionColumns = `kind, record_id, number, octet_length(document), hash, user_id, client_id, client_name, created_at, note, restored_from`

func scanVersion(row pgx.Row, more ...any) (v versions.Version, err error) {
	err = row.Scan(append([]any{&v.Record.Kind, &v.Record.ID, &v.Number, &v.Size, &v.Hash, &v.Author.UserID,
		&v.Author.ClientID, &v.Author.Client, &v.At, &v.Note, &v.RestoredFrom}, more...)...)
	return v, err
}

func oneVersion(row pgx.Row) (*versions.Version, error) {
	var document []byte
	v, err := scanVersion(row, &document)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	v.Document = document
	return &v, nil
}

func (versionStore) Newest(ctx context.Context, q db, r versions.Record) (*versions.Version, error) {
	return oneVersion(q.QueryRow(ctx, `SELECT `+versionColumns+`, document FROM record_versions
		WHERE kind = $1 AND record_id = $2 ORDER BY number DESC LIMIT 1`, r.Kind, r.ID))
}

func (versionStore) Get(ctx context.Context, q db, r versions.Record, number int) (*versions.Version, error) {
	return oneVersion(q.QueryRow(ctx, `SELECT `+versionColumns+`, document FROM record_versions
		WHERE kind = $1 AND record_id = $2 AND number = $3`, r.Kind, r.ID, number))
}

func (versionStore) List(ctx context.Context, q db, r versions.Record, before, limit int) ([]versions.Version, error) {
	rows, err := q.Query(ctx, `SELECT `+versionColumns+` FROM record_versions
		WHERE kind = $1 AND record_id = $2 AND number < $3 ORDER BY number DESC LIMIT $4`, r.Kind, r.ID, before, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (versions.Version, error) { return scanVersion(row) })
}

func (versionStore) Insert(ctx context.Context, q db, v versions.Version) error {
	tag, err := q.Exec(ctx, `INSERT INTO record_versions
		(kind, record_id, number, document, hash, user_id, client_id, client_name, created_at, note, restored_from)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11) ON CONFLICT DO NOTHING`,
		v.Record.Kind, v.Record.ID, v.Number, v.Document, v.Hash, v.Author.UserID, v.Author.ClientID, v.Author.Client,
		v.At, v.Note, v.RestoredFrom)
	if err == nil && tag.RowsAffected() == 0 {
		return versions.ErrTaken
	}
	return err
}
