package stats

import (
	"path/filepath"
	"testing"

	"btree-index/internal/index"
)

func openStatsIndex(t *testing.T, n int) *index.Index {
	t.Helper()
	path := filepath.Join(t.TempDir(), "stats.db")
	idx, err := index.Open(path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	for i := 0; i < n; i++ {
		k := []byte{byte(i >> 8), byte(i)}
		v := []byte{byte(i), byte(i >> 4), 0xBB}
		if err := idx.Put(k, v); err != nil {
			t.Fatalf("put %d: %v", i, err)
		}
	}
	return idx
}

func TestSummarize(t *testing.T) {
	idx := openStatsIndex(t, 200)
	defer idx.Close()

	col := NewCollector(idx)
	s, err := col.Summarize()
	if err != nil {
		t.Fatalf("summarize: %v", err)
	}
	if s.TotalPairs != 200 {
		t.Fatalf("total = %d, want 200", s.TotalPairs)
	}
	if s.MinKeyLen != 2 || s.MaxKeyLen != 2 {
		t.Fatalf("key len min=%d max=%d, want 2/2", s.MinKeyLen, s.MaxKeyLen)
	}
	if s.MinValueLen != 3 || s.MaxValueLen != 3 {
		t.Fatalf("val len min=%d max=%d, want 3/3", s.MinValueLen, s.MaxValueLen)
	}
}

func TestSummarizeEmpty(t *testing.T) {
	path := filepath.Join(t.TempDir(), "empty.db")
	idx, err := index.Open(path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer idx.Close()

	col := NewCollector(idx)
	_, serr := col.Summarize()
	if serr != ErrNoData {
		t.Fatalf("expected ErrNoData, got %v", serr)
	}
}

func TestPrefixHistogram(t *testing.T) {
	idx := openStatsIndex(t, 100)
	defer idx.Close()

	col := NewCollector(idx)
	h, err := col.PrefixHistogram()
	if err != nil {
		t.Fatalf("histogram: %v", err)
	}
	if len(h.Buckets) != 16 {
		t.Fatalf("expected 16 buckets, got %d", len(h.Buckets))
	}
	total := 0
	for _, b := range h.Buckets {
		total += b.Count
	}
	if total != 100 {
		t.Fatalf("total count = %d, want 100", total)
	}
}

func TestKeyLenDistribution(t *testing.T) {
	idx := openStatsIndex(t, 50)
	defer idx.Close()

	col := NewCollector(idx)
	dist, err := col.KeyLenDistribution()
	if err != nil {
		t.Fatalf("key len dist: %v", err)
	}
	if len(dist) != 1 {
		t.Fatalf("expected 1 distinct key len, got %d", len(dist))
	}
	if dist[0].Length != 2 || dist[0].Count != 50 {
		t.Fatalf("dist[0] = %+v, want {2, 50}", dist[0])
	}
}

func TestTopBottomKeys(t *testing.T) {
	idx := openStatsIndex(t, 30)
	defer idx.Close()

	col := NewCollector(idx)
	top, err := col.TopKeys(5)
	if err != nil {
		t.Fatalf("top: %v", err)
	}
	if len(top) != 5 {
		t.Fatalf("top len = %d, want 5", len(top))
	}
	bot, err := col.BottomKeys(3)
	if err != nil {
		t.Fatalf("bottom: %v", err)
	}
	if len(bot) != 3 {
		t.Fatalf("bottom len = %d, want 3", len(bot))
	}
}
