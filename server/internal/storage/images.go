package storage

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// Image key prefixes. Data-room keys are "<product>/<file>" and exports are
// "exports/<id>.zip", so these prefixes share one bucket with them.
const (
	PrefixAvatars       = "avatars"
	PrefixLogos         = "logos"
	PrefixProductImages = "product-images"
	PrefixOG            = "og"
	// PrefixAds holds boost ad creatives: ads/<boost id>/<format>-<hash>.png,
	// content-addressed, so an object never changes once written.
	PrefixAds = "ads"
	// PrefixEmailImages holds images used in emails. They are never deleted:
	// emails already sent still show them.
	PrefixEmailImages = "email-images"
)

// imageExts are the extensions a profile or listing image can have. A replacement deletes the
// other ones so a JPEG that becomes a PNG does not leave the old object.
var imageExts = []string{".jpg", ".png", ".webp"}

// Images stores avatars, logos, gallery images and Open Graph cards.
//
// Local files live under the avatar directory, one subdirectory per prefix.
// With STORAGE_DRIVER=s3 the same keys are objects in the shared bucket, and
// the directory is not used. Switching drivers does not copy objects.
//
// Files written before prefixes (a bare name in the avatar directory) are
// still read, and a new write deletes that leftover.
type Images struct {
	store Store
}

// NewImages returns an image store. An empty dir uses a folder under the
// system temp dir, which is what local development does when AVATAR_DIR is
// unset. settings nil keeps every object on local disk.
func NewImages(dir string, settings Settings) *Images {
	if dir == "" {
		dir = filepath.Join(os.TempDir(), "productexit-avatars")
	}
	return &Images{store: New(dir, settings)}
}

// PutImage writes prefix/name, replacing any earlier object, and deletes the
// other supported extensions plus the unprefixed file of the same name.
func (m *Images) PutImage(ctx context.Context, prefix, name string, body []byte, contentType string) error {
	key, err := imageKey(prefix, name)
	if err != nil {
		return err
	}
	if err := m.store.Put(ctx, key, body, contentType); err != nil {
		return err
	}
	base := strings.TrimSuffix(name, filepath.Ext(name))
	ext := filepath.Ext(name)
	for _, other := range imageExts {
		if other == ext {
			continue
		}
		_ = m.store.Delete(ctx, prefix+"/"+base+other)
		_ = m.store.Delete(ctx, base+other)
	}
	_ = m.store.Delete(ctx, name)
	return nil
}

// GetImage reads prefix/name. A missing prefixed object falls back to the
// unprefixed name so files stored before prefixes still load. The fallback
// is one extra lookup, and only when the prefixed object is absent.
func (m *Images) GetImage(ctx context.Context, prefix, name string) ([]byte, error) {
	key, err := imageKey(prefix, name)
	if err != nil {
		return nil, err
	}
	body, err := m.store.Get(ctx, key)
	if err == nil || !errors.Is(err, ErrNotFound) {
		return body, err
	}
	return m.store.Get(ctx, name)
}

// DeleteImage removes every supported extension of base, prefixed and not.
// A missing object is not an error.
func (m *Images) DeleteImage(ctx context.Context, prefix, base string) error {
	if !knownPrefix(prefix) {
		return errors.New("storage: unknown image prefix")
	}
	if err := safeObjectName(base); err != nil {
		return err
	}
	var first error
	for _, ext := range imageExts {
		for _, key := range []string{prefix + "/" + base + ext, base + ext} {
			if err := m.store.Delete(ctx, key); err != nil && first == nil {
				first = err
			}
		}
	}
	return first
}

// GetOG returns the cached card for listing id when its hash still matches.
// A missing card or a different hash returns ErrNotFound.
func (m *Images) GetOG(ctx context.Context, id, hash string) ([]byte, error) {
	if err := ogNames(id, hash); err != nil {
		return nil, err
	}
	meta, err := m.store.Get(ctx, PrefixOG+"/"+id+".meta")
	if err != nil {
		return nil, err
	}
	if string(meta) != hash {
		return nil, ErrNotFound
	}
	body, err := m.store.Get(ctx, PrefixOG+"/"+id+".png")
	if errors.Is(err, ErrNotFound) {
		return nil, ErrNotFound
	}
	return body, err
}

// PutOG stores the card and then the hash it was drawn from. The PNG is
// written first so a failed hash write cannot make the next read return an
// older image under the new hash.
func (m *Images) PutOG(ctx context.Context, id, hash string, png []byte) error {
	if err := ogNames(id, hash); err != nil {
		return err
	}
	if err := m.store.Put(ctx, PrefixOG+"/"+id+".png", png, "image/png"); err != nil {
		return err
	}
	return m.store.Put(ctx, PrefixOG+"/"+id+".meta", []byte(hash), "text/plain")
}

// AdKey is the storage key of a boost creative image.
func AdKey(boostID, name string) (string, error) {
	if err := safeObjectName(boostID); err != nil {
		return "", err
	}
	if err := safeObjectName(name); err != nil {
		return "", err
	}
	return PrefixAds + "/" + boostID + "/" + name, nil
}

// PutAd stores a boost creative under its key (see AdKey).
func (m *Images) PutAd(ctx context.Context, key string, png []byte) error {
	if err := adKeyValid(key); err != nil {
		return err
	}
	return m.store.Put(ctx, key, png, "image/png")
}

// GetAd reads a boost creative by its key.
func (m *Images) GetAd(ctx context.Context, key string) ([]byte, error) {
	if err := adKeyValid(key); err != nil {
		return nil, err
	}
	return m.store.Get(ctx, key)
}

func adKeyValid(key string) error {
	parts := strings.Split(key, "/")
	if len(parts) != 3 || parts[0] != PrefixAds || safeObjectName(parts[1]) != nil || safeObjectName(parts[2]) != nil {
		return errors.New("storage: invalid ad key")
	}
	return nil
}

func knownPrefix(prefix string) bool {
	switch prefix {
	case PrefixAvatars, PrefixLogos, PrefixProductImages, PrefixOG, PrefixEmailImages:
		return true
	default:
		return false
	}
}

func imageKey(prefix, name string) (string, error) {
	if !knownPrefix(prefix) {
		return "", errors.New("storage: unknown image prefix")
	}
	if err := safeObjectName(name); err != nil {
		return "", err
	}
	return prefix + "/" + name, nil
}

func safeObjectName(name string) error {
	if name == "" || name == "." || strings.ContainsAny(name, `/\`) || strings.Contains(name, "..") {
		return errors.New("storage: invalid image name")
	}
	return nil
}

func ogNames(id, hash string) error {
	if err := safeObjectName(id); err != nil {
		return err
	}
	if len(hash) != 16 {
		return errors.New("storage: invalid image name")
	}
	for _, c := range hash {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return errors.New("storage: invalid image name")
		}
	}
	return nil
}
