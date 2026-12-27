// Package skillstoretest has an in-memory skillstore.Store for tests and Run,
// the contract every product's Store must pass.
package skillstoretest

import (
	"context"
	"errors"
	"maps"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/skillstore"
)

// MemStore is a skillstore.Store in memory, safe for concurrent use.
type MemStore struct {
	// Err, when set, is returned by every method.
	Err error

	mu       sync.Mutex
	versions map[string][]stored // by skill, oldest first
	pins     map[string]string
	seq      int
}

type stored struct {
	v   skillstore.Version
	seq int
}

// Put stores v, as skillstore.Store says.
func (s *MemStore) Put(_ context.Context, v skillstore.Version) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Err != nil {
		return s.Err
	}
	for _, old := range s.versions[v.Skill] {
		if old.v.Version == v.Version {
			if old.v.SHA256 != v.SHA256 {
				return skillstore.ErrConflict
			}
			return nil
		}
	}
	if s.versions == nil {
		s.versions = map[string][]stored{}
	}
	s.seq++
	v.Files = maps.Clone(v.Files)
	v.CreatedAt = time.Now()
	s.versions[v.Skill] = append(s.versions[v.Skill], stored{v, s.seq})
	return nil
}

// Pin makes version live for skill.
func (s *MemStore) Pin(_ context.Context, skill, version string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Err != nil {
		return s.Err
	}
	if _, ok := s.find(skill, version); !ok {
		return skillstore.ErrNotFound
	}
	if s.pins == nil {
		s.pins = map[string]string{}
	}
	s.pins[skill] = version
	return nil
}

// Pinned is the live version of skill.
func (s *MemStore) Pinned(_ context.Context, skill string) (skillstore.Version, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Err != nil {
		return skillstore.Version{}, s.Err
	}
	version, ok := s.pins[skill]
	if !ok {
		return skillstore.Version{}, skillstore.ErrNotFound
	}
	v, _ := s.find(skill, version)
	return v, nil
}

// Versions lists skill's versions, newest first.
func (s *MemStore) Versions(_ context.Context, skill string) ([]skillstore.Version, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Err != nil {
		return nil, s.Err
	}
	list := append([]stored(nil), s.versions[skill]...)
	sort.Slice(list, func(i, j int) bool { return list[i].seq > list[j].seq })
	out := make([]skillstore.Version, 0, len(list))
	for _, st := range list {
		v := st.v
		v.Files = maps.Clone(v.Files)
		out = append(out, v)
	}
	return out, nil
}

// Tamper replaces the stored text of skill's version without changing its
// SHA256, as a bad write or a hand edit in the database would.
func (s *MemStore) Tamper(skill, version, content string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, st := range s.versions[skill] {
		if st.v.Version == version {
			s.versions[skill][i].v.Content = content
		}
	}
}

func (s *MemStore) find(skill, version string) (skillstore.Version, bool) {
	for _, st := range s.versions[skill] {
		if st.v.Version == version {
			v := st.v
			v.Files = maps.Clone(v.Files)
			return v, true
		}
	}
	return skillstore.Version{}, false
}

// Run checks a Store against the rules skillstore.Store states. newStore
// returns an empty store for each subtest.
func Run(t *testing.T, newStore func(t *testing.T) skillstore.Store) {
	ctx := context.Background()
	mustVersion := func(t *testing.T, skill, version, content string, files map[string]string) skillstore.Version {
		t.Helper()
		v, err := skillstore.NewVersion(skill, version, "skill-forge@"+version, content, files)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}

	t.Run("round trip", func(t *testing.T) {
		s := newStore(t)
		v := mustVersion(t, "report", "0.1.0", "Write the report.\n", map[string]string{"rubric.json": `{"a":1}`})
		if err := s.Put(ctx, v); err != nil {
			t.Fatal(err)
		}
		if err := s.Pin(ctx, "report", "0.1.0"); err != nil {
			t.Fatal(err)
		}
		got, err := s.Pinned(ctx, "report")
		if err != nil {
			t.Fatal(err)
		}
		if got.Skill != v.Skill || got.Version != v.Version || got.Source != v.Source ||
			got.Content != v.Content || got.SHA256 != v.SHA256 || !maps.Equal(got.Files, v.Files) {
			t.Fatalf("Pinned = %+v, want %+v", got, v)
		}
		if !got.Verify() {
			t.Fatal("stored version does not verify")
		}
		if got.CreatedAt.IsZero() {
			t.Fatal("CreatedAt not set")
		}
	})

	t.Run("no files", func(t *testing.T) {
		s := newStore(t)
		v := mustVersion(t, "chat", "1", "System prompt.", nil)
		if err := s.Put(ctx, v); err != nil {
			t.Fatal(err)
		}
		if err := s.Pin(ctx, "chat", "1"); err != nil {
			t.Fatal(err)
		}
		got, err := s.Pinned(ctx, "chat")
		if err != nil || !got.Verify() || len(got.Files) != 0 {
			t.Fatalf("Pinned = %+v, %v", got, err)
		}
	})

	t.Run("not found", func(t *testing.T) {
		s := newStore(t)
		if _, err := s.Pinned(ctx, "report"); !errors.Is(err, skillstore.ErrNotFound) {
			t.Fatalf("Pinned with no pin = %v, want ErrNotFound", err)
		}
		if err := s.Pin(ctx, "report", "9.9.9"); !errors.Is(err, skillstore.ErrNotFound) {
			t.Fatalf("Pin of an unknown version = %v, want ErrNotFound", err)
		}
		list, err := s.Versions(ctx, "report")
		if err != nil || len(list) != 0 {
			t.Fatalf("Versions = %v, %v, want none", list, err)
		}
	})

	t.Run("put is idempotent and never overwrites", func(t *testing.T) {
		s := newStore(t)
		v := mustVersion(t, "report", "0.1.0", "one", nil)
		if err := s.Put(ctx, v); err != nil {
			t.Fatal(err)
		}
		if err := s.Put(ctx, v); err != nil {
			t.Fatalf("Put again = %v, want nil", err)
		}
		other := mustVersion(t, "report", "0.1.0", "two", nil)
		if err := s.Put(ctx, other); !errors.Is(err, skillstore.ErrConflict) {
			t.Fatalf("Put of other text = %v, want ErrConflict", err)
		}
		if err := s.Pin(ctx, "report", "0.1.0"); err != nil {
			t.Fatal(err)
		}
		got, err := s.Pinned(ctx, "report")
		if err != nil || got.Content != "one" {
			t.Fatalf("Pinned = %q, %v, want the first text", got.Content, err)
		}
	})

	t.Run("pin switch, rollback and versions kept", func(t *testing.T) {
		s := newStore(t)
		for _, ver := range []string{"0.1.0", "0.2.0"} {
			if err := s.Put(ctx, mustVersion(t, "report", ver, "text "+ver, nil)); err != nil {
				t.Fatal(err)
			}
		}
		if err := s.Put(ctx, mustVersion(t, "other", "0.1.0", "x", nil)); err != nil {
			t.Fatal(err)
		}
		for _, ver := range []string{"0.2.0", "0.1.0"} {
			if err := s.Pin(ctx, "report", ver); err != nil {
				t.Fatal(err)
			}
			got, err := s.Pinned(ctx, "report")
			if err != nil || got.Version != ver {
				t.Fatalf("after Pin %s: Pinned = %s, %v", ver, got.Version, err)
			}
		}
		list, err := s.Versions(ctx, "report")
		if err != nil {
			t.Fatal(err)
		}
		if len(list) != 2 {
			t.Fatalf("Versions = %d, want 2 (other skills left out)", len(list))
		}
		for i := 1; i < len(list); i++ {
			if list[i].CreatedAt.After(list[i-1].CreatedAt) {
				t.Fatal("Versions not newest first")
			}
		}
		for _, v := range list {
			if !v.Verify() {
				t.Fatalf("listed %s does not verify", v.Version)
			}
		}
	})
}
