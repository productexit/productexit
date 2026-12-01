package storage

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestImageKeysAndLegacyFiles(t *testing.T) {
	dir := t.TempDir()
	img := NewImages(dir, nil)
	ctx := t.Context()

	// A file from before prefixes, plus a stale other extension.
	if err := os.WriteFile(filepath.Join(dir, "user.jpg"), []byte("old-jpg"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "user.png"), []byte("old-png"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := img.GetImage(ctx, PrefixAvatars, "user.jpg")
	if err != nil || string(got) != "old-jpg" {
		t.Fatalf("legacy get = %q %v", got, err)
	}

	if err := img.PutImage(ctx, PrefixAvatars, "user.webp", []byte("new"), "image/webp"); err != nil {
		t.Fatal(err)
	}
	for _, leftover := range []string{"user.jpg", "user.png", "user.webp"} {
		if _, err := os.Stat(filepath.Join(dir, leftover)); !os.IsNotExist(err) {
			t.Fatalf("legacy %s still present: %v", leftover, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "avatars", "user.webp")); err != nil {
		t.Fatal(err)
	}
	got, err = img.GetImage(ctx, PrefixAvatars, "user.webp")
	if err != nil || string(got) != "new" {
		t.Fatalf("prefixed get = %q %v", got, err)
	}

	if err := img.PutImage(ctx, PrefixLogos, "logo-1.png", []byte("logo"), "image/png"); err != nil {
		t.Fatal(err)
	}
	if err := img.PutImage(ctx, PrefixLogos, "logo-1.jpg", []byte("logo2"), "image/jpeg"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "logos", "logo-1.png")); !os.IsNotExist(err) {
		t.Fatalf("replaced logo extension still present: %v", err)
	}
	if err := img.PutImage(ctx, PrefixProductImages, "img-1.png", []byte("img"), "image/png"); err != nil {
		t.Fatal(err)
	}

	id := "11111111-1111-1111-1111-111111111111"
	png := []byte("png-a")
	if err := img.PutOG(ctx, id, "0123456789abcdef", png); err != nil {
		t.Fatal(err)
	}
	if _, err := img.GetOG(ctx, id, "fedcba9876543210"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("stale hash: %v", err)
	}
	cached, err := img.GetOG(ctx, id, "0123456789abcdef")
	if err != nil || !bytes.Equal(cached, png) {
		t.Fatalf("og get = %q %v", cached, err)
	}
	if err := img.PutOG(ctx, id, "fedcba9876543210", []byte("png-b")); err != nil {
		t.Fatal(err)
	}

	var keys []string
	err = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			rel, err := filepath.Rel(dir, path)
			if err != nil {
				return err
			}
			keys = append(keys, filepath.ToSlash(rel))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{
		"avatars/user.webp":        true,
		"logos/logo-1.jpg":         true,
		"product-images/img-1.png": true,
		"og/" + id + ".png":        true,
		"og/" + id + ".meta":       true,
	}
	if len(keys) != len(want) {
		t.Fatalf("keys = %v", keys)
	}
	for _, k := range keys {
		if !want[k] {
			t.Fatalf("unexpected key %s in %v", k, keys)
		}
	}

	if err := img.DeleteImage(ctx, PrefixAvatars, "user"); err != nil {
		t.Fatal(err)
	}
	if err := img.DeleteImage(ctx, PrefixLogos, "logo-1"); err != nil {
		t.Fatal(err)
	}
	if err := img.DeleteImage(ctx, PrefixProductImages, "img-1"); err != nil {
		t.Fatal(err)
	}
	for _, prefix := range []string{PrefixAvatars, PrefixLogos, PrefixProductImages} {
		name := map[string]string{PrefixAvatars: "user.webp", PrefixLogos: "logo-1.jpg", PrefixProductImages: "img-1.png"}[prefix]
		if _, err := img.GetImage(ctx, prefix, name); !errors.Is(err, ErrNotFound) {
			t.Fatalf("%s still present: %v", name, err)
		}
	}
}

func TestImageNamesAndDriver(t *testing.T) {
	dir := t.TempDir()
	img := NewImages(dir, nil)
	ctx := t.Context()
	for _, name := range []string{"", ".", "..", "../x", "a/b", `a\b`} {
		if err := img.PutImage(ctx, PrefixAvatars, name, []byte("x"), "image/png"); err == nil {
			t.Fatalf("accepted name %q", name)
		}
	}
	if err := img.PutImage(ctx, "exports", "a.png", []byte("x"), "image/png"); err == nil {
		t.Fatal("accepted a prefix that belongs to exports")
	}
	if err := img.PutOG(ctx, "../x", "0123456789abcdef", []byte("x")); err == nil {
		t.Fatal("accepted an og id that leaves the prefix")
	}
	if err := img.PutOG(ctx, "ok", "not-hex", []byte("x")); err == nil {
		t.Fatal("accepted a bad og hash")
	}

	settings := mapSettings{"STORAGE_DRIVER": "local"}
	following := NewImages(dir, settings)
	if err := following.PutImage(ctx, PrefixLogos, "logo-9.png", []byte("L"), "image/png"); err != nil {
		t.Fatal(err)
	}
	settings["STORAGE_DRIVER"] = "s3"
	err := following.PutImage(ctx, PrefixLogos, "logo-9.png", []byte("L"), "image/png")
	if err == nil || !bytes.Contains([]byte(err.Error()), []byte("S3_BUCKET")) {
		t.Fatalf("s3 without credentials: %v", err)
	}
	settings["STORAGE_DRIVER"] = "gcs"
	if _, err := following.GetImage(ctx, PrefixLogos, "logo-9.png"); err == nil {
		t.Fatal("an unknown driver should fail")
	}
}
