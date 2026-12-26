package service

import (
	"context"
	"errors"
	"path"
	"strings"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/gate"
	"github.com/productexit/productexit/server/internal/storage"
)

// saveImage checks a JPEG, PNG or WebP and stores it as prefix/base.ext.
// The returned name is the file name only; the prefix is not part of it.
func saveImage(ctx context.Context, images *storage.Images, prefix, base string, data []byte) (string, error) {
	if images == nil {
		return "", apierr.Unavailable("File storage isn't configured.")
	}
	if len(data) == 0 || len(data) > maxAvatarBytes {
		return "", apierr.Validation("Use a JPEG, PNG, or WebP image under 2 MB.")
	}
	ext, ok := sniffImage(data)
	if !ok {
		return "", apierr.Validation("Use a JPEG, PNG, or WebP image under 2 MB.")
	}
	data, err := stripImageMetadata(ctx, data, ext)
	if gate.Busy(err) || ctx.Err() != nil {
		return "", err
	}
	if err != nil {
		return "", apierr.Validation("Use a JPEG, PNG, or WebP image under 2 MB.")
	}
	name := base + ext
	if err := images.PutImage(ctx, prefix, name, data, contentType(name)); err != nil {
		return "", storageErr(err)
	}
	return name, nil
}

// readImage loads a stored upload by the file name recorded in the database.
func readImage(ctx context.Context, images *storage.Images, prefix, file, notFound string) ([]byte, string, error) {
	if images == nil {
		return nil, "", apierr.Unavailable("File storage isn't configured.")
	}
	if file == "" || strings.ContainsAny(file, `/\`) || strings.Contains(file, "..") {
		return nil, "", apierr.NotFound(notFound)
	}
	body, err := images.GetImage(ctx, prefix, file)
	if errors.Is(err, storage.ErrNotFound) {
		return nil, "", apierr.NotFound(notFound)
	}
	if err != nil {
		return nil, "", storageErr(err)
	}
	return body, contentType(file), nil
}

// deleteImage removes every extension of base. A missing object is ignored,
// as is a name that is not a single path segment.
func deleteImage(ctx context.Context, images *storage.Images, prefix, base string) {
	if images == nil || base == "" || strings.ContainsAny(base, `/\`) || strings.Contains(base, "..") {
		return
	}
	_ = images.DeleteImage(ctx, prefix, base)
}

// imageFileBase strips the extension from a stored file name.
func imageFileBase(name string) string {
	return strings.TrimSuffix(name, path.Ext(name))
}
