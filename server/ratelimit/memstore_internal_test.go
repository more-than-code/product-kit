package ratelimit

import (
	"fmt"
	"testing"
	"time"
)

// keys and hits name the same buckets, and each bucket knows its place,
// through new windows, eviction, the sweep and Prune.
func TestMemStoreKeyListMatchesTheMap(t *testing.T) {
	check := func(m *MemStore, when string) {
		t.Helper()
		if len(m.keys) != len(m.hits) {
			t.Fatalf("%s: %d keys, %d buckets", when, len(m.keys), len(m.hits))
		}
		for i, k := range m.keys {
			if h, ok := m.hits[k]; !ok || h.idx != i {
				t.Fatalf("%s: keys[%d]=%q, bucket %v idx %d", when, i, k, ok, h.idx)
			}
		}
	}
	m := NewMemStore(50)
	t0 := time.Unix(3600*1000, 0).UTC()
	for i := range 200 {
		m.takeWindow(fmt.Sprintf("a:%d", i%70), t0, t0, time.Minute, 3)
	}
	check(m, "after eviction")
	// The same buckets in their next window replace the old entries.
	t1 := t0.Add(time.Minute)
	for i := range 30 {
		m.takeWindow(fmt.Sprintf("a:%d", i), t1, t1, time.Minute, 3)
	}
	check(m, "after a new window")
	// Every window has ended: the sweep empties the store.
	t2 := t0.Add(10 * time.Minute)
	m.takeWindow("b:new", t2, t2, time.Minute, 3)
	check(m, "after the sweep")
	if len(m.hits) > 1+30 {
		t.Errorf("%d buckets after the sweep", len(m.hits))
	}
	m.Prune(t.Context(), t2.Add(time.Hour))
	check(m, "after Prune")
	if len(m.hits) != 0 {
		t.Errorf("%d buckets after Prune", len(m.hits))
	}
}
