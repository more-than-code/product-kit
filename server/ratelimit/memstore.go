package ratelimit

import (
	"context"
	"math/rand/v2"
	"sync"
	"time"
)

// MemStore is a Store in memory, for a product that one process serves. A
// restart forgets every window. Safe for concurrent use.
//
// It keeps one entry per bucket, the bucket's current window, and its
// memory is bounded. At the cap it first drops every bucket whose own window
// has ended (at most once a second, so a flood does not rescan it on every
// request). While it is still full of live buckets it makes room for a
// caller it has not seen by giving up one bucket it holds: of a few picked
// at random, one that is under its limit before one that is at it, then the
// one with the fewest hits, then the one that ends soonest. So a flood of
// fresh keys never gets other callers refused, and it does not reopen the
// door for a caller the limit is holding back; what a caller can gain from
// it is a few hits it had already used. A flood larger than the cap is not
// held to the limit as a whole (each of its keys still is): size the cap
// for the product, and put a stricter guard in front if that matters.
type MemStore struct {
	mu        sync.Mutex
	max       int
	hits      map[string]memHit
	keys      []string // every bucket held, in no order: what a full store picks from
	lastSweep time.Time
}

type memHit struct {
	start time.Time
	end   time.Time
	n     int
	full  bool // n reached the rule's limit: the bucket is refusing its caller
	idx   int  // where the bucket is in keys
}

// evictSample is how many buckets a full store looks at to choose the one
// it gives up. They are picked evenly at random from keys, not by the map's
// iteration order, which keeps old buckets next to each other.
const evictSample = 8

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
		h.full = h.n >= limit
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
					m.remove(k)
				}
			}
		}
		if len(m.hits) >= m.max {
			m.evictOne()
		}
	}
	idx := len(m.keys)
	if ok {
		idx = h.idx // the bucket's earlier window is replaced
	} else {
		m.keys = append(m.keys, bucket)
	}
	m.hits[bucket] = memHit{start: windowStart, end: windowStart.Add(window), n: 1, full: limit <= 1, idx: idx}
	return true
}

// evictOne drops the bucket that costs least to forget among evictSample of
// them. Called with the lock held and at least one bucket.
func (m *MemStore) evictOne() {
	victim := m.keys[rand.IntN(len(m.keys))]
	for range evictSample - 1 {
		if k := m.keys[rand.IntN(len(m.keys))]; cheaper(m.hits[k], m.hits[victim]) {
			victim = k
		}
	}
	m.remove(victim)
}

// remove forgets one bucket. Called with the lock held.
func (m *MemStore) remove(bucket string) {
	h, ok := m.hits[bucket]
	if !ok {
		return
	}
	last := m.keys[len(m.keys)-1]
	m.keys[h.idx] = last
	moved := m.hits[last]
	moved.idx = h.idx
	m.hits[last] = moved
	m.keys = m.keys[:len(m.keys)-1]
	delete(m.hits, bucket)
}

// cheaper reports whether forgetting a costs less than forgetting b.
func cheaper(a, b memHit) bool {
	if a.full != b.full {
		return !a.full
	}
	if a.n != b.n {
		return a.n < b.n
	}
	return a.end.Before(b.end)
}

// Count is the Counter method: the bucket's count in the window that
// starts at windowStart, zero when the store holds no such window (or gave
// the bucket up to make room).
func (m *MemStore) Count(_ context.Context, bucket string, windowStart time.Time) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if h, ok := m.hits[bucket]; ok && h.start.Equal(windowStart) {
		return h.n, nil
	}
	return 0, nil
}

// Prune is the Store method.
func (m *MemStore) Prune(_ context.Context, before time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for k, h := range m.hits {
		if h.start.Before(before) {
			m.remove(k)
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
