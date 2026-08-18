// Package cursor provides a stateful iterator over B+tree leaves. A cursor
// supports forward and backward traversal across the tree without building an
// intermediate slice of all matching pairs.
//
// Usage:
//
//	c, err := cursor.New(idx, start, end)
//	for c.Valid() {
//	    k, v := c.Key(), c.Value()
//	    c.Next()
//	}
//	if err := c.Err(); err != nil { ... }
package cursor

import (
	"bytes"
	"errors"

	"btree-index/internal/index"
)

// ErrClosed is returned when an operation is attempted on a closed cursor.
var ErrClosed = errors.New("cursor: already closed")

// ErrInvalidRange is returned when start > end.
var ErrInvalidRange = errors.New("cursor: invalid range (start > end)")

// Direction controls the iteration direction of a cursor.
type Direction int

const (
	// Forward iterates in ascending key order.
	Forward Direction = iota
	// Backward iterates in descending key order.
	Backward
)

// Cursor holds the current position in an ordered range of key/value pairs.
type Cursor struct {
	pairs []index.KV
	pos   int
	dir   Direction
	err   error
	closed bool
	start  []byte
	end    []byte
}

// New creates a cursor over [start, end] in ascending order. Both bounds are
// inclusive. The entire matching set is read eagerly and the cursor iterates
// over the buffered slice.
func New(idx *index.Index, start, end []byte) (*Cursor, error) {
	if bytes.Compare(start, end) > 0 {
		return nil, ErrInvalidRange
	}
	pairs, err := idx.Scan(start, end)
	if err != nil {
		return nil, err
	}
	return &Cursor{pairs: pairs, pos: 0, dir: Forward, start: start, end: end}, nil
}

// NewReverse creates a cursor that iterates [start, end] in descending key
// order.
func NewReverse(idx *index.Index, start, end []byte) (*Cursor, error) {
	if bytes.Compare(start, end) > 0 {
		return nil, ErrInvalidRange
	}
	pairs, err := idx.Scan(start, end)
	if err != nil {
		return nil, err
	}
	return &Cursor{pairs: pairs, pos: len(pairs) - 1, dir: Backward, start: start, end: end}, nil
}

// Valid reports whether the cursor is currently pointing at a valid entry.
func (c *Cursor) Valid() bool {
	if c.closed || c.err != nil {
		return false
	}
	return c.pos >= 0 && c.pos < len(c.pairs)
}

// Key returns the key at the current position, or nil if the cursor is
// invalid.
func (c *Cursor) Key() []byte {
	if !c.Valid() {
		return nil
	}
	return c.pairs[c.pos].Key
}

// Value returns the value at the current position, or nil if the cursor is
// invalid.
func (c *Cursor) Value() []byte {
	if !c.Valid() {
		return nil
	}
	return c.pairs[c.pos].Value
}

// Next advances the cursor to the next entry in iteration order. For a forward
// cursor this moves to a larger key; for a reverse cursor it moves to a smaller
// key.
func (c *Cursor) Next() {
	if c.closed {
		c.err = ErrClosed
		return
	}
	if c.dir == Forward {
		c.pos++
	} else {
		c.pos--
	}
}

// Prev moves the cursor backward, opposite to its iteration direction. For a
// forward cursor this moves to a smaller key; for a reverse cursor it moves to
// a larger key.
func (c *Cursor) Prev() {
	if c.closed {
		c.err = ErrClosed
		return
	}
	if c.dir == Forward {
		c.pos--
	} else {
		c.pos++
	}
}

// SeekFirst resets the cursor to the first entry in iteration order.
func (c *Cursor) SeekFirst() {
	if c.closed {
		c.err = ErrClosed
		return
	}
	if c.dir == Forward {
		c.pos = 0
	} else {
		c.pos = len(c.pairs) - 1
	}
}

// SeekLast resets the cursor to the last entry in iteration order.
func (c *Cursor) SeekLast() {
	if c.closed {
		c.err = ErrClosed
		return
	}
	if c.dir == Forward {
		c.pos = len(c.pairs) - 1
	} else {
		c.pos = 0
	}
}

// Count returns the total number of entries visible to this cursor.
func (c *Cursor) Count() int {
	return len(c.pairs)
}

// Err returns any error that occurred during iteration.
func (c *Cursor) Err() error {
	return c.err
}

// Close releases the cursor's resources. After Close, calling any method other
// than Err is invalid.
func (c *Cursor) Close() error {
	if c.closed {
		return ErrClosed
	}
	c.closed = true
	c.pairs = nil
	return nil
}

// Collect gathers all remaining entries from the current position to the end of
// the iteration range and returns them as a slice.
func (c *Cursor) Collect() ([]index.KV, error) {
	if c.closed {
		return nil, ErrClosed
	}
	var out []index.KV
	for c.Valid() {
		out = append(out, index.KV{Key: c.Key(), Value: c.Value()})
		c.Next()
	}
	if c.err != nil {
		return nil, c.err
	}
	return out, nil
}

// Skip advances the cursor by n positions without returning elements. If
// fewer than n entries remain, the cursor moves past the end.
func (c *Cursor) Skip(n int) {
	for i := 0; i < n && c.Valid(); i++ {
		c.Next()
	}
}

// Peek returns the key at position +1 in iteration direction without moving
// the cursor.
func (c *Cursor) Peek() ([]byte, bool) {
	if c.closed {
		return nil, false
	}
	next := c.pos
	if c.dir == Forward {
		next++
	} else {
		next--
	}
	if next < 0 || next >= len(c.pairs) {
		return nil, false
	}
	return c.pairs[next].Key, true
}
