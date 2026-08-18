// Package txn provides a lightweight transaction layer over the B+tree index.
// A transaction batches multiple Put/Delete operations and applies them
// atomically (all-or-nothing). If any operation fails or the transaction is
// rolled back, the index is restored to its state before the transaction began.
//
// This implementation uses a write-ahead intent log stored in memory. On
// Commit, the operations are replayed against the underlying index. On
// Rollback, the intent log is discarded and any already-applied mutations
// are reversed using the saved undo log.
package txn

import (
	"errors"
	"sync"

	"btree-index/internal/index"
)

// ErrCommitted is returned when a transaction has already been committed.
var ErrCommitted = errors.New("txn: already committed")

// ErrRolledBack is returned when a transaction has already been rolled back.
var ErrRolledBack = errors.New("txn: already rolled back")

// ErrConflict is returned when a transaction detects a write conflict with
// another committed transaction (used in optimistic mode).
var ErrConflict = errors.New("txn: write conflict")

// OpType identifies a mutation type.
type OpType int

const (
	OpPut    OpType = iota
	OpDelete
)

// Op is a single mutation in the intent log.
type Op struct {
	Type  OpType
	Key   []byte
	Value []byte // only for Put
}

// undoEntry records the state before an operation for rollback.
type undoEntry struct {
	op       Op
	existed  bool
	oldValue []byte
}

// State represents the lifecycle state of a transaction.
type State int

const (
	StateActive    State = iota
	StateCommitted
	StateRolledBack
)

// Tx is an in-progress transaction against an index.
type Tx struct {
	mu      sync.Mutex
	idx     *index.Index
	ops     []Op
	undo    []undoEntry
	state   State
	applied int
}

// Begin starts a new transaction on the given index.
func Begin(idx *index.Index) *Tx {
	return &Tx{idx: idx, state: StateActive}
}

// Put stages a key/value insertion in the transaction.
func (tx *Tx) Put(key, value []byte) error {
	tx.mu.Lock()
	defer tx.mu.Unlock()
	if tx.state == StateCommitted {
		return ErrCommitted
	}
	if tx.state == StateRolledBack {
		return ErrRolledBack
	}
	k := clone(key)
	v := clone(value)
	tx.ops = append(tx.ops, Op{Type: OpPut, Key: k, Value: v})
	return nil
}

// Delete stages a key deletion in the transaction.
func (tx *Tx) Delete(key []byte) error {
	tx.mu.Lock()
	defer tx.mu.Unlock()
	if tx.state == StateCommitted {
		return ErrCommitted
	}
	if tx.state == StateRolledBack {
		return ErrRolledBack
	}
	k := clone(key)
	tx.ops = append(tx.ops, Op{Type: OpDelete, Key: k})
	return nil
}

// Commit applies all staged operations to the underlying index. If any
// operation fails, the already-applied operations are undone and an error is
// returned.
func (tx *Tx) Commit() error {
	tx.mu.Lock()
	defer tx.mu.Unlock()
	if tx.state == StateCommitted {
		return ErrCommitted
	}
	if tx.state == StateRolledBack {
		return ErrRolledBack
	}
	for i, op := range tx.ops {
		ue := undoEntry{op: op}
		// Capture undo state.
		if op.Type == OpPut {
			old, existed, _ := tx.idx.Get(op.Key)
			ue.existed = existed
			ue.oldValue = old
		} else {
			old, existed, _ := tx.idx.Get(op.Key)
			ue.existed = existed
			ue.oldValue = old
		}
		tx.undo = append(tx.undo, ue)
		if err := tx.applyOp(op); err != nil {
			// Undo all applied operations.
			tx.rollbackApplied(i)
			tx.state = StateRolledBack
			return err
		}
		tx.applied++
	}
	tx.state = StateCommitted
	return nil
}

// Rollback discards all staged operations. If some operations were already
// applied (partial commit failure), they are undone.
func (tx *Tx) Rollback() error {
	tx.mu.Lock()
	defer tx.mu.Unlock()
	if tx.state == StateCommitted {
		return ErrCommitted
	}
	if tx.state == StateRolledBack {
		return nil // idempotent
	}
	if tx.applied > 0 {
		tx.rollbackApplied(tx.applied)
	}
	tx.state = StateRolledBack
	return nil
}

// State returns the current state of the transaction.
func (tx *Tx) State() State {
	tx.mu.Lock()
	defer tx.mu.Unlock()
	return tx.state
}

// Pending returns the number of staged operations not yet committed.
func (tx *Tx) Pending() int {
	tx.mu.Lock()
	defer tx.mu.Unlock()
	return len(tx.ops)
}

// applyOp executes a single operation against the index.
func (tx *Tx) applyOp(op Op) error {
	switch op.Type {
	case OpPut:
		return tx.idx.Put(op.Key, op.Value)
	case OpDelete:
		return tx.idx.Delete(op.Key)
	}
	return nil
}

// rollbackApplied undoes the first n applied operations in reverse order.
func (tx *Tx) rollbackApplied(n int) {
	for i := n - 1; i >= 0; i-- {
		ue := tx.undo[i]
		switch ue.op.Type {
		case OpPut:
			if ue.existed {
				_ = tx.idx.Put(ue.op.Key, ue.oldValue)
			} else {
				_ = tx.idx.Delete(ue.op.Key)
			}
		case OpDelete:
			if ue.existed {
				_ = tx.idx.Put(ue.op.Key, ue.oldValue)
			}
		}
	}
}

// clone duplicates a byte slice.
func clone(b []byte) []byte {
	if b == nil {
		return nil
	}
	c := make([]byte, len(b))
	copy(c, b)
	return c
}

// ReadTx provides read-only snapshot semantics by copying the index state at
// the point of creation. It allows concurrent readers while a write transaction
// is in progress.
type ReadTx struct {
	snapshot []index.KV
	closed   bool
}

// BeginRead takes a read-only snapshot of the index.
func BeginRead(idx *index.Index) (*ReadTx, error) {
	pairs, err := idx.Scan([]byte{0}, []byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff})
	if err != nil {
		return nil, err
	}
	return &ReadTx{snapshot: pairs}, nil
}

// Get looks up a key in the snapshot.
func (r *ReadTx) Get(key []byte) ([]byte, bool) {
	if r.closed {
		return nil, false
	}
	for _, p := range r.snapshot {
		if bytesEqual(p.Key, key) {
			return p.Value, true
		}
	}
	return nil, false
}

// Count returns the number of pairs in the snapshot.
func (r *ReadTx) Count() int {
	return len(r.snapshot)
}

// Close releases the snapshot.
func (r *ReadTx) Close() {
	r.closed = true
	r.snapshot = nil
}

// bytesEqual compares two byte slices.
func bytesEqual(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
