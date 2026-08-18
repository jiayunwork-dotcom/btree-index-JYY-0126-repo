package prefix

import (
	"path/filepath"
	"testing"

	"btree-index/internal/index"
)

func makeTestIndex(t *testing.T) *index.Index {
	t.Helper()
	path := filepath.Join(t.TempDir(), "prefix.db")
	idx, err := index.Open(path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	// Insert keys with various prefixes.
	keys := []string{
		"user:001:name",
		"user:001:email",
		"user:002:name",
		"user:002:email",
		"order:100",
		"order:200",
		"order:300",
		"product:A",
		"product:B",
	}
	for _, k := range keys {
		if err := idx.Put([]byte(k), []byte("val-"+k)); err != nil {
			t.Fatalf("put %s: %v", k, err)
		}
	}
	return idx
}

func TestPrefixScan(t *testing.T) {
	idx := makeTestIndex(t)
	defer idx.Close()

	sc := NewScanner(idx)
	pairs, err := sc.Scan([]byte("user:001"))
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	if len(pairs) != 2 {
		t.Fatalf("expected 2 pairs for user:001, got %d", len(pairs))
	}
}

func TestPrefixCount(t *testing.T) {
	idx := makeTestIndex(t)
	defer idx.Close()

	sc := NewScanner(idx)
	n, err := sc.Count([]byte("order"))
	if err != nil {
		t.Fatalf("count: %v", err)
	}
	if n != 3 {
		t.Fatalf("expected 3 order keys, got %d", n)
	}
}

func TestPrefixExists(t *testing.T) {
	idx := makeTestIndex(t)
	defer idx.Close()

	sc := NewScanner(idx)
	ok, _ := sc.Exists([]byte("product"))
	if !ok {
		t.Fatal("product prefix should exist")
	}
	ok2, _ := sc.Exists([]byte("missing"))
	if ok2 {
		t.Fatal("missing prefix should not exist")
	}
}

func TestPrefixFirstLast(t *testing.T) {
	idx := makeTestIndex(t)
	defer idx.Close()

	sc := NewScanner(idx)
	first, err := sc.First([]byte("user:002"))
	if err != nil {
		t.Fatalf("first: %v", err)
	}
	if string(first.Key) != "user:002:email" {
		t.Fatalf("first key = %s", first.Key)
	}
	last, err := sc.Last([]byte("user:002"))
	if err != nil {
		t.Fatalf("last: %v", err)
	}
	if string(last.Key) != "user:002:name" {
		t.Fatalf("last key = %s", last.Key)
	}
}

func TestPrefixDelete(t *testing.T) {
	idx := makeTestIndex(t)
	defer idx.Close()

	sc := NewScanner(idx)
	del, err := sc.Delete([]byte("order"))
	if err != nil {
		t.Fatalf("delete: %v", err)
	}
	if del != 3 {
		t.Fatalf("deleted %d, want 3", del)
	}
	// Confirm they're gone.
	n, _ := sc.Count([]byte("order"))
	if n != 0 {
		t.Fatalf("still %d order keys", n)
	}
}

func TestCommonPrefix(t *testing.T) {
	cp := CommonPrefix([]byte("hello"), []byte("help"))
	if string(cp) != "hel" {
		t.Fatalf("common prefix = %q, want %q", cp, "hel")
	}
	cp2 := CommonPrefix([]byte("abc"), []byte("xyz"))
	if cp2 != nil {
		t.Fatalf("expected nil, got %q", cp2)
	}
}

func TestGroupByPrefix(t *testing.T) {
	pairs := []index.KV{
		{Key: []byte("aa1"), Value: []byte("v1")},
		{Key: []byte("aa2"), Value: []byte("v2")},
		{Key: []byte("bb1"), Value: []byte("v3")},
		{Key: []byte("bb2"), Value: []byte("v4")},
	}
	groups := GroupByPrefix(pairs, 2)
	if len(groups) != 2 {
		t.Fatalf("expected 2 groups, got %d", len(groups))
	}
	if len(groups["aa"]) != 2 {
		t.Fatalf("aa group = %d", len(groups["aa"]))
	}
	if len(groups["bb"]) != 2 {
		t.Fatalf("bb group = %d", len(groups["bb"]))
	}
}

func TestEmptyPrefix(t *testing.T) {
	idx := makeTestIndex(t)
	defer idx.Close()

	sc := NewScanner(idx)
	_, err := sc.Scan(nil)
	if err != ErrEmptyPrefix {
		t.Fatalf("expected ErrEmptyPrefix, got %v", err)
	}
}
