package commentstest_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/more-than-code/product-kit/server/comments"
	"github.com/more-than-code/product-kit/server/comments/commentstest"
	"github.com/more-than-code/product-kit/server/pgdb/pgtest"
	"github.com/more-than-code/product-kit/server/token"
)

func newRecord(*testing.T) comments.Record {
	return comments.Record{Kind: "note", ID: token.New("")}
}
func newUser(*testing.T) string { return token.New("usr_") }

func TestMem(t *testing.T) {
	for name, audiences := range map[string][]string{"no audiences": nil, "audiences": {"team", "client"}} {
		t.Run(name, func(t *testing.T) {
			mem := &commentstest.Mem{}
			commentstest.Run(t, commentstest.Harness[*commentstest.Mem]{
				Store: commentstest.MemStore{}, DB: mem, InTx: mem.InTx, Record: newRecord, UserID: newUser, Audiences: audiences,
			})
		})
	}
}

// TestPostgres runs the suite against the store the README points to, in the transaction pooler's
// mode, with ids that sort by their bytes and by a language: a product's database may do either.
func TestPostgres(t *testing.T) {
	for _, collation := range []string{"C", "en-x-icu"} {
		t.Run(collation, func(t *testing.T) {
			pool := pgtest.Schema(t, pgtest.Config(t, "KIT_TEST_DATABASE_URL", nil))
			if _, err := pool.Exec(t.Context(), schema+`
				ALTER TABLE comment_threads ALTER COLUMN id TYPE text COLLATE "`+collation+`"`); err != nil {
				t.Fatal(err)
			}
			commentstest.Run(t, commentstest.Harness[db]{
				Store: commentStore{}, DB: pool, Record: newRecord, UserID: newUser, Audiences: []string{"team", "client"},
				InTx: func(ctx context.Context, fn func(db) error) error {
					return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error { return fn(tx) })
				},
			})
		})
	}
}

const schema = `
CREATE TABLE comment_threads (
  id               text        PRIMARY KEY,
  kind             text        NOT NULL,
  record_id        text        NOT NULL,
  anchor           text        NOT NULL,
  version          integer     NOT NULL,
  quote            text        NOT NULL,
  audience         text        NOT NULL,
  started_at       timestamptz NOT NULL,
  closed_at        timestamptz,
  closed_user_id   text        NOT NULL DEFAULT '',
  closed_client_id text        NOT NULL DEFAULT '',
  closed_client    text        NOT NULL DEFAULT ''
);
CREATE INDEX comment_threads_record ON comment_threads (kind, record_id, started_at DESC, id DESC);
CREATE TABLE thread_comments (
  id          text        PRIMARY KEY,
  thread_id   text        NOT NULL REFERENCES comment_threads (id) ON DELETE CASCADE,
  user_id     text        NOT NULL,
  client_id   text        NOT NULL,
  client_name text        NOT NULL,
  created_at  timestamptz NOT NULL,
  body        text        NOT NULL,
  deleted     boolean     NOT NULL DEFAULT false
);
CREATE INDEX thread_comments_thread ON thread_comments (thread_id, created_at, id);
CREATE INDEX thread_comments_user ON thread_comments (user_id);`

// db is what a pool and a transaction both have.
type db interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type commentStore struct{}

func (commentStore) Insert(ctx context.Context, q db, t comments.Thread, maxOpen int) error {
	c := t.Comments[0]
	tag, err := q.Exec(ctx, `
		WITH started AS (
			INSERT INTO comment_threads (id, kind, record_id, anchor, version, quote, audience, started_at)
			SELECT $1::text, $2::text, $3::text, $4::text, $5::integer, $6::text, $7::text, $8::timestamptz
			WHERE (SELECT count(*) FROM comment_threads WHERE kind = $2 AND record_id = $3 AND closed_at IS NULL) < $9::integer
			RETURNING id, started_at
		)
		INSERT INTO thread_comments (id, thread_id, user_id, client_id, client_name, created_at, body)
		SELECT $10::text, id, $11::text, $12::text, $13::text, started_at, $14::text FROM started`,
		t.ID, t.Record.Kind, t.Record.ID, t.Anchor, t.Version, t.Quote, t.Audience, c.At, maxOpen,
		c.ID, c.Author.UserID, c.Author.ClientID, c.Author.Client, c.Text)
	if err == nil && tag.RowsAffected() == 0 {
		return comments.ErrRecordFull
	}
	return err
}

const threadColumns = `id, kind, record_id, anchor, version, quote, audience, closed_at, closed_user_id, closed_client_id, closed_client`

// threads reads the threads of a query on threadColumns, then their comments.
func threads(ctx context.Context, q db, sql string, args ...any) ([]comments.Thread, error) {
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (t comments.Thread, err error) {
		var at *time.Time
		var by comments.Author
		err = row.Scan(&t.ID, &t.Record.Kind, &t.Record.ID, &t.Anchor, &t.Version, &t.Quote, &t.Audience, &at, &by.UserID, &by.ClientID, &by.Client)
		if at != nil {
			t.Closed = &comments.Closed{By: by, At: *at}
		}
		return t, err
	})
	if err != nil || len(found) == 0 {
		return nil, err
	}
	ids, place := make([]string, len(found)), make(map[string]int, len(found))
	for i, t := range found {
		ids[i], place[t.ID] = t.ID, i
	}
	rows, err = q.Query(ctx, `SELECT thread_id, id, user_id, client_id, client_name, created_at, body, deleted
		FROM thread_comments WHERE thread_id = ANY($1::text[]) ORDER BY created_at, id`, ids)
	if err != nil {
		return nil, err
	}
	var thread string
	var c comments.Comment
	_, err = pgx.ForEachRow(rows, []any{&thread, &c.ID, &c.Author.UserID, &c.Author.ClientID, &c.Author.Client, &c.At, &c.Text, &c.Deleted}, func() error {
		t := &found[place[thread]]
		t.Comments = append(t.Comments, c)
		return nil
	})
	return found, err
}

func (commentStore) Get(ctx context.Context, q db, r comments.Record, id string) (*comments.Thread, error) {
	found, err := threads(ctx, q, `SELECT `+threadColumns+` FROM comment_threads WHERE id = $1 AND kind = $2 AND record_id = $3`, id, r.Kind, r.ID)
	if err != nil || len(found) == 0 {
		return nil, err
	}
	return &found[0], nil
}

func (commentStore) List(ctx context.Context, q db, r comments.Record, audiences []string, closed bool, before string, limit int) ([]comments.Thread, error) {
	return threads(ctx, q, `SELECT `+threadColumns+` FROM comment_threads
		WHERE kind = $1 AND record_id = $2 AND audience = ANY($3::text[]) AND (closed_at IS NOT NULL) = $4::boolean
		  AND ($5::text = '' OR (started_at, id) < (SELECT started_at, id FROM comment_threads WHERE id = $5))
		ORDER BY started_at DESC, id DESC LIMIT $6`, r.Kind, r.ID, audiences, closed, before, limit)
}

func (commentStore) Add(ctx context.Context, q db, threadID string, c comments.Comment, maxComments int) error {
	tag, err := q.Exec(ctx, `
		INSERT INTO thread_comments (id, thread_id, user_id, client_id, client_name, created_at, body)
		SELECT $1::text, t.id, $3::text, $4::text, $5::text, $6::timestamptz, $7::text FROM comment_threads t
		WHERE t.id = $2::text AND t.closed_at IS NULL
		  AND (SELECT count(*) FROM thread_comments WHERE thread_id = t.id) < $8::integer`,
		c.ID, threadID, c.Author.UserID, c.Author.ClientID, c.Author.Client, c.At, c.Text, maxComments)
	if err != nil || tag.RowsAffected() == 1 {
		return err
	}
	var closed bool
	err = q.QueryRow(ctx, `SELECT closed_at IS NOT NULL FROM comment_threads WHERE id = $1`, threadID).Scan(&closed)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return comments.ErrNotFound
	case err != nil:
		return err
	case closed:
		return comments.ErrClosed
	}
	return comments.ErrFull
}

func (commentStore) SetClosed(ctx context.Context, q db, threadID string, closed *comments.Closed) (bool, error) {
	var at *time.Time
	var by comments.Author
	if closed != nil {
		at, by = &closed.At, closed.By
	}
	tag, err := q.Exec(ctx, `UPDATE comment_threads
		SET closed_at = $2::timestamptz, closed_user_id = $3, closed_client_id = $4, closed_client = $5
		WHERE id = $1 AND (closed_at IS NULL) = ($2::timestamptz IS NOT NULL)`, threadID, at, by.UserID, by.ClientID, by.Client)
	return tag.RowsAffected() == 1, err
}

func (commentStore) Erase(ctx context.Context, q db, threadID, commentID string) error {
	_, err := q.Exec(ctx, `UPDATE thread_comments SET body = '', deleted = true WHERE id = $1 AND thread_id = $2`, commentID, threadID)
	return err
}

func (commentStore) EraseUser(ctx context.Context, q db, userID string) error {
	_, err := q.Exec(ctx, `UPDATE thread_comments SET body = '', deleted = true WHERE user_id = $1`, userID)
	return err
}

func (commentStore) OpenCounts(ctx context.Context, q db, kind string, ids, audiences []string) (map[string]int, error) {
	rows, err := q.Query(ctx, `SELECT record_id, count(*) FROM comment_threads
		WHERE kind = $1 AND record_id = ANY($2::text[]) AND audience = ANY($3::text[]) AND closed_at IS NULL GROUP BY record_id`, kind, ids, audiences)
	if err != nil {
		return nil, err
	}
	out := map[string]int{}
	var id string
	var n int
	_, err = pgx.ForEachRow(rows, []any{&id, &n}, func() error { out[id] = n; return nil })
	return out, err
}
