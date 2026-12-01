// Package storage saves files outside Postgres: data-room documents, account
// exports, and (through Images) avatars, logos, gallery images and Open Graph
// cards. Local disk is the default. An S3-compatible bucket is used when the
// storage settings say so, and both kinds of object share that one bucket.
// Image keys use a prefix. Switching drivers does not copy objects.
package storage

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// ErrNotFound is returned when a key has no object.
var ErrNotFound = errors.New("storage: not found")

// Settings is the integration store: a saved value overrides the environment.
type Settings interface {
	Get(key string) string
}

// Setting keys. An admin can set them in the portal; the environment is the fallback.
const (
	KeyDriver    = "STORAGE_DRIVER"
	KeyEndpoint  = "S3_ENDPOINT"
	KeyRegion    = "S3_REGION"
	KeyBucket    = "S3_BUCKET"
	KeyAccessKey = "S3_ACCESS_KEY_ID"
	KeySecretKey = "S3_SECRET_ACCESS_KEY"
	KeyPathStyle = "S3_PATH_STYLE"
)

// Store reads and writes opaque objects by key.
type Store interface {
	Put(ctx context.Context, key string, body []byte, contentType string) error
	Get(ctx context.Context, key string) ([]byte, error)
	Delete(ctx context.Context, key string) error
}

// DirBeside returns the data-room directory next to an avatar directory.
// An empty avatar directory uses a folder under the system temp dir.
func DirBeside(avatarDir string) string {
	if avatarDir == "" {
		return filepath.Join(os.TempDir(), "productexit-dataroom")
	}
	return filepath.Join(filepath.Dir(avatarDir), "dataroom")
}

// New returns a store that follows the storage settings on every call, so a
// change in the admin portal applies without a restart. dir is the local disk.
func New(dir string, settings Settings) Store {
	return &switching{local: NewLocal(dir), settings: settings}
}

type switching struct {
	local    Store
	settings Settings
}

func (s *switching) current() (Store, error) {
	driver := "local"
	if s.settings != nil {
		driver = strings.ToLower(strings.TrimSpace(s.settings.Get(KeyDriver)))
	}
	if driver == "" || driver == "local" {
		return s.local, nil
	}
	if driver != "s3" {
		return nil, errors.New("storage: driver must be local or s3")
	}
	return newS3(s.settings)
}

func (s *switching) Put(ctx context.Context, key string, body []byte, contentType string) error {
	st, err := s.current()
	if err != nil {
		return err
	}
	return st.Put(ctx, key, body, contentType)
}

func (s *switching) Get(ctx context.Context, key string) ([]byte, error) {
	st, err := s.current()
	if err != nil {
		return nil, err
	}
	return st.Get(ctx, key)
}

func (s *switching) Delete(ctx context.Context, key string) error {
	st, err := s.current()
	if err != nil {
		return err
	}
	return st.Delete(ctx, key)
}
