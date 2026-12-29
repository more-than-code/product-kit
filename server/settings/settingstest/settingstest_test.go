package settingstest_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/more-than-code/product-kit/server/pgdb/pgtest"
	"github.com/more-than-code/product-kit/server/settings"
	"github.com/more-than-code/product-kit/server/settings/settingstest"
)

func TestMem(t *testing.T) { settingstest.Run(t, settingstest.Harness{Store: &settingstest.Mem{}}) }

// TestPostgres runs the suite against the store the README shows, so the race meets real rows.
func TestPostgres(t *testing.T) {
	pool := pgtest.Schema(t, pgtest.Config(t, "KIT_TEST_DATABASE_URL", nil))
	if _, err := pool.Exec(t.Context(), schema); err != nil {
		t.Fatal(err)
	}
	settingstest.Run(t, settingstest.Harness{Store: settingStore{pool}, By: "usr_1"})
}

const schema = `
CREATE TABLE server_settings (
  key      text        PRIMARY KEY,
  value    text        NOT NULL,
  saved_by text        NOT NULL,
  saved_at timestamptz NOT NULL
);`

type settingStore struct{ pool *pgxpool.Pool }

func (s settingStore) Saved(ctx context.Context) ([]settings.Saved, error) {
	rows, err := s.pool.Query(ctx, `SELECT key, value, saved_at FROM server_settings`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[settings.Saved])
}

func (s settingStore) Save(ctx context.Context, by string, at time.Time, writes []settings.Write) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		for _, w := range writes {
			var tag pgconn.CommandTag
			var err error
			switch {
			case w.Old == nil:
				tag, err = tx.Exec(ctx, `INSERT INTO server_settings (key, value, saved_by, saved_at) VALUES ($1, $2, $3, $4)
					ON CONFLICT (key) DO NOTHING`, w.Key, *w.New, by, at)
			case w.New == nil:
				tag, err = tx.Exec(ctx, `DELETE FROM server_settings WHERE key = $1 AND value = $2`, w.Key, *w.Old)
			default:
				tag, err = tx.Exec(ctx, `UPDATE server_settings SET value = $3, saved_by = $4, saved_at = $5
					WHERE key = $1 AND value = $2`, w.Key, *w.Old, *w.New, by, at)
			}
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				return settings.ErrChanged
			}
		}
		return nil // write the audit row here, in the same transaction
	})
}
