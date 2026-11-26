// Package sellercache memoises per-seller Enrich lookups: many listings share a seller, requests are rate-limited.
package sellercache

import (
	"sync"
	"time"
)

const TTL = 24 * time.Hour

// Cache: zero value ready.
type Cache[T any] struct {
	mu sync.Mutex
	m  map[string]entry[T]
}

type entry[T any] struct {
	v  T
	at time.Time
}

func (c *Cache[T]) Get(id string) (T, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.m[id]
	if !ok || time.Since(e.at) > TTL {
		var zero T
		return zero, false
	}
	return e.v, true
}

func (c *Cache[T]) Put(id string, v T) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	if c.m == nil {
		c.m = map[string]entry[T]{}
	}
	for k, e := range c.m {
		if now.Sub(e.at) > TTL {
			delete(c.m, k)
		}
	}
	c.m[id] = entry[T]{v, now}
}
