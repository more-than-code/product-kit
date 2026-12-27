package skillstore_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/skillstore"
	"github.com/more-than-code/product-kit/server/skillstore/skillstoretest"
)

func TestMemStoreContract(t *testing.T) {
	skillstoretest.Run(t, func(*testing.T) skillstore.Store { return &skillstoretest.MemStore{} })
}

type clock struct{ t time.Time }

func (c *clock) now() time.Time          { return c.t }
func (c *clock) advance(d time.Duration) { c.t = c.t.Add(d) }

func version(t *testing.T, ver, content string) skillstore.Version {
	t.Helper()
	v, err := skillstore.NewVersion("report", ver, "", content, nil)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func setup(t *testing.T, s skillstore.Store) (*skillstore.Loader, *clock, *bytes.Buffer) {
	t.Helper()
	var logs bytes.Buffer
	c := &clock{t: time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)}
	l := &skillstore.Loader{
		Store:    s,
		Embedded: map[string]skillstore.Version{"report": version(t, "embedded", "embedded text")},
		Logger:   slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})),
		Now:      c.now,
	}
	return l, c, &logs
}

func get(t *testing.T, l *skillstore.Loader) skillstore.Loaded {
	t.Helper()
	got, err := l.Get(context.Background(), "report")
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func putPin(t *testing.T, s skillstore.Store, v skillstore.Version) {
	t.Helper()
	ctx := context.Background()
	if err := s.Put(ctx, v); err != nil {
		t.Fatal(err)
	}
	if err := s.Pin(ctx, v.Skill, v.Version); err != nil {
		t.Fatal(err)
	}
}

func TestPinSwitchAfterTTL(t *testing.T) {
	s := &skillstoretest.MemStore{}
	l, c, _ := setup(t, s)
	putPin(t, s, version(t, "0.1.0", "one"))
	if got := get(t, l); !got.Live || got.Version.Version != "0.1.0" || got.Content != "one" {
		t.Fatalf("Get = %+v, want 0.1.0 live", got)
	}
	putPin(t, s, version(t, "0.2.0", "two"))
	c.advance(skillstore.DefaultTTL - time.Second)
	if got := get(t, l); got.Version.Version != "0.1.0" {
		t.Fatalf("within TTL: Get = %s, want the cached 0.1.0", got.Version.Version)
	}
	c.advance(time.Second)
	if got := get(t, l); got.Version.Version != "0.2.0" || got.Content != "two" {
		t.Fatalf("after TTL: Get = %s, want 0.2.0", got.Version.Version)
	}
	// Rollback: pin the old version again.
	if err := s.Pin(context.Background(), "report", "0.1.0"); err != nil {
		t.Fatal(err)
	}
	c.advance(skillstore.DefaultTTL)
	if got := get(t, l); got.Version.Version != "0.1.0" || got.Content != "one" {
		t.Fatalf("after rollback: Get = %s, want 0.1.0", got.Version.Version)
	}
}

func TestCustomTTL(t *testing.T) {
	s := &skillstoretest.MemStore{}
	l, c, _ := setup(t, s)
	l.TTL = 5 * time.Second
	putPin(t, s, version(t, "0.1.0", "one"))
	get(t, l)
	putPin(t, s, version(t, "0.2.0", "two"))
	c.advance(5 * time.Second)
	if got := get(t, l); got.Version.Version != "0.2.0" {
		t.Fatalf("Get = %s, want 0.2.0 after a 5 s TTL", got.Version.Version)
	}
}

func TestHashMismatchFallsBack(t *testing.T) {
	s := &skillstoretest.MemStore{}
	l, _, logs := setup(t, s)
	putPin(t, s, version(t, "0.1.0", "one"))
	s.Tamper("report", "0.1.0", "changed in the database")
	got := get(t, l)
	if got.Live || got.Fallback != skillstore.FallbackHashMismatch || got.Content != "embedded text" {
		t.Fatalf("Get = %+v, want the embedded copy for a hash mismatch", got)
	}
	line := logs.String()
	if !strings.Contains(line, "level=WARN") || !strings.Contains(line, "reason=hash_mismatch") ||
		!strings.Contains(line, "pinned=0.1.0") {
		t.Fatalf("log = %q", line)
	}
	if strings.Contains(line, "changed in the database") || strings.Contains(line, "embedded text") {
		t.Fatalf("log holds skill text: %q", line)
	}
}

func TestNoPinFallsBack(t *testing.T) {
	l, _, logs := setup(t, &skillstoretest.MemStore{})
	got := get(t, l)
	if got.Live || got.Fallback != skillstore.FallbackNoPin || got.Version.Version != "embedded" {
		t.Fatalf("Get = %+v, want the embedded copy", got)
	}
	if !strings.Contains(logs.String(), "reason=no_pin") {
		t.Fatalf("log = %q", logs.String())
	}
}

// countingStore counts Pinned calls.
type countingStore struct {
	*skillstoretest.MemStore
	calls atomic.Int32
}

func (s *countingStore) Pinned(ctx context.Context, skill string) (skillstore.Version, error) {
	s.calls.Add(1)
	return s.MemStore.Pinned(ctx, skill)
}

func TestStoreErrorFallsBackAndIsCached(t *testing.T) {
	s := &countingStore{MemStore: &skillstoretest.MemStore{}}
	l, c, logs := setup(t, s)
	putPin(t, s, version(t, "0.1.0", "one"))
	s.Err = errors.New("connection refused")
	for range 3 {
		if got := get(t, l); got.Fallback != skillstore.FallbackStoreError || got.Content != "embedded text" {
			t.Fatalf("Get = %+v, want the embedded copy", got)
		}
	}
	if n := s.calls.Load(); n != 1 {
		t.Fatalf("store asked %d times within TTL, want 1", n)
	}
	if strings.Count(logs.String(), "reason=store_error") != 1 {
		t.Fatalf("log = %q, want one line", logs.String())
	}
	s.Err = nil
	c.advance(skillstore.DefaultTTL)
	if got := get(t, l); !got.Live || got.Version.Version != "0.1.0" {
		t.Fatalf("after recovery: Get = %+v, want 0.1.0 live", got)
	}
}

// blockingStore answers once ctx ends.
type blockingStore struct{ skillstoretest.MemStore }

func (s *blockingStore) Pinned(ctx context.Context, _ string) (skillstore.Version, error) {
	<-ctx.Done()
	return skillstore.Version{}, ctx.Err()
}

func TestCanceledLoadIsNotCached(t *testing.T) {
	bs := &blockingStore{}
	l, _, _ := setup(t, bs)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	got, err := l.Get(ctx, "report")
	if err != nil || got.Fallback != skillstore.FallbackStoreError {
		t.Fatalf("Get = %+v, %v, want the embedded copy", got, err)
	}
	ms := &skillstoretest.MemStore{}
	putPin(t, ms, version(t, "0.1.0", "one"))
	l.Store = ms
	if got := get(t, l); !got.Live {
		t.Fatalf("Get after a canceled load = %+v, want a fresh live load", got)
	}
}

func TestUnknownSkill(t *testing.T) {
	l, _, logs := setup(t, &skillstoretest.MemStore{})
	if _, err := l.Get(context.Background(), "nope"); !errors.Is(err, skillstore.ErrUnknown) {
		t.Fatalf("Get = %v, want ErrUnknown", err)
	}
	if !strings.Contains(logs.String(), "level=WARN") {
		t.Fatalf("log = %q", logs.String())
	}
}

func TestUnknownSkillStoredOnly(t *testing.T) {
	s := &skillstoretest.MemStore{}
	l, _, _ := setup(t, s)
	v, _ := skillstore.NewVersion("survey", "1", "", "survey text", nil)
	putPin(t, s, v)
	got, err := l.Get(context.Background(), "survey")
	if err != nil || !got.Live || got.Content != "survey text" {
		t.Fatalf("Get = %+v, %v, want the stored version with no embedded copy", got, err)
	}
}

func TestDigest(t *testing.T) {
	a := skillstore.Digest("x", map[string]string{"a.json": "1", "b.md": "2"})
	b := skillstore.Digest("x", map[string]string{"b.md": "2", "a.json": "1"})
	if a != b || len(a) != 64 {
		t.Fatalf("Digest not stable or not hex: %s %s", a, b)
	}
	for name, d := range map[string]string{
		"content":      skillstore.Digest("y", map[string]string{"a.json": "1", "b.md": "2"}),
		"file text":    skillstore.Digest("x", map[string]string{"a.json": "1", "b.md": "3"}),
		"file name":    skillstore.Digest("x", map[string]string{"a.json": "1", "c.md": "2"}),
		"file dropped": skillstore.Digest("x", map[string]string{"a.json": "1"}),
		"no files":     skillstore.Digest("x", nil),
	} {
		if d == a {
			t.Errorf("Digest ignores %s", name)
		}
	}
	if skillstore.Digest("x", nil) != skillstore.Digest("x", map[string]string{}) {
		t.Error("nil and empty files differ")
	}
}

func TestNewVersionRejects(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"empty name": {"": "x"},
		"NUL":        {"a\x00b": "x"},
		"newline":    {"a\nb": "x"},
	} {
		if _, err := skillstore.NewVersion("report", "1", "", "c", files); !errors.Is(err, skillstore.ErrInvalid) {
			t.Errorf("%s: err = %v, want ErrInvalid", name, err)
		}
	}
	if _, err := skillstore.NewVersion("", "1", "", "c", nil); !errors.Is(err, skillstore.ErrInvalid) {
		t.Errorf("no skill: err = %v", err)
	}
	if _, err := skillstore.NewVersion("report", "", "", "c", nil); !errors.Is(err, skillstore.ErrInvalid) {
		t.Errorf("no version: err = %v", err)
	}
}
