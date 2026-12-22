package state

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/gofrs/flock"
)

// Lease is owned by the OS and released even if the process exits abruptly.
func Lease(path string) (func(), error) {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	lock := flock.New(path)
	if err := lock.Lock(); err != nil {
		return nil, err
	}
	return func() { _ = lock.Close() }, nil
}

func TryLease(path string) (func(), bool, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, false, err
	}
	lock := flock.New(path)
	ok, err := lock.TryLock()
	if err != nil || !ok {
		_ = lock.Close()
		return nil, ok, err
	}
	return func() { _ = lock.Close() }, true, nil
}

func StoreJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return Store(path, append(b, '\n'))
}

func Store(path string, b []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".checkpoint-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err := f.Write(b); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func Load(specID string) (State, error) {
	var st State
	b, err := os.ReadFile(Path(specID))
	if err != nil {
		return st, err
	}
	if err := json.Unmarshal(b, &st); err != nil {
		return st, fmt.Errorf("estado inválido de %s: %w", specID, err)
	}
	return st, nil
}

// Update serializes a complete read-modify-write across CLI, worker and UI.
func Update(specID string, f func(*State) error) error {
	release, err := Lease(filepath.Join(Dir(specID), "state.lock"))
	if err != nil {
		return err
	}
	defer release()
	st, err := Load(specID)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := f(&st); err != nil {
		return err
	}
	return write(specID, st)
}

func Root() string {
	if root := os.Getenv("AGENTFACTORY_STATE_DIR"); root != "" {
		return root
	}
	return filepath.Join("specs", "state")
}
