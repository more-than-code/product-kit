package ratelimit

import (
	"context"
	"sync"
	"time"
)

// MemStore is a Store in memory, for a product that one process serves. A
// restart forgets every window. Safe for concurrent use.
//
// It keeps one entry per bucket, the bucket's latest window. Past MaxBuckets
// entries it drops the buckets whose window has ended, at most once per
// window start, so a flood of fresh keys neither grows it without end nor
// rescans it on every request.
type MemStore struct {
	mu        sync.Mutex
	maxWindow time.Duration
	max       int
	hits      map[string]memHit
	lastSweep time.Time
}

type memHit struct {
	start time.Time
	n     int
}

// MaxBuckets is how many buckets a MemStore holds before it sweeps.
const MaxBuckets = 10000

// NewMemStore returns an empty MemStore. maxWindow is the longest window of
// any Rule counted in it: a bucket that started longer ago than that has
// ended and may be dropped. Zero means PruneAfter.
func NewMemStore(maxWindow time.Duration) *MemStore {
	if maxWindow <= 0 {
		maxWindow = PruneAfter
	}
	return &MemStore{maxWindow: maxWindow, max: MaxBuckets, hits: map[string]memHit{}}
}

// Take is the Store method.
func (m *MemStore) Take(_ context.Context, bucket string, windowStart time.Time, limit int) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	h, ok := m.hits[bucket]
	if ok && h.start.Equal(windowStart) {
		if h.n >= limit {
			return false, nil
		}
		h.n++
		m.hits[bucket] = h
		return true, nil
	}
	if limit < 1 {
		return false, nil
	}
	if !ok && len(m.hits) >= m.max && !windowStart.Equal(m.lastSweep) {
		m.lastSweep = windowStart
		m.prune(windowStart.Add(-m.maxWindow))
	}
	m.hits[bucket] = memHit{start: windowStart, n: 1}
	return true, nil
}

// Prune is the Store method.
func (m *MemStore) Prune(_ context.Context, before time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.prune(before)
	return nil
}

func (m *MemStore) prune(before time.Time) {
	for k, h := range m.hits {
		if h.start.Before(before) {
			delete(m.hits, k)
		}
	}
}

// Len is the number of buckets held, for tests and metrics.
func (m *MemStore) Len() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.hits)
}
