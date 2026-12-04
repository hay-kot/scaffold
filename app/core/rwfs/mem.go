package rwfs

import (
	"io/fs"
	"path"
	"strings"
	"sync"
	"testing/fstest"
)

var _ WriteFS = &MemoryWFS{}

// MemoryWFS is a WriteFS that keeps files in memory. It is safe for
// concurrent use. It does not run hooks.
type MemoryWFS struct {
	mu    sync.RWMutex
	files fstest.MapFS
}

func NewMemoryWFS() *MemoryWFS {
	return &MemoryWFS{files: fstest.MapFS{}}
}

func cleanPath(name string) string {
	return path.Clean(strings.TrimPrefix(name, "/"))
}

func (m *MemoryWFS) Open(name string) (fs.File, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	// MapFS.Open builds directory listings before it returns, and stored
	// MapFiles are never changed in place, so the read lock covers the file.
	return m.files.Open(name)
}

func (m *MemoryWFS) MkdirAll(name string, perm fs.FileMode) error {
	name = cleanPath(name)
	if name == "." {
		return nil
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	for dir := name; dir != "."; dir = path.Dir(dir) {
		if f, ok := m.files[dir]; ok {
			if !f.Mode.IsDir() {
				return &fs.PathError{Op: "mkdir", Path: dir, Err: fs.ErrExist}
			}
			continue
		}
		m.files[dir] = &fstest.MapFile{Mode: fs.ModeDir | perm.Perm()}
	}

	return nil
}

func (m *MemoryWFS) WriteFile(name string, data []byte, perm fs.FileMode) error {
	name = cleanPath(name)
	if name == "." {
		return &fs.PathError{Op: "write", Path: name, Err: fs.ErrInvalid}
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if f, ok := m.files[name]; ok && f.Mode.IsDir() {
		return &fs.PathError{Op: "write", Path: name, Err: fs.ErrExist}
	}

	m.files[name] = &fstest.MapFile{Data: append([]byte(nil), data...), Mode: perm.Perm()}
	return nil
}

// Files returns a copy of every regular file, keyed by slash-separated path.
func (m *MemoryWFS) Files() map[string][]byte {
	m.mu.RLock()
	defer m.mu.RUnlock()

	out := make(map[string][]byte, len(m.files))
	for name, f := range m.files {
		if f.Mode.IsDir() {
			continue
		}
		out[name] = append([]byte(nil), f.Data...)
	}
	return out
}
