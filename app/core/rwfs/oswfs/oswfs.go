// Package oswfs is the rwfs.WriteFS for a directory on disk. It also runs
// hooks, so it is kept out of package rwfs, which must stay free of os/exec
// for programs that render templates without a shell.
package oswfs

import (
	"context"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"

	"github.com/hay-kot/scaffold/app/core/rwfs"
)

var (
	_ rwfs.WriteFS    = &WFS{}
	_ rwfs.HookRunner = &WFS{}
)

// WFS reads and writes files below a root directory and runs hooks with the
// root as the working directory.
type WFS struct {
	fs.FS
	root string
}

// New returns a WFS for root. Every path is joined to root.
func New(root string) *WFS {
	return &WFS{
		FS:   os.DirFS(root),
		root: root,
	}
}

// MkdirAll wraps os.MkdirAll implementing and Joins the root path to the path
// before calling os.MkdirAll
func (o *WFS) MkdirAll(path string, perm fs.FileMode) error {
	return os.MkdirAll(filepath.Join(o.root, path), perm)
}

// WriteFile wraps os.WriteFile implementing and Joins the root path to the name/path
// before calling os.WriteFile
func (o *WFS) WriteFile(name string, data []byte, perm fs.FileMode) error {
	return os.WriteFile(filepath.Join(o.root, name), data, perm)
}

func (o *WFS) RunHook(name string, data []byte, args []string) error {
	tmp, err := writeHook(name, data)

	defer func() {
		if rerr := os.Remove(tmp); rerr != nil && err == nil {
			err = rerr
		}
	}()

	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	go func() {
		// stop receiving signal notifications as soon as possible.
		<-ctx.Done()
		stop()
	}()

	cmd := exec.CommandContext(ctx, tmp, append([]string{tmp}, args...)...)
	cmd.Dir = o.root
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	err = cmd.Run()
	return err
}

func writeHook(name string, data []byte) (string, error) {
	f, err := os.CreateTemp("", name)
	if err != nil {
		return "", err
	}

	tmp := f.Name()

	err = os.Chmod(tmp, 0o700)
	if err != nil {
		return tmp, err
	}

	_, err = f.Write(data)
	if cerr := f.Close(); cerr != nil && err == nil {
		err = cerr
	}
	return tmp, err
}
