package rwfs

import (
	"io/fs"
	"sync"
	"syscall"
	"testing"
	"testing/fstest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMemoryWFS_FS(t *testing.T) {
	m := NewMemoryWFS()

	require.NoError(t, m.MkdirAll("/a/empty", 0o755))
	require.NoError(t, m.MkdirAll("a/b", 0o755))
	require.NoError(t, m.WriteFile("/a/b/c.txt", []byte("c"), 0o644))
	require.NoError(t, m.WriteFile("root.txt", []byte("r"), 0o600))

	require.NoError(t, fstest.TestFS(m, "a/b/c.txt", "root.txt", "a/empty"))

	info, err := fs.Stat(m, "root.txt")
	require.NoError(t, err)
	assert.Equal(t, fs.FileMode(0o600), info.Mode())

	assert.Equal(t, map[string][]byte{
		"a/b/c.txt": []byte("c"),
		"root.txt":  []byte("r"),
	}, m.Files())
}

func TestMemoryWFS_Conflicts(t *testing.T) {
	m := NewMemoryWFS()

	require.NoError(t, m.WriteFile("file", nil, 0o644))
	require.ErrorIs(t, m.MkdirAll("file", 0o755), syscall.ENOTDIR)
	require.ErrorIs(t, m.MkdirAll("file/sub", 0o755), syscall.ENOTDIR)
	require.ErrorIs(t, m.WriteFile("file/sub/x.txt", nil, 0o644), syscall.ENOTDIR)
	assert.NotErrorIs(t, m.MkdirAll("file/sub", 0o755), fs.ErrExist, "callers treat ErrExist as an existing directory")
	assert.Len(t, m.Files(), 1)

	require.NoError(t, m.MkdirAll("dir", 0o755))
	require.ErrorIs(t, m.WriteFile("dir", nil, 0o644), fs.ErrExist)

	require.NoError(t, m.MkdirAll("/", 0o755))
}

func TestMemoryWFS_WriteCopiesData(t *testing.T) {
	m := NewMemoryWFS()
	data := []byte("before")

	require.NoError(t, m.WriteFile("f", data, 0o644))
	copy(data, "after!")

	got, err := fs.ReadFile(m, "f")
	require.NoError(t, err)
	assert.Equal(t, "before", string(got))
}

func TestMemoryWFS_Concurrent(t *testing.T) {
	m := NewMemoryWFS()

	var wg sync.WaitGroup
	for i := range 20 {
		wg.Add(2)
		go func() {
			defer wg.Done()
			_ = m.MkdirAll("d", 0o755)
			_ = m.WriteFile("d/f"+string(rune('a'+i)), []byte("x"), 0o644)
		}()
		go func() {
			defer wg.Done()
			_ = fs.WalkDir(m, ".", func(string, fs.DirEntry, error) error { return nil })
		}()
	}
	wg.Wait()

	assert.Len(t, m.Files(), 20)
}

func TestMemoryWFS_RejectsInvalidPaths(t *testing.T) {
	for _, p := range []string{"..", "../x", "a/../../x", "//a"} {
		t.Run(p, func(t *testing.T) {
			m := NewMemoryWFS()
			done := make(chan error, 2)
			go func() {
				done <- m.MkdirAll(p, 0o755)
				done <- m.WriteFile(p+"/f", []byte("x"), 0o644)
			}()
			for range 2 {
				select {
				case err := <-done:
					require.ErrorIs(t, err, fs.ErrInvalid)
				case <-time.After(time.Second):
					t.Fatal("hang")
				}
			}
			assert.Empty(t, m.Files())
		})
	}
}

func TestMemoryWFS_FilesReturnsCopy(t *testing.T) {
	m := NewMemoryWFS()
	require.NoError(t, m.WriteFile("f", []byte("before"), 0o644))

	m.Files()["f"][0] = 'X'

	got, err := fs.ReadFile(m, "f")
	require.NoError(t, err)
	assert.Equal(t, "before", string(got))
}
