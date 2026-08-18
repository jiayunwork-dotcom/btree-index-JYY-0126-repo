package btree

import (
	"bytes"
	"errors"
	"fmt"

	"btree-index/internal/pager"
)

// Validation errors.
var (
	ErrUnordered    = errors.New("btree: keys not in order")
	ErrOrphan       = errors.New("btree: orphan child reference")
	ErrInvalidDepth = errors.New("btree: inconsistent leaf depth")
)

// ValidationResult holds the outcome of a tree integrity check.
type ValidationResult struct {
	Valid    bool
	Height   int
	Leaves   int
	Inners   int
	TotalKeys int
	Errors   []string
}

// Validate performs a comprehensive integrity check on the tree, verifying:
//   - All keys within each node are in ascending order.
//   - All child page references are valid (within range).
//   - All leaves are at the same depth (balanced).
//   - Inner node separator keys correctly bound their children.
func (t *BTree) Validate() (*ValidationResult, error) {
	res := &ValidationResult{Valid: true}
	if t.root == 0 {
		return res, nil
	}
	depth, err := t.validateRec(t.root, nil, nil, 0, res)
	if err != nil {
		return nil, err
	}
	res.Height = depth
	return res, nil
}

// validateRec recursively validates the subtree at pageID. lo and hi are the
// lower and upper bounds imposed by the parent's separators (nil means no bound).
// Returns the depth of this subtree for balance checking.
func (t *BTree) validateRec(pageID pager.PageID, lo, hi []byte, depth int, res *ValidationResult) (int, error) {
	n, err := t.load(pageID)
	if err != nil {
		return 0, err
	}
	// Check key ordering within the node.
	for i := 1; i < len(n.keys); i++ {
		if bytes.Compare(n.keys[i-1], n.keys[i]) >= 0 {
			res.Valid = false
			res.Errors = append(res.Errors, fmt.Sprintf("page %d: keys[%d] >= keys[%d]", pageID, i-1, i))
		}
	}
	// Check bounds from parent.
	if lo != nil && len(n.keys) > 0 {
		if bytes.Compare(n.keys[0], lo) < 0 {
			res.Valid = false
			res.Errors = append(res.Errors, fmt.Sprintf("page %d: first key below lower bound", pageID))
		}
	}
	if hi != nil && len(n.keys) > 0 {
		if bytes.Compare(n.keys[len(n.keys)-1], hi) > 0 {
			res.Valid = false
			res.Errors = append(res.Errors, fmt.Sprintf("page %d: last key above upper bound", pageID))
		}
	}
	res.TotalKeys += len(n.keys)
	if n.leaf {
		res.Leaves++
		return depth, nil
	}
	res.Inners++
	// Verify all children are reachable and at consistent depths.
	var childDepth int
	first := true
	for i, kid := range n.kids {
		var clo, chi []byte
		if i > 0 {
			clo = n.keys[i-1]
		}
		if i < len(n.keys) {
			chi = n.keys[i]
		}
		d, cerr := t.validateRec(kid, clo, chi, depth+1, res)
		if cerr != nil {
			return 0, cerr
		}
		if first {
			childDepth = d
			first = false
		} else if d != childDepth {
			res.Valid = false
			res.Errors = append(res.Errors, fmt.Sprintf("page %d: child depth inconsistent (%d vs %d)", pageID, d, childDepth))
		}
	}
	return childDepth, nil
}


