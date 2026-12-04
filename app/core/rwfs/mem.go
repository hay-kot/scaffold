package rwfs

import (
	"io/fs"
	"path"
	"strings"
	"sync"
	"syscall"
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

// cleanPath accepts the paths the OS writer accepts relative to its root and
// rejects anything that would leave the root, so every stored key stays
// reachable through Open.
func cleanPath(op, name string) (string, error) {
	cleaned := path.Clean(strings.TrimPrefix(name, "/"))
	if cleaned != "." && !fs.ValidPath(cleaned) {
		return "", &fs.PathError{Op: op, Path: name, Err: fs.ErrInvalid}
	}
	return cleaned, nil
}

// notDirError matches what the OS writer returns. It must not be ErrExist:
// callers treat ErrExist from MkdirAll as an existing directory.
func notDirError(op, name string) error {
	return &fs.PathError{Op: op, Path: name, Err: syscall.ENOTDIR}
}

func (m *MemoryWFS) Open(name string) (fs.File, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	// MapFS.Open builds directory listings before it returns, and stored
	// MapFiles are never changed in place, so the read lock covers the file.
	return m.files.Open(name)
}

func (m *MemoryWFS) MkdirAll(name string, perm fs.FileMode) error {
	name, err := cleanPath("mkdir", name)
	if err != nil {
		return err
	}
	if name == "." {
		return nil
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if err := m.checkNoFileAncestor("mkdir", name); err != nil {
		return err
	}
	if f, ok := m.files[name]; ok && !f.Mode.IsDir() {
		return notDirError("mkdir", name)
	}

	for dir := name; dir != "."; dir = path.Dir(dir) {
		if _, ok := m.files[dir]; !ok {
			m.files[dir] = &fstest.MapFile{Mode: fs.ModeDir | perm.Perm()}
		}
	}

	return nil
}

// checkNoFileAncestor must be called with m.mu held.
func (m *MemoryWFS) checkNoFileAncestor(op, name string) error {
	for dir := path.Dir(name); dir != "."; dir = path.Dir(dir) {
		if f, ok := m.files[dir]; ok && !f.Mode.IsDir() {
			return notDirError(op, dir)
		}
	}
	return nil
}

func (m *MemoryWFS) WriteFile(name string, data []byte, perm fs.FileMode) error {
	name, err := cleanPath("write", name)
	if err != nil {
		return err
	}
	if name == "." {
		return &fs.PathError{Op: "write", Path: name, Err: fs.ErrInvalid}
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if err := m.checkNoFileAncestor("write", name); err != nil {
		return err
	}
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
