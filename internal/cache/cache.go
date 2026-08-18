// Package cache implements a fixed-size LRU page cache that sits between the
// B+tree logic and the pager. Hot pages are kept in memory to reduce disk I/O.
// When the cache reaches its capacity, the least recently used page is evicted.
//
// The cache is safe for concurrent use by multiple goroutines.
package cache

import (
	"container/list"
	"errors"
	"sync"
)

// ErrClosed is returned when operations are attempted on a closed cache.
var ErrClosed = errors.New("cache: closed")

// PageID mirrors the pager's page identifier.
type PageID = uint32

// entry is a single cached page.
type entry struct {
	id   PageID
	data []byte
	dirty bool
}

// Cache is a fixed-capacity LRU cache for page buffers.
type Cache struct {
	mu       sync.Mutex
	cap      int
	items    map[PageID]*list.Element
	order    *list.List
	hits     int64
	misses   int64
	evictions int64
	closed   bool
}

// New creates a cache with the given capacity (number of pages).
func New(capacity int) *Cache {
	if capacity < 1 {
		capacity = 1
	}
	return &Cache{
		cap:   capacity,
		items: make(map[PageID]*list.Element, capacity),
		order: list.New(),
	}
}

// Get retrieves a page from the cache. Returns the data and true if found,
// or nil and false if absent.
func (c *Cache) Get(id PageID) ([]byte, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return nil, false
	}
	el, ok := c.items[id]
	if !ok {
		c.misses++
		return nil, false
	}
	c.hits++
	c.order.MoveToFront(el)
	e := el.Value.(*entry)
	// Return a copy so callers cannot corrupt the cache.
	out := make([]byte, len(e.data))
	copy(out, e.data)
	return out, true
}

// Put inserts or updates a page in the cache. If the cache is at capacity the
// least recently used page is evicted.
func (c *Cache) Put(id PageID, data []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return
	}
	if el, ok := c.items[id]; ok {
		c.order.MoveToFront(el)
		e := el.Value.(*entry)
		e.data = cloneBytes(data)
		return
	}
	// Evict if full.
	if c.order.Len() >= c.cap {
		c.evict()
	}
	e := &entry{id: id, data: cloneBytes(data)}
	el := c.order.PushFront(e)
	c.items[id] = el
}

// PutDirty marks a cached page as dirty (modified but not yet flushed).
func (c *Cache) PutDirty(id PageID, data []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return
	}
	if el, ok := c.items[id]; ok {
		c.order.MoveToFront(el)
		e := el.Value.(*entry)
		e.data = cloneBytes(data)
		e.dirty = true
		return
	}
	if c.order.Len() >= c.cap {
		c.evict()
	}
	e := &entry{id: id, data: cloneBytes(data), dirty: true}
	el := c.order.PushFront(e)
	c.items[id] = el
}

// Invalidate removes a specific page from the cache without flushing.
func (c *Cache) Invalidate(id PageID) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if el, ok := c.items[id]; ok {
		c.order.Remove(el)
		delete(c.items, id)
	}
}

// Flush calls the given callback for every dirty page and marks them clean.
// This allows the cache to be flushed to the pager without knowing about it.
func (c *Cache) Flush(write func(id PageID, data []byte) error) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, el := range c.items {
		e := el.Value.(*entry)
		if e.dirty {
			if err := write(e.id, e.data); err != nil {
				return err
			}
			e.dirty = false
		}
	}
	return nil
}

// Clear removes all entries from the cache.
func (c *Cache) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.items = make(map[PageID]*list.Element, c.cap)
	c.order.Init()
}

// Len returns the current number of cached pages.
func (c *Cache) Len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.order.Len()
}

// Cap returns the maximum capacity.
func (c *Cache) Cap() int { return c.cap }

// Stats returns cache hit/miss/eviction counters.
func (c *Cache) Stats() (hits, misses, evictions int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.hits, c.misses, c.evictions
}

// HitRate returns the cache hit rate as a percentage [0, 100].
func (c *Cache) HitRate() float64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	total := c.hits + c.misses
	if total == 0 {
		return 0
	}
	return float64(c.hits) / float64(total) * 100
}

// Close marks the cache as closed. Further operations will be no-ops.
func (c *Cache) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.closed = true
	c.items = nil
	c.order = nil
	return nil
}

// Contains checks whether the cache contains a page without promoting it.
func (c *Cache) Contains(id PageID) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	_, ok := c.items[id]
	return ok
}

// DirtyCount returns the number of dirty pages in the cache.
func (c *Cache) DirtyCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := 0
	for el := c.order.Front(); el != nil; el = el.Next() {
		if el.Value.(*entry).dirty {
			n++
		}
	}
	return n
}

// evict removes the least recently used element. Must be called with mu held.
func (c *Cache) evict() {
	back := c.order.Back()
	if back == nil {
		return
	}
	e := back.Value.(*entry)
	c.order.Remove(back)
	delete(c.items, e.id)
	c.evictions++
}

// cloneBytes duplicates a byte slice.
func cloneBytes(b []byte) []byte {
	out := make([]byte, len(b))
	copy(out, b)
	return out
}
