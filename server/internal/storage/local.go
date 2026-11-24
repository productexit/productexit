package storage

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// Local stores objects as files under dir.
type Local struct {
	dir string
}

// NewLocal creates a local-disk store. dir is created on the first write.
func NewLocal(dir string) *Local {
	return &Local{dir: dir}
}

func (l *Local) path(key string) (string, error) {
	key = filepath.ToSlash(key)
	if key == "" || strings.HasPrefix(key, "/") {
		return "", errors.New("storage: invalid key")
	}
	for _, part := range strings.Split(key, "/") {
		if part == "" || part == "." || part == ".." {
			return "", errors.New("storage: invalid key")
		}
	}
	return filepath.Join(l.dir, filepath.FromSlash(key)), nil
}

// Put writes body to key, replacing anything already there.
func (l *Local) Put(_ context.Context, key string, body []byte, _ string) error {
	path, err := l.path(key)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".upload-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(body); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return os.Rename(tmpName, path)
}

// Get reads an object. A missing key returns ErrNotFound.
func (l *Local) Get(_ context.Context, key string) ([]byte, error) {
	path, err := l.path(key)
	if err != nil {
		return nil, err
	}
	body, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrNotFound
	}
	return body, err
}

// Delete removes an object. A missing key is not an error.
func (l *Local) Delete(_ context.Context, key string) error {
	path, err := l.path(key)
	if err != nil {
		return err
	}
	err = os.Remove(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}
