package sessiontest

import (
	"context"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/session"
	"github.com/more-than-code/product-kit/server/token"
)

// Fixture is one fresh store for one contract test.
type Fixture struct {
	// Store holds no session yet.
	Store session.Store
	// UserID and OtherUserID are two different users the store accepts
	// sessions for (the product's foreign keys satisfied).
	UserID, OtherUserID string
}

// Run is the session.Store contract. newFixture is called once per subtest
// and must return a fresh, isolated store.
//
// It checks: a session is stored and read back by its token hash, and an
// unknown hash is nil; a repeated token hash is refused; Create deletes
// sessions that expired earlier and keeps the rest, and a session with no
// expiry reads back with a zero ExpiresAt and is never pruned; Touch sets
// LastUsedAt;
// Delete removes only the named user's session; DeleteOthers keeps keepID
// and other users' sessions, and with no keepID removes all; List returns
// only that user's sessions, newest first.
func Run(t *testing.T, newFixture func(t *testing.T) Fixture) {
	t.Helper()
	ctx := context.Background()
	// Whole seconds: a store may keep less precision than the clock.
	t0 := time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)
	create := func(t *testing.T, f Fixture, userID string, at time.Time, ttl time.Duration) (id string, hash []byte) {
		t.Helper()
		hash = token.Hash(token.New("tst_"))
		id, err := f.Store.Create(ctx, session.Create{
			UserID: userID, TokenHash: hash, Label: "label", UserAgent: "agent/1.0",
			CreatedAt: at, ExpiresAt: at.Add(ttl),
		})
		if err != nil {
			t.Fatalf("Create: %v", err)
		}
		if id == "" {
			t.Fatal("Create returned an empty id")
		}
		return id, hash
	}
	get := func(t *testing.T, f Fixture, hash []byte) *session.Session {
		t.Helper()
		s, err := f.Store.ByTokenHash(ctx, hash)
		if err != nil {
			t.Fatalf("ByTokenHash: %v", err)
		}
		return s
	}

	t.Run("create and read back", func(t *testing.T) {
		f := newFixture(t)
		id, hash := create(t, f, f.UserID, t0, time.Hour)
		s := get(t, f, hash)
		if s == nil {
			t.Fatal("a stored session is not found by its token hash")
		}
		if s.ID != id || s.UserID != f.UserID || s.Label != "label" || s.UserAgent != "agent/1.0" {
			t.Errorf("read back %+v", *s)
		}
		if !s.CreatedAt.Equal(t0) || !s.ExpiresAt.Equal(t0.Add(time.Hour)) || !s.LastUsedAt.IsZero() {
			t.Errorf("times: created %v expires %v last used %v", s.CreatedAt, s.ExpiresAt, s.LastUsedAt)
		}
		if got := get(t, f, token.Hash("tst_unknown")); got != nil {
			t.Errorf("an unknown hash returned %+v", *got)
		}
	})

	t.Run("a repeated token hash is refused", func(t *testing.T) {
		f := newFixture(t)
		_, hash := create(t, f, f.UserID, t0, time.Hour)
		_, err := f.Store.Create(ctx, session.Create{UserID: f.OtherUserID, TokenHash: hash, CreatedAt: t0, ExpiresAt: t0.Add(time.Hour)})
		if err == nil {
			t.Fatal("Create stored a token hash twice")
		}
		if s := get(t, f, hash); s == nil || s.UserID != f.UserID {
			t.Fatal("the first session did not survive the refused one")
		}
	})

	t.Run("create prunes expired sessions", func(t *testing.T) {
		f := newFixture(t)
		_, short := create(t, f, f.OtherUserID, t0, time.Minute)
		_, long := create(t, f, f.UserID, t0, time.Hour)
		create(t, f, f.UserID, t0.Add(10*time.Minute), time.Hour)
		if get(t, f, short) != nil {
			t.Error("a session that expired before the new one was created is still stored")
		}
		if get(t, f, long) == nil {
			t.Error("a live session was pruned")
		}
	})

	t.Run("a session with no expiry is kept", func(t *testing.T) {
		f := newFixture(t)
		hash := token.Hash(token.New("tst_"))
		if _, err := f.Store.Create(ctx, session.Create{UserID: f.UserID, TokenHash: hash, CreatedAt: t0}); err != nil {
			t.Fatalf("Create with no expiry: %v", err)
		}
		create(t, f, f.UserID, t0.Add(365*24*time.Hour), time.Hour)
		s := get(t, f, hash)
		if s == nil {
			t.Fatal("a session with no expiry was pruned")
		}
		if !s.ExpiresAt.IsZero() {
			t.Errorf("no expiry read back as %v, want the zero time", s.ExpiresAt)
		}
	})

	t.Run("touch", func(t *testing.T) {
		f := newFixture(t)
		id, hash := create(t, f, f.UserID, t0, time.Hour)
		at := t0.Add(5 * time.Minute)
		if err := f.Store.Touch(ctx, id, at); err != nil {
			t.Fatalf("Touch: %v", err)
		}
		if s := get(t, f, hash); s == nil || !s.LastUsedAt.Equal(at) {
			t.Errorf("LastUsedAt not set: %+v", s)
		}
	})

	t.Run("delete is scoped to the user", func(t *testing.T) {
		f := newFixture(t)
		id, hash := create(t, f, f.UserID, t0, time.Hour)
		if ok, err := f.Store.Delete(ctx, f.OtherUserID, id); err != nil || ok {
			t.Fatalf("Delete by another user = %v, %v; want false", ok, err)
		}
		if get(t, f, hash) == nil {
			t.Fatal("another user deleted the session")
		}
		if ok, err := f.Store.Delete(ctx, f.UserID, id); err != nil || !ok {
			t.Fatalf("Delete by the owner = %v, %v; want true", ok, err)
		}
		if get(t, f, hash) != nil {
			t.Fatal("the session is still stored after Delete")
		}
		if ok, err := f.Store.Delete(ctx, f.UserID, id); err != nil || ok {
			t.Fatalf("a second Delete = %v, %v; want false", ok, err)
		}
	})

	t.Run("delete others", func(t *testing.T) {
		f := newFixture(t)
		keep, keepHash := create(t, f, f.UserID, t0, time.Hour)
		_, a := create(t, f, f.UserID, t0, time.Hour)
		_, b := create(t, f, f.UserID, t0, time.Hour)
		_, other := create(t, f, f.OtherUserID, t0, time.Hour)
		n, err := f.Store.DeleteOthers(ctx, f.UserID, keep)
		if err != nil || n != 2 {
			t.Fatalf("DeleteOthers = %d, %v; want 2", n, err)
		}
		if get(t, f, a) != nil || get(t, f, b) != nil {
			t.Error("another session of the user survived")
		}
		if get(t, f, keepHash) == nil || get(t, f, other) == nil {
			t.Error("the kept session or another user's session went")
		}
		n, err = f.Store.DeleteOthers(ctx, f.UserID, "")
		if err != nil || n != 1 || get(t, f, keepHash) != nil {
			t.Errorf("DeleteOthers with no keepID = %d, %v; want 1 and nothing left", n, err)
		}
		if get(t, f, other) == nil {
			t.Error("another user's session went")
		}
	})

	t.Run("list", func(t *testing.T) {
		f := newFixture(t)
		first, _ := create(t, f, f.UserID, t0, time.Hour)
		create(t, f, f.OtherUserID, t0, time.Hour)
		second, _ := create(t, f, f.UserID, t0, time.Hour)
		got, err := f.Store.List(ctx, f.UserID)
		if err != nil {
			t.Fatalf("List: %v", err)
		}
		if len(got) != 2 || got[0].ID != second || got[1].ID != first {
			t.Errorf("List = %+v; want the user's two sessions, newest first", got)
		}
	})
}
