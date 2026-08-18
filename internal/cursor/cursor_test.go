package cursor

import (
	"bytes"
	"path/filepath"
	"testing"

	"btree-index/internal/index"
)

func setupIndex(t *testing.T, n int) *index.Index {
	t.Helper()
	path := filepath.Join(t.TempDir(), "cursor.db")
	idx, err := index.Open(path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	for i := 0; i < n; i++ {
		k := []byte{byte(i >> 8), byte(i)}
		v := []byte{byte(i), 0xCC}
		if err := idx.Put(k, v); err != nil {
			t.Fatalf("put %d: %v", i, err)
		}
	}
	return idx
}

func TestCursorForward(t *testing.T) {
	idx := setupIndex(t, 50)
	defer idx.Close()

	c, err := New(idx, []byte{0, 10}, []byte{0, 30})
	if err != nil {
		t.Fatalf("new cursor: %v", err)
	}
	defer c.Close()

	count := 0
	var prev []byte
	for c.Valid() {
		k := c.Key()
		if prev != nil && bytes.Compare(prev, k) >= 0 {
			t.Fatalf("not in ascending order at count %d", count)
		}
		prev = k
		count++
		c.Next()
	}
	if err := c.Err(); err != nil {
		t.Fatalf("cursor err: %v", err)
	}
	if count != 21 {
		t.Fatalf("expected 21 entries, got %d", count)
	}
}

func TestCursorReverse(t *testing.T) {
	idx := setupIndex(t, 50)
	defer idx.Close()

	c, err := NewReverse(idx, []byte{0, 5}, []byte{0, 25})
	if err != nil {
		t.Fatalf("new reverse: %v", err)
	}
	defer c.Close()

	count := 0
	var prev []byte
	for c.Valid() {
		k := c.Key()
		if prev != nil && bytes.Compare(prev, k) <= 0 {
			t.Fatalf("not in descending order at count %d", count)
		}
		prev = k
		count++
		c.Next()
	}
	if count != 21 {
		t.Fatalf("expected 21 entries, got %d", count)
	}
}

func TestCursorCollectAndSkip(t *testing.T) {
	idx := setupIndex(t, 30)
	defer idx.Close()

	c, err := New(idx, []byte{0, 0}, []byte{0, 29})
	if err != nil {
		t.Fatalf("new: %v", err)
	}
	c.Skip(5)
	remaining, err := c.Collect()
	if err != nil {
		t.Fatalf("collect: %v", err)
	}
	if len(remaining) != 25 {
		t.Fatalf("expected 25 after skip 5, got %d", len(remaining))
	}
}

func TestCursorSeekAndPeek(t *testing.T) {
	idx := setupIndex(t, 20)
	defer idx.Close()

	c, err := New(idx, []byte{0, 0}, []byte{0, 19})
	if err != nil {
		t.Fatalf("new: %v", err)
	}
	defer c.Close()

	c.SeekLast()
	if !c.Valid() {
		t.Fatal("seek last should be valid")
	}
	if c.Key()[1] != 19 {
		t.Fatalf("seek last key = %v, want 19", c.Key())
	}

	c.SeekFirst()
	pk, ok := c.Peek()
	if !ok {
		t.Fatal("peek should succeed at start")
	}
	if pk[1] != 1 {
		t.Fatalf("peek key = %v, want 1", pk)
	}
}

func TestCursorInvalidRange(t *testing.T) {
	idx := setupIndex(t, 10)
	defer idx.Close()

	_, err := New(idx, []byte{0, 20}, []byte{0, 10})
	if err != ErrInvalidRange {
		t.Fatalf("expected ErrInvalidRange, got %v", err)
	}
}

func TestCursorClosedOps(t *testing.T) {
	idx := setupIndex(t, 10)
	defer idx.Close()

	c, err := New(idx, []byte{0, 0}, []byte{0, 9})
	if err != nil {
		t.Fatalf("new: %v", err)
	}
	if cerr := c.Close(); cerr != nil {
		t.Fatalf("close: %v", cerr)
	}
	if c.Valid() {
		t.Fatal("closed cursor should not be valid")
	}
	c.Next()
	if c.Err() != ErrClosed {
		t.Fatalf("expected ErrClosed, got %v", c.Err())
	}
}
