package connect_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/more-than-code/product-kit/server/oauth/connect"
	"github.com/more-than-code/product-kit/server/oauth/connect/connecttest"
	"github.com/more-than-code/product-kit/server/pgdb"
	"github.com/more-than-code/product-kit/server/pgdb/pgtest"
)

// The store below is an example for products: one row per connection, made
// by the migration, so that there is always a row to lock.
const connectionTable = `
CREATE TABLE service_connections (
  name                 text PRIMARY KEY,
  state_hash           bytea,
  attempt_client_id    text,
  sealed_verifier      text,
  attempt_expires_at   timestamptz,
  id                   text,
  client_id            text,
  sealed_token         text,
  fields               jsonb,
  connected_at         timestamptz,
  ended                boolean NOT NULL DEFAULT false
);
INSERT INTO service_connections (name) VALUES ('example_tracker');`

type pgStore struct{ pool *pgxpool.Pool }

const where = ` WHERE name = 'example_tracker'`

func (s pgStore) SavePending(ctx context.Context, p connect.Pending) error {
	_, err := s.pool.Exec(ctx, `UPDATE service_connections SET state_hash = $1, attempt_client_id = $2,
	  sealed_verifier = $3, attempt_expires_at = $4`+where, p.StateHash, p.ClientID, p.SealedVerifier, p.ExpiresAt)
	return err
}

func (s pgStore) TakePending(ctx context.Context, hash []byte) (*connect.Pending, error) {
	var p connect.Pending
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT state_hash, attempt_client_id, sealed_verifier, attempt_expires_at
		  FROM service_connections`+where+` AND state_hash = $1 FOR UPDATE`, hash).
			Scan(&p.StateHash, &p.ClientID, &p.SealedVerifier, &p.ExpiresAt); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE service_connections SET state_hash = NULL, attempt_client_id = NULL,
		  sealed_verifier = NULL, attempt_expires_at = NULL`+where)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &p, err
}

type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func readConnection(ctx context.Context, q querier, lock string) (*connect.Connection, error) {
	var c connect.Connection
	err := q.QueryRow(ctx, `SELECT id, client_id, sealed_token, fields, connected_at, ended
	  FROM service_connections`+where+` AND id IS NOT NULL`+lock).
		Scan(&c.ID, &c.ClientID, &c.SealedToken, &c.Fields, &c.ConnectedAt, &c.Ended)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &c, err
}

func (s pgStore) Connection(ctx context.Context) (*connect.Connection, error) {
	return readConnection(ctx, s.pool, "")
}

func (s pgStore) Connect(ctx context.Context, c connect.Connection) (previous *connect.Connection, err error) {
	fields, err := pgdb.JSON(c.Fields)
	if err != nil {
		return nil, err
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// Lock the row itself first: it is there with or without a connection.
		if _, err := tx.Exec(ctx, `SELECT 1 FROM service_connections`+where+` FOR UPDATE`); err != nil {
			return err
		}
		if previous, err = readConnection(ctx, tx, ""); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE service_connections SET id = $1, client_id = $2, sealed_token = $3,
		  fields = $4, connected_at = $5, ended = $6`+where, c.ID, c.ClientID, c.SealedToken, fields, c.ConnectedAt, c.Ended)
		return err
	})
	return previous, err
}

func (s pgStore) End(ctx context.Context, id string) error {
	_, err := s.pool.Exec(ctx, `UPDATE service_connections SET ended = true`+where+` AND id = $1`, id)
	return err
}

func (s pgStore) Delete(ctx context.Context, id string) error {
	_, err := s.pool.Exec(ctx, `UPDATE service_connections SET id = NULL, client_id = NULL, sealed_token = NULL,
	  fields = NULL, connected_at = NULL, ended = false`+where+` AND id = $1`, id)
	return err
}

func TestPostgresStoreContract(t *testing.T) {
	connecttest.Run(t, func(t *testing.T) connect.Store {
		pool := pgtest.Schema(t, pgtest.Config(t, "KIT_TEST_DATABASE_URL", nil))
		if _, err := pool.Exec(context.Background(), connectionTable, pgx.QueryExecModeSimpleProtocol); err != nil {
			t.Fatal(err)
		}
		return pgStore{pool}
	})
}
