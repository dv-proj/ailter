package filter

import (
	"container/list"
	"sync"
)

// cache is a size-bounded LRU of resolved spans, keyed by a SHA-256 of the
// scanned string. Values are spans, never text.
type cache struct {
	mu    sync.Mutex
	max   int
	size  int
	items map[[32]byte]*list.Element
	lru   *list.List
}

type cacheEntry struct {
	key   [32]byte
	spans []span
}

const (
	cacheEntryCost = 64
	cacheSpanCost  = 24
)

func newCache(budget int) *cache {
	return &cache{max: budget, items: map[[32]byte]*list.Element{}, lru: list.New()}
}

func (c *cache) get(k [32]byte) ([]span, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	el, ok := c.items[k]
	if !ok {
		return nil, false
	}
	c.lru.MoveToFront(el)
	return el.Value.(*cacheEntry).spans, true
}

func (c *cache) put(k [32]byte, spans []span) {
	cost := cacheEntryCost + cacheSpanCost*len(spans)
	if cost > c.max {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.items[k]; ok {
		return
	}
	c.items[k] = c.lru.PushFront(&cacheEntry{key: k, spans: spans})
	c.size += cost
	for c.size > c.max {
		el := c.lru.Back()
		en := el.Value.(*cacheEntry)
		c.lru.Remove(el)
		delete(c.items, en.key)
		c.size -= cacheEntryCost + cacheSpanCost*len(en.spans)
	}
}
