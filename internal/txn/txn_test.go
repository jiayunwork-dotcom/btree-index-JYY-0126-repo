package txn

import (
	"path/filepath"
	"testing"

	"btree-index/internal/index"
)

func openTxnIndex(t *testing.T) *index.Index {
	t.Helper()
	path := filepath.Join(t.TempDir(), "txn.db")
	idx, err := index.Open(path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	return idx
}

func TestTxnCommit(t *testing.T) {
	idx := openTxnIndex(t)
	defer idx.Close()

	tx := Begin(idx)
	if err := tx.Put([]byte("k1"), []byte("v1")); err != nil {
		t.Fatalf("put: %v", err)
	}
	if err := tx.Put([]byte("k2"), []byte("v2")); err != nil {
		t.Fatalf("put: %v", err)
	}
	if tx.Pending() != 2 {
		t.Fatalf("pending = %d, want 2", tx.Pending())
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}
	if tx.State() != StateCommitted {
		t.Fatalf("state = %d, want committed", tx.State())
	}
	// Verify data is in the index.
	v, ok, _ := idx.Get([]byte("k1"))
	if !ok || string(v) != "v1" {
		t.Fatalf("k1 not found after commit")
	}
	v2, ok2, _ := idx.Get([]byte("k2"))
	if !ok2 || string(v2) != "v2" {
		t.Fatalf("k2 not found after commit")
	}
}

func TestTxnRollback(t *testing.T) {
	idx := openTxnIndex(t)
	defer idx.Close()

	// Pre-populate.
	_ = idx.Put([]byte("pre"), []byte("exist"))

	tx := Begin(idx)
	_ = tx.Put([]byte("new1"), []byte("val1"))
	_ = tx.Delete([]byte("pre"))

	if err := tx.Rollback(); err != nil {
		t.Fatalf("rollback: %v", err)
	}
	// new1 should NOT be in the index.
	if _, ok, _ := idx.Get([]byte("new1")); ok {
		t.Fatal("new1 should not exist after rollback")
	}
	// pre should still be present.
	v, ok, _ := idx.Get([]byte("pre"))
	if !ok || string(v) != "exist" {
		t.Fatal("pre should still exist after rollback")
	}
}

func TestTxnDoubleCommit(t *testing.T) {
	idx := openTxnIndex(t)
	defer idx.Close()

	tx := Begin(idx)
	_ = tx.Put([]byte("x"), []byte("y"))
	_ = tx.Commit()
	if err := tx.Commit(); err != ErrCommitted {
		t.Fatalf("expected ErrCommitted, got %v", err)
	}
	if err := tx.Put([]byte("z"), []byte("w")); err != ErrCommitted {
		t.Fatalf("put after commit: expected ErrCommitted, got %v", err)
	}
}

func TestTxnDeleteUndo(t *testing.T) {
	idx := openTxnIndex(t)
	defer idx.Close()

	_ = idx.Put([]byte("alive"), []byte("val"))

	tx := Begin(idx)
	_ = tx.Delete([]byte("alive"))
	_ = tx.Put([]byte("tmp"), []byte("x"))
	// Commit then verify the delete took effect.
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}
	if _, ok, _ := idx.Get([]byte("alive")); ok {
		t.Fatal("alive should be deleted")
	}
	if _, ok, _ := idx.Get([]byte("tmp")); !ok {
		t.Fatal("tmp should exist")
	}
}

func TestReadTxSnapshot(t *testing.T) {
	idx := openTxnIndex(t)
	defer idx.Close()

	_ = idx.Put([]byte("a"), []byte("1"))
	_ = idx.Put([]byte("b"), []byte("2"))

	rtx, err := BeginRead(idx)
	if err != nil {
		t.Fatalf("begin read: %v", err)
	}
	defer rtx.Close()

	// Mutate the index after the snapshot.
	_ = idx.Put([]byte("c"), []byte("3"))
	_ = idx.Delete([]byte("a"))

	// Snapshot should still see old state.
	if rtx.Count() != 2 {
		t.Fatalf("snapshot count = %d, want 2", rtx.Count())
	}
	v, ok := rtx.Get([]byte("a"))
	if !ok || string(v) != "1" {
		t.Fatal("snapshot should still see 'a'")
	}
	_, ok2 := rtx.Get([]byte("c"))
	if ok2 {
		t.Fatal("snapshot should not see 'c'")
	}
}
