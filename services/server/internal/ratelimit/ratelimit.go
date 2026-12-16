// Package ratelimit holds a bounded set of token buckets keyed by string:
// one bucket per IP block, per account, and so on. It is lost on restart.
package ratelimit

import (
	"container/list"
	"sync"
	"time"
)

// Buckets is a set of token buckets with the same rate and burst. Memory is
// bounded by max: when full, the bucket used longest ago is dropped, which
// only gives that key a fresh burst. Safe for concurrent use.
type Buckets struct {
	rate  float64
	burst float64
	max   int

	mu      sync.Mutex
	buckets map[string]*bucket
	lru     *list.List // front: most recently used
}

type bucket struct {
	key    string
	tokens float64
	last   time.Time
	elem   *list.Element
}

// New returns an empty set: rate tokens per second, at most burst tokens,
// at most maxKeys keys (at least 1).
func New(rate float64, burst, maxKeys int) *Buckets {
	return &Buckets{rate: rate, burst: float64(burst), max: max(maxKeys, 1), buckets: map[string]*bucket{}, lru: list.New()}
}

// Allow takes one token from key's bucket. When the bucket is empty it
// returns false and how long until a token is back (at least one second,
// suitable for Retry-After).
func (b *Buckets) Allow(key string, now time.Time) (retryAfter time.Duration, ok bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	k, found := b.buckets[key]
	if !found {
		for b.lru.Len() >= b.max {
			old := b.lru.Remove(b.lru.Back()).(*bucket)
			delete(b.buckets, old.key)
		}
		k = &bucket{key: key, tokens: b.burst, last: now}
		k.elem = b.lru.PushFront(k)
		b.buckets[key] = k
	} else {
		b.lru.MoveToFront(k.elem)
		if dt := now.Sub(k.last).Seconds(); dt > 0 {
			k.tokens = min(b.burst, k.tokens+dt*b.rate)
			k.last = now
		}
	}
	if k.tokens < 1 {
		wait := time.Duration((1 - k.tokens) / b.rate * float64(time.Second))
		return max(wait, time.Second), false
	}
	k.tokens--
	return 0, true
}

// Len is the number of remembered keys.
func (b *Buckets) Len() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.lru.Len()
}
