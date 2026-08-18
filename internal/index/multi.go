// multi.go adds multi-index management: open multiple named indexes within the
// same directory, each backed by its own page file.
package index

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// ErrNameEmpty is returned when an empty name is given to the multi-index.
var ErrNameEmpty = errors.New("index: empty index name")

// ErrNotOpen is returned when an operation is attempted on a closed multi-index.
var ErrNotOpen = errors.New("index: multi-index not open")

// MultiIndex manages a directory containing multiple named indexes.
type MultiIndex struct {
	mu      sync.RWMutex
	dir     string
	indexes map[string]*Index
	closed  bool
}

// OpenMulti opens (or creates) a directory-backed multi-index. Each named
// index is stored as a separate file: <dir>/<name>.idx
func OpenMulti(dir string) (*MultiIndex, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("multi-index: mkdir: %w", err)
	}
	return &MultiIndex{
		dir:     dir,
		indexes: make(map[string]*Index),
	}, nil
}

// Get returns the named index, opening or creating it if necessary.
func (m *MultiIndex) Get(name string) (*Index, error) {
	if name == "" {
		return nil, ErrNameEmpty
	}
	m.mu.RLock()
	if m.closed {
		m.mu.RUnlock()
		return nil, ErrNotOpen
	}
	if idx, ok := m.indexes[name]; ok {
		m.mu.RUnlock()
		return idx, nil
	}
	m.mu.RUnlock()

	m.mu.Lock()
	defer m.mu.Unlock()
	// Double-check after acquiring write lock.
	if idx, ok := m.indexes[name]; ok {
		return idx, nil
	}
	path := filepath.Join(m.dir, name+".idx")
	idx, err := Open(path)
	if err != nil {
		return nil, err
	}
	m.indexes[name] = idx
	return idx, nil
}

// List returns the names of all currently open indexes.
func (m *MultiIndex) List() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	names := make([]string, 0, len(m.indexes))
	for n := range m.indexes {
		names = append(names, n)
	}
	return names
}

// Drop closes and removes the named index file.
func (m *MultiIndex) Drop(name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if idx, ok := m.indexes[name]; ok {
		_ = idx.Close()
		delete(m.indexes, name)
	}
	path := filepath.Join(m.dir, name+".idx")
	return os.Remove(path)
}

// Close closes all open indexes and marks the multi-index as closed.
func (m *MultiIndex) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	var firstErr error
	for name, idx := range m.indexes {
		if err := idx.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
		delete(m.indexes, name)
	}
	m.closed = true
	return firstErr
}

// Dir returns the directory path.
func (m *MultiIndex) Dir() string { return m.dir }

// Len returns the number of currently open indexes.
func (m *MultiIndex) Len() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.indexes)
}

// Contains checks if an index with the given name has been opened.
func (m *MultiIndex) Contains(name string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	_, ok := m.indexes[name]
	return ok
}
