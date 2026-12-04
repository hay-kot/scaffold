package oswfs

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWFS_RejectsPathsOutsideRoot(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "out")
	require.NoError(t, os.Mkdir(root, 0o755))
	wfs := New(root)

	for _, name := range []string{"../escape.txt", "a/../../escape.txt", filepath.Join(parent, "escape.txt")} {
		err := wfs.WriteFile(name, []byte("x"), 0o644)
		require.Error(t, err, name)
		assert.True(t, errors.Is(err, fs.ErrInvalid), name)

		err = wfs.MkdirAll(filepath.Join(filepath.Dir(name), "escapedir"), 0o755)
		require.Error(t, err, name)
	}

	_, err := os.Stat(filepath.Join(parent, "escape.txt"))
	assert.ErrorIs(t, err, fs.ErrNotExist)
	_, err = os.Stat(filepath.Join(parent, "escapedir"))
	assert.ErrorIs(t, err, fs.ErrNotExist)
}

func TestWFS_WritesInsideRoot(t *testing.T) {
	root := t.TempDir()
	wfs := New(root)

	require.NoError(t, wfs.MkdirAll("a/b", 0o755))
	require.NoError(t, wfs.MkdirAll(".", 0o755))
	require.NoError(t, wfs.WriteFile("a/../c.txt", []byte("x"), 0o644))

	data, err := os.ReadFile(filepath.Join(root, "c.txt"))
	require.NoError(t, err)
	assert.Equal(t, "x", string(data))
}
