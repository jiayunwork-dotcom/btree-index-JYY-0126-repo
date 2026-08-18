package btree

import "btree-index/internal/pager"

// Iterator provides an in-order walk over a B+tree without materialising all
// keys into a slice. It descends to the leftmost leaf and follows the tree
// structure to visit every key in ascending order.
//
// Note: this is a tree-level iterator; higher-level cursor semantics are in the
// cursor package. This iterator exposes lower-level control.
type Iterator struct {
	tree    *BTree
	stack   []iterFrame
	leafIdx int
	curNode *node
	done    bool
	err     error
}

// iterFrame tracks an inner node and the child index we descended into.
type iterFrame struct {
	n   *node
	idx int
}

// NewIterator creates an iterator starting at the first key in the tree.
func NewIterator(t *BTree) (*Iterator, error) {
	it := &Iterator{tree: t}
	if t.root == 0 {
		it.done = true
		return it, nil
	}
	if err := it.seekFirst(); err != nil {
		return nil, err
	}
	return it, nil
}

// seekFirst descends to the leftmost leaf.
func (it *Iterator) seekFirst() error {
	n, err := it.tree.load(it.tree.root)
	if err != nil {
		return err
	}
	for !n.leaf {
		it.stack = append(it.stack, iterFrame{n: n, idx: 0})
		n, err = it.tree.load(n.kids[0])
		if err != nil {
			return err
		}
	}
	it.curNode = n
	it.leafIdx = 0
	if len(n.keys) == 0 {
		it.done = true
	}
	return nil
}

// Valid reports whether the iterator points at a valid entry.
func (it *Iterator) Valid() bool {
	return !it.done && it.err == nil
}

// Key returns the current key.
func (it *Iterator) Key() []byte {
	if !it.Valid() {
		return nil
	}
	return it.curNode.keys[it.leafIdx]
}

// Value returns the current value.
func (it *Iterator) Value() []byte {
	if !it.Valid() {
		return nil
	}
	return it.curNode.vals[it.leafIdx]
}

// Next advances to the next key in sorted order.
func (it *Iterator) Next() {
	if it.done {
		return
	}
	it.leafIdx++
	if it.leafIdx < len(it.curNode.keys) {
		return
	}
	// Need to move to the next leaf by backtracking up the tree.
	it.advanceLeaf()
}

// advanceLeaf backtracks up the stack to find the next unvisited subtree and
// descends to its leftmost leaf.
func (it *Iterator) advanceLeaf() {
	for len(it.stack) > 0 {
		top := &it.stack[len(it.stack)-1]
		top.idx++
		if top.idx < len(top.n.kids) {
			n, err := it.tree.load(top.n.kids[top.idx])
			if err != nil {
				it.err = err
				return
			}
			for !n.leaf {
				it.stack = append(it.stack, iterFrame{n: n, idx: 0})
				n, err = it.tree.load(n.kids[0])
				if err != nil {
					it.err = err
					return
				}
			}
			it.curNode = n
			it.leafIdx = 0
			if len(n.keys) == 0 {
				continue
			}
			return
		}
		it.stack = it.stack[:len(it.stack)-1]
	}
	it.done = true
}

// Err returns any error encountered during iteration.
func (it *Iterator) Err() error {
	return it.err
}

// ensure pager is referenced.
var _ = pager.PageID(0)
