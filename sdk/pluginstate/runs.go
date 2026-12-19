// Package pluginstate keeps a plugin's runs on disk, one file for each
// idempotency key, so a plugin that restarts answers a resent call the same.
package pluginstate

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// Runs keeps runs of type T in Dir, the unit's STATE_DIRECTORY.
type Runs[T any] struct{ Dir string }

// Path is the file of key.
func (s Runs[T]) Path(key string) string {
	sum := sha256.Sum256([]byte(key))
	return filepath.Join(s.Dir, hex.EncodeToString(sum[:])+".json")
}

// Load is the run of key, or nil when there is none.
func (s Runs[T]) Load(key string) (*T, error) {
	if s.Dir == "" {
		return nil, errors.New("STATE_DIRECTORY is not set")
	}
	raw, err := os.ReadFile(s.Path(key))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var r T
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, err
	}
	return &r, nil
}

// Save writes the run of key so that it survives a crash: a temporary file,
// synced, renamed over the old one, and the directory synced.
func (s Runs[T]) Save(key string, r *T) error {
	if s.Dir == "" {
		return errors.New("STATE_DIRECTORY is not set")
	}
	raw, err := json.Marshal(r)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(s.Dir, ".run-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err := f.Write(raw); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(f.Name(), s.Path(key)); err != nil {
		return err
	}
	d, err := os.Open(s.Dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}
