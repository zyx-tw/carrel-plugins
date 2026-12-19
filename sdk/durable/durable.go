// Package durable replaces files so that a power loss right after leaves the
// old content or the new one, never an empty file: the content reaches the
// disk before the name does, and the name before the caller goes on.
package durable

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// The steps whose order matters; the tests record them.
var (
	syncFile = (*os.File).Sync
	rename   = os.Rename
)

// Write replaces path with content. A missing directory is made for the
// owner only.
func Write(path string, content []byte, mode fs.FileMode) error {
	if err := Stage(path, content, mode); err != nil {
		return err
	}
	return Commit(path)
}

// Stage writes the content for path beside it and syncs it. Commit puts it
// in place, so a set of files can be written in full before the first one
// is replaced.
func Stage(path string, content []byte, mode fs.FileMode) error {
	if err := MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	// A fresh file: one left behind, or a link planted there, is removed
	// rather than written through, so the content is never readable with
	// another mode.
	if err := os.Remove(path + ".next"); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	f, err := os.OpenFile(path+".next", os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	_, err = f.Write(content)
	if err == nil {
		// The open file, not the path: the umask may have narrowed mode,
		// and a path could name another file by now.
		err = f.Chmod(mode)
	}
	if err == nil {
		err = syncFile(f)
	}
	return errors.Join(err, f.Close())
}

// Commit renames what Stage wrote over each path, then syncs the
// directories.
func Commit(paths ...string) error {
	for _, path := range paths {
		if err := rename(path+".next", path); err != nil {
			return err
		}
	}
	for _, path := range paths {
		if err := SyncDir(filepath.Dir(path)); err != nil {
			return err
		}
	}
	return nil
}

// Rename puts from, whose content the caller has synced, in place of to and
// syncs the directory of to: for a file too large for Write, or a link.
func Rename(from, to string) error {
	if err := rename(from, to); err != nil {
		return err
	}
	return SyncDir(filepath.Dir(to))
}

// SyncDir makes the names in dir durable.
func SyncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return syncFile(d)
}

// MkdirAll is os.MkdirAll with the name of every directory it makes synced.
func MkdirAll(dir string, mode fs.FileMode) error {
	var parents []string
	for d := filepath.Clean(dir); ; d = filepath.Dir(d) {
		if _, err := os.Stat(d); !errors.Is(err, fs.ErrNotExist) {
			break
		}
		parents = append(parents, filepath.Dir(d))
	}
	if err := os.MkdirAll(dir, mode); err != nil {
		return err
	}
	for _, parent := range parents {
		if err := SyncDir(parent); err != nil {
			return err
		}
	}
	return nil
}
