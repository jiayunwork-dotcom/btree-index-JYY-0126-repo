// Package prefix provides prefix-based operations for the B+tree index. It
// enables efficient prefix scanning (finding all keys that start with a given
// byte prefix) and prefix deletion (removing all keys sharing a common prefix).
//
// Prefix operations are built on top of the ordered range scan by computing
// the successor of a prefix (the smallest key greater than all keys with that
// prefix) and scanning between the prefix and its successor.
package prefix

import (
	"bytes"
	"errors"

	"btree-index/internal/index"
)

// ErrEmptyPrefix is returned when an empty prefix is supplied.
var ErrEmptyPrefix = errors.New("prefix: empty prefix")

// ErrNotFound is returned when no keys match the prefix.
var ErrNotFound = errors.New("prefix: no matching keys")

// Scanner provides prefix-based scanning of an index.
type Scanner struct {
	idx *index.Index
}

// NewScanner creates a prefix scanner for the given index.
func NewScanner(idx *index.Index) *Scanner {
	return &Scanner{idx: idx}
}

// Scan returns all key/value pairs whose key starts with the given prefix, in
// ascending key order. The prefix must not be empty.
func (s *Scanner) Scan(prefix []byte) ([]index.KV, error) {
	if len(prefix) == 0 {
		return nil, ErrEmptyPrefix
	}
	start := prefix
	end := successor(prefix)
	if end == nil {
		// No successor means prefix is all 0xFF bytes; scan to max.
		end = maxKey(len(prefix) + 8)
	}
	pairs, err := s.idx.Scan(start, end)
	if err != nil {
		return nil, err
	}
	// Filter to only those actually having the prefix (the successor may
	// overshoot for certain patterns).
	var result []index.KV
	for _, p := range pairs {
		if bytes.HasPrefix(p.Key, prefix) {
			result = append(result, p)
		}
	}
	return result, nil
}

// Count returns the number of keys matching the prefix without returning them.
func (s *Scanner) Count(prefix []byte) (int, error) {
	pairs, err := s.Scan(prefix)
	if err != nil {
		return 0, err
	}
	return len(pairs), nil
}

// Exists checks whether any key with the given prefix exists.
func (s *Scanner) Exists(prefix []byte) (bool, error) {
	n, err := s.Count(prefix)
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// First returns the first (smallest) key/value with the given prefix, or
// ErrNotFound if no match.
func (s *Scanner) First(prefix []byte) (*index.KV, error) {
	pairs, err := s.Scan(prefix)
	if err != nil {
		return nil, err
	}
	if len(pairs) == 0 {
		return nil, ErrNotFound
	}
	return &pairs[0], nil
}

// Last returns the last (largest) key/value with the given prefix, or
// ErrNotFound if no match.
func (s *Scanner) Last(prefix []byte) (*index.KV, error) {
	pairs, err := s.Scan(prefix)
	if err != nil {
		return nil, err
	}
	if len(pairs) == 0 {
		return nil, ErrNotFound
	}
	return &pairs[len(pairs)-1], nil
}

// Delete removes all keys matching the prefix from the index and returns the
// number of deleted keys. The deletion is not transactional: if an error occurs
// mid-way, some keys may already have been deleted.
func (s *Scanner) Delete(prefix []byte) (int, error) {
	pairs, err := s.Scan(prefix)
	if err != nil {
		return 0, err
	}
	deleted := 0
	for _, p := range pairs {
		if derr := s.idx.Delete(p.Key); derr != nil {
			return deleted, derr
		}
		deleted++
	}
	return deleted, nil
}

// successor returns the smallest byte slice that is greater than all byte
// slices that start with prefix. It does this by incrementing the last byte
// that is not 0xFF and truncating. Returns nil if the prefix is all 0xFF.
func successor(prefix []byte) []byte {
	// Copy the prefix so we don't mutate the caller's slice.
	succ := make([]byte, len(prefix))
	copy(succ, prefix)
	for i := len(succ) - 1; i >= 0; i-- {
		if succ[i] < 0xFF {
			succ[i]++
			return succ[:i+1]
		}
	}
	return nil
}

// maxKey creates a key of length n filled with 0xFF bytes.
func maxKey(n int) []byte {
	k := make([]byte, n)
	for i := range k {
		k[i] = 0xFF
	}
	return k
}

// CommonPrefix returns the longest common prefix of two byte slices.
func CommonPrefix(a, b []byte) []byte {
	n := len(a)
	if len(b) < n {
		n = len(b)
	}
	i := 0
	for i < n && a[i] == b[i] {
		i++
	}
	if i == 0 {
		return nil
	}
	cp := make([]byte, i)
	copy(cp, a[:i])
	return cp
}

// GroupByPrefix groups a sorted list of key/value pairs by the given prefix
// length and returns a map from prefix to the pairs under that prefix.
func GroupByPrefix(pairs []index.KV, prefixLen int) map[string][]index.KV {
	groups := make(map[string][]index.KV)
	for _, p := range pairs {
		var pk string
		if len(p.Key) >= prefixLen {
			pk = string(p.Key[:prefixLen])
		} else {
			pk = string(p.Key)
		}
		groups[pk] = append(groups[pk], p)
	}
	return groups
}
