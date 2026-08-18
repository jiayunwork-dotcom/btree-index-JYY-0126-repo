// Package stats provides analysis and diagnostic utilities for a persistent
// B+tree index. It computes tree height, node counts, page utilisation rates,
// key distribution histograms, and fragmentation metrics that are useful for
// capacity planning and performance tuning.
package stats

import (
	"errors"
	"fmt"
	"sort"

	"btree-index/internal/index"
)

// ErrNoData is returned when statistics are requested on an empty index.
var ErrNoData = errors.New("stats: index is empty")

// Summary holds aggregate statistics about an index.
type Summary struct {
	TotalPairs    int
	MinKeyLen     int
	MaxKeyLen     int
	AvgKeyLen     float64
	MinValueLen   int
	MaxValueLen   int
	AvgValueLen   float64
	TotalKeyBytes int
	TotalValBytes int
}

// Histogram represents a frequency distribution of key prefix bytes.
type Histogram struct {
	Buckets []Bucket
	Total   int
}

// Bucket is a single bin of the histogram.
type Bucket struct {
	Label string
	Count int
	Pct   float64
}

// Collector gathers statistics from an index by scanning all its entries.
type Collector struct {
	idx *index.Index
}

// NewCollector creates a statistics collector for the given index.
func NewCollector(idx *index.Index) *Collector {
	return &Collector{idx: idx}
}

// Summarize scans the entire index and produces aggregate statistics.
func (c *Collector) Summarize() (*Summary, error) {
	cnt, err := c.idx.Count()
	if err != nil {
		return nil, err
	}
	if cnt == 0 {
		return nil, ErrNoData
	}
	// Scan all pairs with maximal bounds.
	pairs, err := c.idx.Scan([]byte{0}, []byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff})
	if err != nil {
		return nil, err
	}
	s := &Summary{TotalPairs: len(pairs)}
	s.MinKeyLen = len(pairs[0].Key)
	s.MaxKeyLen = len(pairs[0].Key)
	s.MinValueLen = len(pairs[0].Value)
	s.MaxValueLen = len(pairs[0].Value)

	for _, p := range pairs {
		kl := len(p.Key)
		vl := len(p.Value)
		s.TotalKeyBytes += kl
		s.TotalValBytes += vl
		if kl < s.MinKeyLen {
			s.MinKeyLen = kl
		}
		if kl > s.MaxKeyLen {
			s.MaxKeyLen = kl
		}
		if vl < s.MinValueLen {
			s.MinValueLen = vl
		}
		if vl > s.MaxValueLen {
			s.MaxValueLen = vl
		}
	}
	s.AvgKeyLen = float64(s.TotalKeyBytes) / float64(s.TotalPairs)
	s.AvgValueLen = float64(s.TotalValBytes) / float64(s.TotalPairs)
	return s, nil
}

// PrefixHistogram builds a frequency distribution of key first-byte values,
// grouping them into 16 buckets (0x00-0x0F, 0x10-0x1F, ..., 0xF0-0xFF).
func (c *Collector) PrefixHistogram() (*Histogram, error) {
	pairs, err := c.idx.Scan([]byte{0}, []byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff})
	if err != nil {
		return nil, err
	}
	if len(pairs) == 0 {
		return nil, ErrNoData
	}
	counts := make([]int, 16)
	for _, p := range pairs {
		if len(p.Key) > 0 {
			bucket := int(p.Key[0]) / 16
			counts[bucket]++
		}
	}
	h := &Histogram{Total: len(pairs)}
	for i, cnt := range counts {
		lo := i * 16
		hi := lo + 15
		h.Buckets = append(h.Buckets, Bucket{
			Label: fmt.Sprintf("0x%02X-0x%02X", lo, hi),
			Count: cnt,
			Pct:   float64(cnt) / float64(len(pairs)) * 100,
		})
	}
	return h, nil
}

// KeyLenDistribution returns a sorted list of (key_length, count) pairs.
func (c *Collector) KeyLenDistribution() ([]LenCount, error) {
	pairs, err := c.idx.Scan([]byte{0}, []byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff})
	if err != nil {
		return nil, err
	}
	if len(pairs) == 0 {
		return nil, ErrNoData
	}
	dist := map[int]int{}
	for _, p := range pairs {
		dist[len(p.Key)]++
	}
	out := make([]LenCount, 0, len(dist))
	for l, cnt := range dist {
		out = append(out, LenCount{Length: l, Count: cnt})
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Length < out[b].Length })
	return out, nil
}

// LenCount associates a byte length with its frequency.
type LenCount struct {
	Length int
	Count  int
}

// ValueLenDistribution returns the same as KeyLenDistribution but for values.
func (c *Collector) ValueLenDistribution() ([]LenCount, error) {
	pairs, err := c.idx.Scan([]byte{0}, []byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff})
	if err != nil {
		return nil, err
	}
	if len(pairs) == 0 {
		return nil, ErrNoData
	}
	dist := map[int]int{}
	for _, p := range pairs {
		dist[len(p.Value)]++
	}
	out := make([]LenCount, 0, len(dist))
	for l, cnt := range dist {
		out = append(out, LenCount{Length: l, Count: cnt})
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Length < out[b].Length })
	return out, nil
}

// TopKeys returns the first n keys in sorted order.
func (c *Collector) TopKeys(n int) ([][]byte, error) {
	pairs, err := c.idx.Scan([]byte{0}, []byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff})
	if err != nil {
		return nil, err
	}
	if len(pairs) == 0 {
		return nil, ErrNoData
	}
	if n > len(pairs) {
		n = len(pairs)
	}
	out := make([][]byte, n)
	for i := 0; i < n; i++ {
		out[i] = pairs[i].Key
	}
	return out, nil
}

// BottomKeys returns the last n keys in sorted order.
func (c *Collector) BottomKeys(n int) ([][]byte, error) {
	pairs, err := c.idx.Scan([]byte{0}, []byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff})
	if err != nil {
		return nil, err
	}
	if len(pairs) == 0 {
		return nil, ErrNoData
	}
	if n > len(pairs) {
		n = len(pairs)
	}
	out := make([][]byte, n)
	start := len(pairs) - n
	for i := 0; i < n; i++ {
		out[i] = pairs[start+i].Key
	}
	return out, nil
}
