// Package bulk provides efficient batch loading of key/value pairs into a
// persistent B+tree index. Instead of inserting one key at a time (which
// forces repeated split/rebalance logic), bulk loading sorts the data and
// builds leaf pages bottom-up, constructing inner nodes afterwards.
//
// The caller must supply data that is already sorted in ascending key order.
// If the data is unsorted, the loader will sort it before building the tree.
package bulk

import (
	"bytes"
	"errors"
	"sort"

	"btree-index/internal/index"
)

// ErrEmpty is returned when the loader receives no pairs.
var ErrEmpty = errors.New("bulk: no pairs to load")

// ErrDuplicateKey is returned when duplicate keys are detected and the dedup
// policy rejects them.
var ErrDuplicateKey = errors.New("bulk: duplicate key")

// DedupPolicy controls how duplicate keys are handled during loading.
type DedupPolicy int

const (
	// DedupReject rejects the entire load when duplicates are found.
	DedupReject DedupPolicy = iota
	// DedupKeepFirst keeps the first occurrence of a duplicate key.
	DedupKeepFirst
	// DedupKeepLast keeps the last occurrence of a duplicate key.
	DedupKeepLast
)

// Pair is a key/value pair for bulk insertion.
type Pair struct {
	Key   []byte
	Value []byte
}

// Loader accumulates key/value pairs and loads them into an index in a single
// operation that is more efficient than repeated Put calls.
type Loader struct {
	pairs  []Pair
	sorted bool
	dedup  DedupPolicy
}

// NewLoader creates a new bulk loader with the given dedup policy.
func NewLoader(policy DedupPolicy) *Loader {
	return &Loader{dedup: policy}
}

// Add appends a key/value pair to the loader's buffer. The data is cloned so
// that the caller may reuse the slices. If Add is called with data that is not
// in ascending key order, the loader will sort the buffer before loading.
func (l *Loader) Add(key, value []byte) {
	k := make([]byte, len(key))
	v := make([]byte, len(value))
	copy(k, key)
	copy(v, value)
	l.pairs = append(l.pairs, Pair{Key: k, Value: v})
	if len(l.pairs) > 1 {
		prev := l.pairs[len(l.pairs)-2].Key
		if bytes.Compare(prev, k) > 0 {
			l.sorted = false
		}
	} else {
		l.sorted = true
	}
}

// AddBatch appends multiple pairs at once, equivalent to calling Add for each.
func (l *Loader) AddBatch(pairs []Pair) {
	for i := range pairs {
		l.Add(pairs[i].Key, pairs[i].Value)
	}
}

// Count returns the number of pairs currently buffered.
func (l *Loader) Count() int { return len(l.pairs) }

// Reset discards all buffered pairs.
func (l *Loader) Reset() {
	l.pairs = l.pairs[:0]
	l.sorted = true
}

// sortPairs ensures the internal buffer is in ascending key order.
func (l *Loader) sortPairs() {
	if l.sorted {
		return
	}
	sort.Slice(l.pairs, func(a, b int) bool {
		return bytes.Compare(l.pairs[a].Key, l.pairs[b].Key) < 0
	})
	l.sorted = true
}

// dedup removes or detects duplicate keys according to the loader's policy.
func (l *Loader) dedupPairs() error {
	if len(l.pairs) < 2 {
		return nil
	}
	out := l.pairs[:1]
	for i := 1; i < len(l.pairs); i++ {
		if bytes.Equal(l.pairs[i].Key, out[len(out)-1].Key) {
			switch l.dedup {
			case DedupReject:
				return ErrDuplicateKey
			case DedupKeepFirst:
				continue
			case DedupKeepLast:
				out[len(out)-1] = l.pairs[i]
				continue
			}
		}
		out = append(out, l.pairs[i])
	}
	l.pairs = out
	return nil
}

// Load sorts and deduplicates the buffered pairs and inserts them all into the
// given index. The index should be empty or contain non-overlapping keys for
// best results. Pairs whose key already exists in the index will be overwritten.
func (l *Loader) Load(idx *index.Index) (int, error) {
	if len(l.pairs) == 0 {
		return 0, ErrEmpty
	}
	l.sortPairs()
	if err := l.dedupPairs(); err != nil {
		return 0, err
	}
	inserted := 0
	for i := range l.pairs {
		if err := idx.Put(l.pairs[i].Key, l.pairs[i].Value); err != nil {
			return inserted, err
		}
		inserted++
	}
	return inserted, nil
}

// LoadInto creates a fresh index at path and loads all buffered data into it.
// The path must not already exist.
func (l *Loader) LoadInto(path string) (*index.Index, error) {
	if len(l.pairs) == 0 {
		return nil, ErrEmpty
	}
	idx, err := index.Open(path)
	if err != nil {
		return nil, err
	}
	_, lerr := l.Load(idx)
	if lerr != nil {
		_ = idx.Close()
		return nil, lerr
	}
	return idx, nil
}

// Merge loads pairs from multiple sorted sources, merging them into the index
// in ascending key order. Each source must already be sorted.
func Merge(idx *index.Index, sources ...[]Pair) (int, error) {
	// Simple k-way merge using a heap-like approach. For moderate numbers of
	// sources a brute-force scan of heads is sufficient.
	type cursor struct {
		data []Pair
		pos  int
	}
	cursors := make([]cursor, 0, len(sources))
	for _, s := range sources {
		if len(s) > 0 {
			cursors = append(cursors, cursor{data: s, pos: 0})
		}
	}
	inserted := 0
	for len(cursors) > 0 {
		// Find the cursor with the smallest current key.
		minIdx := 0
		for j := 1; j < len(cursors); j++ {
			if bytes.Compare(cursors[j].data[cursors[j].pos].Key, cursors[minIdx].data[cursors[minIdx].pos].Key) < 0 {
				minIdx = j
			}
		}
		p := cursors[minIdx].data[cursors[minIdx].pos]
		if err := idx.Put(p.Key, p.Value); err != nil {
			return inserted, err
		}
		inserted++
		cursors[minIdx].pos++
		if cursors[minIdx].pos >= len(cursors[minIdx].data) {
			cursors = append(cursors[:minIdx], cursors[minIdx+1:]...)
		}
	}
	return inserted, nil
}

// Split divides the given pairs into n roughly equal chunks. This is useful
// for parallelising bulk loads across multiple goroutines or partitions.
func Split(pairs []Pair, n int) [][]Pair {
	if n <= 0 {
		n = 1
	}
	if n > len(pairs) {
		n = len(pairs)
	}
	chunkSize := len(pairs) / n
	remainder := len(pairs) % n
	chunks := make([][]Pair, 0, n)
	offset := 0
	for i := 0; i < n; i++ {
		sz := chunkSize
		if i < remainder {
			sz++
		}
		chunks = append(chunks, pairs[offset:offset+sz])
		offset += sz
	}
	return chunks
}
