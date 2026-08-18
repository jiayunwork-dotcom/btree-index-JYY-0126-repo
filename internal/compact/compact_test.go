package compact

import (
	"path/filepath"
	"testing"

	"btree-index/internal/index"
)

func populateIndex(t *testing.T, path string, n int) {
	t.Helper()
	idx, err := index.Open(path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	for i := 0; i < n; i++ {
		k := []byte{byte(i >> 8), byte(i)}
		v := []byte{byte(i), byte(i >> 4), 0xCC, 0xDD}
		if err := idx.Put(k, v); err != nil {
			t.Fatalf("put: %v", err)
		}
	}
	// Delete some to create fragmentation.
	for i := 0; i < n; i += 3 {
		k := []byte{byte(i >> 8), byte(i)}
		_ = idx.Delete(k)
	}
	if err := idx.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
}

func TestCompactBasic(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "compact.db")
	populateIndex(t, path, 300)

	res, err := Compact(path, DefaultOptions())
	if err != nil {
		t.Fatalf("compact: %v", err)
	}
	if res.PairCount == 0 {
		t.Fatal("pair count should be > 0")
	}
	// Re-open and verify.
	idx, err := index.Open(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer idx.Close()
	cnt, _ := idx.Count()
	if cnt != res.PairCount {
		t.Fatalf("count after compact = %d, want %d", cnt, res.PairCount)
	}
}

func TestCompactEmpty(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "empty.db")
	idx, _ := index.Open(path)
	_ = idx.Close()

	_, err := Compact(path, DefaultOptions())
	if err != ErrEmpty {
		t.Fatalf("expected ErrEmpty, got %v", err)
	}
}

func TestCompactIfNeeded(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cond.db")
	populateIndex(t, path, 100)

	// Very high threshold: should skip.
	res, err := CompactIfNeeded(path, 999999999, DefaultOptions())
	if err != nil {
		t.Fatalf("compact if needed: %v", err)
	}
	if res != nil {
		t.Fatal("expected nil result (skipped)")
	}

	// Zero threshold: should compact.
	res2, err := CompactIfNeeded(path, 0, DefaultOptions())
	if err != nil {
		t.Fatalf("compact if needed: %v", err)
	}
	if res2 == nil {
		t.Fatal("expected compaction to run")
	}
}

func TestEstimateSavings(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "est.db")
	populateIndex(t, path, 200)

	est, err := EstimateSavings(path)
	if err != nil {
		t.Fatalf("estimate: %v", err)
	}
	if est < 0 {
		t.Fatalf("estimate should be >= 0, got %d", est)
	}
}
