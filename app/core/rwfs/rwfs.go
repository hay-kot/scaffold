// Package rwfs provides a Read Write File System to extend the standard
// io/fs package with the ability to write to the file system.
package rwfs

import (
	"io/fs"
)

// ReadFS is a read only file system that can be used to read files from
// a file system. It is a alias for fs.FS.
type ReadFS = fs.FS

// WriteFS is a file system that can be used to read and write files.
type WriteFS interface {
	fs.FS
	MkdirAll(path string, perm fs.FileMode) error
	WriteFile(name string, data []byte, perm fs.FileMode) error
}

// HookRunner is implemented by a WriteFS that can run hook scripts with its
// root as the working directory. Callers check for it with a type assertion;
// a WriteFS without it skips hooks.
type HookRunner interface {
	RunHook(name string, data []byte, args []string) error
}
