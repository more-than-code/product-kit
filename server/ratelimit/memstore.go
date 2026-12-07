package ratelimit

import (
	"context"
	"sync"
	"time"
)

// MemStore is a Store in memory, for a product that one process serves. A
// restart forgets every window. Safe for concurrent use.
//
// It keeps one entry per bucket, the bucket's current window, and its
// memory is bounded: at the cap it drops every bucket whose own window has
// ended (at most once a second, so a flood does not rescan it on every
// request), and while it is still full it refuses a bucket it does not hold
// yet. Counts already held are never dropped early, so a flood of fresh
// keys cannot reset anyone's limit; what it can do, with more live keys
// than the cap, is get new callers refused until windows end. Size the cap
// for the product, and give a route with a long window its own MemStore if
// that matters.
type MemStore struct {
	mu        sync.Mutex
	max       int
	hits      map[string]memHit
	lastSweep time.Time
}

type memHit struct {
	start time.Time
	end   time.Time
	n     int
}

// DefaultMaxBuckets is the cap of a MemStore made with NewMemStore(0): a few
// tens of megabytes at most.
const DefaultMaxBuckets = 100000

// NewMemStore returns an empty MemStore that holds at most maxBuckets
// buckets; zero or less means DefaultMaxBuckets.
func NewMemStore(maxBuckets int) *MemStore {
	if maxBuckets <= 0 {
		maxBuckets = DefaultMaxBuckets
	}
	return &MemStore{max: maxBuckets, hits: map[string]memHit{}}
}

// Take is the Store method. Called directly it does not know the rule's
// window, so the bucket counts as live for PruneAfter; a Limiter passes the
// window itself.
func (m *MemStore) Take(_ context.Context, bucket string, windowStart time.Time, limit int) (bool, error) {
	return m.takeWindow(bucket, windowStart, windowStart, PruneAfter, limit), nil
}

// takeWindow is Take with the time and the rule's window, which the Limiter
// knows: the entry keeps its window's end, so it can be dropped the moment
// the window is over.
func (m *MemStore) takeWindow(bucket string, now, windowStart time.Time, window time.Duration, limit int) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	h, ok := m.hits[bucket]
	if ok && h.start.Equal(windowStart) {
		if h.n >= limit {
			return false
		}
		h.n++
		m.hits[bucket] = h
		return true
	}
	if limit < 1 {
		return false
	}
	if !ok && len(m.hits) >= m.max {
		if d := now.Sub(m.lastSweep); d >= time.Second || d < 0 {
			m.lastSweep = now
			for k, e := range m.hits {
				if !e.end.After(now) {
					delete(m.hits, k)
				}
			}
		}
		if len(m.hits) >= m.max {
			return false
		}
	}
	m.hits[bucket] = memHit{start: windowStart, end: windowStart.Add(window), n: 1}
	return true
}

// Prune is the Store method.
func (m *MemStore) Prune(_ context.Context, before time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for k, h := range m.hits {
		if h.start.Before(before) {
			delete(m.hits, k)
		}
	}
	return nil
}

// Len is the number of buckets held, for tests and metrics.
func (m *MemStore) Len() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.hits)
}
