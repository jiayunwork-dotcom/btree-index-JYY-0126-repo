package bulk

import (
	"bytes"
	"path/filepath"
	"testing"

	"btree-index/internal/index"
)

func openTestIndex(t *testing.T) *index.Index {
	t.Helper()
	path := filepath.Join(t.TempDir(), "bulk.db")
	idx, err := index.Open(path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	return idx
}

func TestLoaderBasic(t *testing.T) {
	idx := openTestIndex(t)
	defer idx.Close()

	l := NewLoader(DedupReject)
	for i := 0; i < 100; i++ {
		k := []byte{byte(i >> 8), byte(i)}
		v := []byte{byte(i), 0xAA}
		l.Add(k, v)
	}
	n, err := l.Load(idx)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if n != 100 {
		t.Fatalf("loaded %d, want 100", n)
	}
	cnt, _ := idx.Count()
	if cnt != 100 {
		t.Fatalf("count = %d, want 100", cnt)
	}
}

func TestLoaderDedupKeepLast(t *testing.T) {
	idx := openTestIndex(t)
	defer idx.Close()

	l := NewLoader(DedupKeepLast)
	l.Add([]byte("key1"), []byte("v1"))
	l.Add([]byte("key1"), []byte("v2"))
	l.Add([]byte("key2"), []byte("v3"))

	n, err := l.Load(idx)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if n != 2 {
		t.Fatalf("loaded %d, want 2", n)
	}
	got, ok, _ := idx.Get([]byte("key1"))
	if !ok || string(got) != "v2" {
		t.Fatalf("expected v2 for key1, got %s", got)
	}
}

func TestLoaderDedupReject(t *testing.T) {
	l := NewLoader(DedupReject)
	l.Add([]byte("a"), []byte("1"))
	l.Add([]byte("a"), []byte("2"))

	idx := openTestIndex(t)
	defer idx.Close()

	_, err := l.Load(idx)
	if err != ErrDuplicateKey {
		t.Fatalf("expected ErrDuplicateKey, got %v", err)
	}
}

func TestLoaderUnsorted(t *testing.T) {
	idx := openTestIndex(t)
	defer idx.Close()

	l := NewLoader(DedupKeepFirst)
	// Insert in reverse order.
	for i := 49; i >= 0; i-- {
		k := []byte{byte(i >> 8), byte(i)}
		v := []byte{byte(i)}
		l.Add(k, v)
	}
	n, err := l.Load(idx)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if n != 50 {
		t.Fatalf("loaded %d, want 50", n)
	}
	// Verify ordering via scan.
	pairs, _ := idx.Scan([]byte{0, 0}, []byte{0, 49})
	for j := 1; j < len(pairs); j++ {
		if bytes.Compare(pairs[j-1].Key, pairs[j].Key) >= 0 {
			t.Fatalf("not in order at %d", j)
		}
	}
}

func TestMerge(t *testing.T) {
	idx := openTestIndex(t)
	defer idx.Close()

	src1 := []Pair{
		{Key: []byte{0, 1}, Value: []byte("a")},
		{Key: []byte{0, 3}, Value: []byte("c")},
		{Key: []byte{0, 5}, Value: []byte("e")},
	}
	src2 := []Pair{
		{Key: []byte{0, 2}, Value: []byte("b")},
		{Key: []byte{0, 4}, Value: []byte("d")},
		{Key: []byte{0, 6}, Value: []byte("f")},
	}
	n, err := Merge(idx, src1, src2)
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	if n != 6 {
		t.Fatalf("merged %d, want 6", n)
	}
	cnt, _ := idx.Count()
	if cnt != 6 {
		t.Fatalf("count = %d, want 6", cnt)
	}
}

func TestSplit(t *testing.T) {
	pairs := make([]Pair, 10)
	for i := range pairs {
		pairs[i] = Pair{Key: []byte{byte(i)}, Value: []byte{byte(i)}}
	}
	chunks := Split(pairs, 3)
	if len(chunks) != 3 {
		t.Fatalf("expected 3 chunks, got %d", len(chunks))
	}
	total := 0
	for _, ch := range chunks {
		total += len(ch)
	}
	if total != 10 {
		t.Fatalf("total = %d, want 10", total)
	}
}
