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

// MkdirAll joins path to the root and calls os.MkdirAll. A path that is
// absolute or leaves the root fails with fs.ErrInvalid.
func (o *WFS) MkdirAll(path string, perm fs.FileMode) error {
	full, err := o.join("mkdir", path)
	if err != nil {
		return err
	}
	return os.MkdirAll(full, perm)
}

// WriteFile joins name to the root and calls os.WriteFile. A name that is
// absolute or leaves the root fails with fs.ErrInvalid.
func (o *WFS) WriteFile(name string, data []byte, perm fs.FileMode) error {
	full, err := o.join("write", name)
	if err != nil {
		return err
	}
	return os.WriteFile(full, data, perm)
}

// join keeps writes inside the root. Rendered paths come from template
// variables, so a value such as "../x" would otherwise write anywhere the
// user can.
func (o *WFS) join(op, name string) (string, error) {
	if !filepath.IsLocal(name) && filepath.Clean(name) != "." {
		return "", &fs.PathError{Op: op, Path: name, Err: fs.ErrInvalid}
	}
	return filepath.Join(o.root, name), nil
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
