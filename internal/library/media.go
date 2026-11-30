package library

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"sync"

	"douyin_word/internal/anki"
)

// MediaStore holds the media files cards refer to, by name. Its methods
// are safe for concurrent use.
type MediaStore interface {
	// Has reports whether a file of that name is there, of that size
	// unless size is 0.
	Has(name string, size int64) bool
	Put(name string, data []byte) error
	Get(name string) ([]byte, error)
}

// dirMedia keeps media files in a directory.
type dirMedia struct {
	mu  sync.RWMutex
	dir string
}

func (d *dirMedia) path(name string) (string, error) {
	if !anki.SafeMediaName(name) {
		return "", errors.New("library: unsafe media name")
	}
	return filepath.Join(d.dir, name), nil
}

func (d *dirMedia) Has(name string, size int64) bool {
	p, err := d.path(name)
	if err != nil {
		return false
	}
	d.mu.RLock()
	defer d.mu.RUnlock()
	st, err := os.Stat(p)
	return err == nil && (size == 0 || st.Size() == size)
}

func (d *dirMedia) Put(name string, data []byte) error {
	p, err := d.path(name)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(d.dir, 0o755); err != nil {
		return err
	}
	// Readers wait for the write to finish before opening or sizing the file.
	d.mu.Lock()
	defer d.mu.Unlock()
	return os.WriteFile(p, data, 0o644)
}

func (d *dirMedia) Get(name string) ([]byte, error) {
	p, err := d.path(name)
	if err != nil {
		return nil, err
	}
	d.mu.RLock()
	defer d.mu.RUnlock()
	return os.ReadFile(p)
}

// memoryMedia keeps media files in memory.
type memoryMedia struct {
	mu    sync.RWMutex
	files map[string][]byte
}

func newMemoryMedia() *memoryMedia { return &memoryMedia{files: map[string][]byte{}} }

func (m *memoryMedia) Has(name string, size int64) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	b, ok := m.files[name]
	return ok && (size == 0 || int64(len(b)) == size)
}

func (m *memoryMedia) Put(name string, data []byte) error {
	data = bytes.Clone(data)
	m.mu.Lock()
	defer m.mu.Unlock()
	m.files[name] = data
	return nil
}

func (m *memoryMedia) Get(name string) ([]byte, error) {
	m.mu.RLock()
	b, ok := m.files[name]
	m.mu.RUnlock()
	if !ok {
		return nil, os.ErrNotExist
	}
	return bytes.Clone(b), nil
}
