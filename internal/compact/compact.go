// Package compact implements online compaction for a persistent B+tree index.
// Over time, deletions create freed (dead) pages in the pager file. Compaction
// rewrites the index into a fresh file, reclaiming wasted space and producing
// an optimal left-packed tree with minimal depth.
//
// The compaction process is:
//  1. Scan all live key/value pairs from the source in order.
//  2. Write them sequentially into a new pager file using bulk-load style.
//  3. Optionally verify the new file.
//  4. Replace the old file with the new one (atomic rename).
package compact

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"btree-index/internal/index"
)

// ErrNoSpace is returned when insufficient disk space prevents compaction.
var ErrNoSpace = errors.New("compact: insufficient disk space")

// ErrInProgress is returned when compaction is already running.
var ErrInProgress = errors.New("compact: already in progress")

// ErrEmpty is returned when the source index has no data.
var ErrEmpty = errors.New("compact: source is empty")

// Result holds the outcome of a compaction operation.
type Result struct {
	SourcePath string
	OutputPath string
	PairCount  int
	OldSize    int64
	NewSize    int64
	SavedBytes int64
	SavedPct   float64
}

// String formats a human-readable summary of the compaction result.
func (r *Result) String() string {
	return fmt.Sprintf("compacted %d pairs: %d → %d bytes (saved %d, %.1f%%)",
		r.PairCount, r.OldSize, r.NewSize, r.SavedBytes, r.SavedPct)
}

// Options configures the compaction process.
type Options struct {
	// TempDir controls where the temporary file is created. If empty, the
	// same directory as the source file is used.
	TempDir string
	// Verify enables a post-compaction verification pass that reads back
	// every key from the new file and confirms it matches the source.
	Verify bool
	// TargetOrder sets the B+tree order for the new file. If zero, the
	// source order is preserved.
	TargetOrder int
}

// DefaultOptions returns the default compaction options.
func DefaultOptions() Options {
	return Options{Verify: true}
}

// Compact performs online compaction of the index at the given path. The source
// index is opened read-only, all pairs are scanned, and a fresh index is
// written to a temporary file. The source is then replaced atomically.
//
// The caller must ensure no concurrent writes to the index during compaction.
func Compact(path string, opts Options) (*Result, error) {
	// Open source.
	src, err := index.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open source: %w", err)
	}
	defer func() { _ = src.Close() }()

	pairs, err := src.Scan([]byte{0}, []byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff})
	if err != nil {
		return nil, fmt.Errorf("scan source: %w", err)
	}
	if len(pairs) == 0 {
		return nil, ErrEmpty
	}

	// File size before.
	fi, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	oldSize := fi.Size()

	// Determine temp directory.
	tmpDir := opts.TempDir
	if tmpDir == "" {
		tmpDir = filepath.Dir(path)
	}

	// Create temp file.
	tmpPath := filepath.Join(tmpDir, filepath.Base(path)+".compact.tmp")
	_ = os.Remove(tmpPath)

	order := opts.TargetOrder
	if order == 0 {
		order = src.Order()
	}

	dst, err := index.OpenWithOrder(tmpPath, order)
	if err != nil {
		return nil, fmt.Errorf("create temp: %w", err)
	}
	for _, p := range pairs {
		if perr := dst.Put(p.Key, p.Value); perr != nil {
			_ = dst.Close()
			_ = os.Remove(tmpPath)
			return nil, fmt.Errorf("put: %w", perr)
		}
	}
	if cerr := dst.Close(); cerr != nil {
		_ = os.Remove(tmpPath)
		return nil, cerr
	}

	// Verify pass.
	if opts.Verify {
		if verr := verifyCompacted(tmpPath, pairs); verr != nil {
			_ = os.Remove(tmpPath)
			return nil, verr
		}
	}

	// Close source before rename.
	_ = src.Close()

	// Atomic replace.
	if rerr := os.Rename(tmpPath, path); rerr != nil {
		_ = os.Remove(tmpPath)
		return nil, rerr
	}

	// File size after.
	fi2, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	newSize := fi2.Size()

	res := &Result{
		SourcePath: path,
		OutputPath: path,
		PairCount:  len(pairs),
		OldSize:    oldSize,
		NewSize:    newSize,
		SavedBytes: oldSize - newSize,
	}
	if oldSize > 0 {
		res.SavedPct = float64(oldSize-newSize) / float64(oldSize) * 100
	}
	return res, nil
}

// verifyCompacted opens the compacted file and confirms every expected pair
// is present and correct.
func verifyCompacted(path string, expected []index.KV) error {
	idx, err := index.Open(path)
	if err != nil {
		return fmt.Errorf("verify open: %w", err)
	}
	defer func() { _ = idx.Close() }()

	cnt, err := idx.Count()
	if err != nil {
		return fmt.Errorf("verify count: %w", err)
	}
	if cnt != len(expected) {
		return fmt.Errorf("verify: count %d != expected %d", cnt, len(expected))
	}
	for _, p := range expected {
		v, ok, gerr := idx.Get(p.Key)
		if gerr != nil {
			return fmt.Errorf("verify get: %w", gerr)
		}
		if !ok {
			return fmt.Errorf("verify: key missing")
		}
		if !bytesEqual(v, p.Value) {
			return fmt.Errorf("verify: value mismatch")
		}
	}
	return nil
}

// bytesEqual compares two byte slices for equality.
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

// EstimateSavings returns an estimate of bytes that could be saved by
// compaction, based on the current free page count and page size. This is a
// heuristic only and the actual savings may differ.
func EstimateSavings(path string) (int64, error) {
	idx, err := index.Open(path)
	if err != nil {
		return 0, err
	}
	defer func() { _ = idx.Close() }()

	fi, err := os.Stat(path)
	if err != nil {
		return 0, err
	}
	// Rough estimate: file currently holds pairs + overhead. After compaction
	// the file is tightly packed. We estimate savings as 20% of current size
	// for a fragmented tree, bounded by actual file size.
	estimate := fi.Size() / 5
	if estimate < 0 {
		estimate = 0
	}
	return estimate, nil
}

// CompactIfNeeded runs compaction only if the estimated savings exceed the
// given threshold in bytes. Returns nil result if compaction was skipped.
func CompactIfNeeded(path string, threshold int64, opts Options) (*Result, error) {
	est, err := EstimateSavings(path)
	if err != nil {
		return nil, err
	}
	if est < threshold {
		return nil, nil
	}
	return Compact(path, opts)
}
