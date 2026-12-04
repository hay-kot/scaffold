package fsast

import (
	"io/fs"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// badNameFS lists a directory under a name that fs.Sub rejects, as an fs.FS
// that does not follow the fs.ValidPath rules can.
type badNameFS struct{ fstest.MapFS }

func (b badNameFS) ReadDir(name string) ([]fs.DirEntry, error) {
	if name != "." {
		return b.MapFS.ReadDir(name)
	}
	info, err := fs.Stat(b.MapFS, "dir")
	if err != nil {
		return nil, err
	}
	return []fs.DirEntry{renamedEntry{fs.FileInfoToDirEntry(info), "bad/../name"}}, nil
}

type renamedEntry struct {
	fs.DirEntry
	name string
}

func (r renamedEntry) Name() string { return r.name }

func TestNew_ReturnsSubError(t *testing.T) {
	fsys := badNameFS{fstest.MapFS{"dir/a.txt": {Data: []byte("a")}}}

	var err error
	require.NotPanics(t, func() { _, err = New(fsys) })
	require.Error(t, err)
	assert.ErrorContains(t, err, "bad/../name")
}

func TestNew(t *testing.T) {
	ast, err := New(fstest.MapFS{
		"dir/a.txt": {Data: []byte("a")},
		"b.txt":     {Data: []byte("b")},
	})
	require.NoError(t, err)
	assert.Equal(t, "b.txt:  (type=file)\n\tb\ndir:  (type=dir)\n\ta.txt:  (type=file)\n\t\ta\n", ast.String())
}
