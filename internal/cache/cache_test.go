package cache

import (
	"testing"
)

func TestCacheGetPut(t *testing.T) {
	c := New(4)
	defer c.Close()

	c.Put(1, []byte("page-1"))
	c.Put(2, []byte("page-2"))
	c.Put(3, []byte("page-3"))

	got, ok := c.Get(1)
	if !ok || string(got) != "page-1" {
		t.Fatalf("get(1) = %q, %v", got, ok)
	}
	if c.Len() != 3 {
		t.Fatalf("len = %d, want 3", c.Len())
	}
}

func TestCacheEviction(t *testing.T) {
	c := New(3)
	defer c.Close()

	c.Put(1, []byte("a"))
	c.Put(2, []byte("b"))
	c.Put(3, []byte("c"))
	// This should evict page 1 (LRU).
	c.Put(4, []byte("d"))

	if _, ok := c.Get(1); ok {
		t.Fatal("page 1 should have been evicted")
	}
	if _, ok := c.Get(4); !ok {
		t.Fatal("page 4 should be present")
	}
	_, _, evictions := c.Stats()
	if evictions != 1 {
		t.Fatalf("evictions = %d, want 1", evictions)
	}
}

func TestCacheLRUPromote(t *testing.T) {
	c := New(3)
	defer c.Close()

	c.Put(1, []byte("a"))
	c.Put(2, []byte("b"))
	c.Put(3, []byte("c"))
	// Access 1, making 2 the new LRU.
	c.Get(1)
	c.Put(4, []byte("d"))

	if _, ok := c.Get(2); ok {
		t.Fatal("page 2 should have been evicted (LRU)")
	}
	if _, ok := c.Get(1); !ok {
		t.Fatal("page 1 should still be present")
	}
}

func TestCacheInvalidate(t *testing.T) {
	c := New(10)
	defer c.Close()

	c.Put(5, []byte("data"))
	c.Invalidate(5)
	if c.Contains(5) {
		t.Fatal("page 5 should be invalidated")
	}
}

func TestCacheDirtyFlush(t *testing.T) {
	c := New(10)
	defer c.Close()

	c.PutDirty(1, []byte("dirty-1"))
	c.PutDirty(2, []byte("dirty-2"))
	c.Put(3, []byte("clean-3"))

	if c.DirtyCount() != 2 {
		t.Fatalf("dirty = %d, want 2", c.DirtyCount())
	}

	flushed := map[PageID][]byte{}
	err := c.Flush(func(id PageID, data []byte) error {
		flushed[id] = data
		return nil
	})
	if err != nil {
		t.Fatalf("flush: %v", err)
	}
	if len(flushed) != 2 {
		t.Fatalf("flushed %d pages, want 2", len(flushed))
	}
	if c.DirtyCount() != 0 {
		t.Fatalf("dirty after flush = %d, want 0", c.DirtyCount())
	}
}

func TestCacheHitRate(t *testing.T) {
	c := New(10)
	defer c.Close()

	c.Put(1, []byte("x"))
	c.Get(1)  // hit
	c.Get(1)  // hit
	c.Get(99) // miss

	rate := c.HitRate()
	// 2 hits / 3 total = 66.67%
	if rate < 66 || rate > 67 {
		t.Fatalf("hit rate = %.2f, want ~66.67", rate)
	}
}

func TestCacheClear(t *testing.T) {
	c := New(10)
	c.Put(1, []byte("a"))
	c.Put(2, []byte("b"))
	c.Clear()
	if c.Len() != 0 {
		t.Fatalf("len after clear = %d", c.Len())
	}
}

func TestCacheUpdate(t *testing.T) {
	c := New(10)
	defer c.Close()

	c.Put(1, []byte("old"))
	c.Put(1, []byte("new"))
	got, _ := c.Get(1)
	if string(got) != "new" {
		t.Fatalf("after update: %q", got)
	}
	// Update shouldn't increase length.
	if c.Len() != 1 {
		t.Fatalf("len = %d, want 1", c.Len())
	}
}
