package service

import (
	"context"
	"errors"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/storage"
	"github.com/productexit/productexit/server/internal/videolink"
)

func imageBase(id uuid.UUID) string { return "img-" + id.String() }

// attachMedia fills the gallery and video on a Studio product.
func (s *StudioService) attachMedia(ctx context.Context, productID uuid.UUID, p *models.StudioProduct) error {
	imgs, link, err := repos.MediaFor(ctx, s.pool, productID)
	if err != nil {
		return err
	}
	p.Images = imgs
	p.Video = videoFromLink(link)
	p.Socials, p.Links, err = repos.LinksFor(ctx, s.pool, productID)
	return err
}

// videoFromLink rebuilds the embed from a stored link; a link that no longer
// parses is treated as no video.
func videoFromLink(link string) *models.MediaVideo {
	v, err := videolink.Parse(link)
	if err != nil {
		return nil
	}
	return v
}

// AddImage appends a JPEG, PNG or WebP to the product's gallery.
func (s *StudioService) AddImage(ctx context.Context, ownerID, productID uuid.UUID, data []byte) (models.StudioProduct, error) {
	var stored string
	id := uuid.New()
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := lockOwnedContent(ctx, tx, ownerID, productID); err != nil {
			return err
		}
		existing, err := repos.ProductImages(ctx, tx, productID)
		if err != nil {
			return err
		}
		if len(existing) >= models.MaxGalleryImages {
			return apierr.Validation("A gallery holds up to 12 images. Remove one to add another.")
		}
		if stored, err = saveImage(ctx, s.images, storage.PrefixProductImages, imageBase(id), data); err != nil {
			return err
		}
		return repos.InsertProductImage(ctx, tx, productID, id, stored)
	})
	if err != nil {
		if stored != "" {
			deleteImage(ctx, s.images, storage.PrefixProductImages, imageBase(id))
		}
		return models.StudioProduct{}, err
	}
	return s.Product(ctx, ownerID, productID)
}

// DeleteImage removes one gallery image.
func (s *StudioService) DeleteImage(ctx context.Context, ownerID, productID, imageID uuid.UUID) (models.StudioProduct, error) {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := lockOwnedContent(ctx, tx, ownerID, productID); err != nil {
			return err
		}
		if _, err := repos.DeleteProductImage(ctx, tx, productID, imageID); err != nil {
			if errors.Is(err, repos.ErrNotFound) {
				return apierr.NotFound("Image not found.")
			}
			return err
		}
		return nil
	})
	if err != nil {
		return models.StudioProduct{}, err
	}
	deleteImage(ctx, s.images, storage.PrefixProductImages, imageBase(imageID))
	return s.Product(ctx, ownerID, productID)
}

// ReorderImages sets the gallery order. ids must be exactly the current images.
func (s *StudioService) ReorderImages(ctx context.Context, ownerID, productID uuid.UUID, ids []uuid.UUID) (models.StudioProduct, error) {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := lockOwnedContent(ctx, tx, ownerID, productID); err != nil {
			return err
		}
		existing, err := repos.ProductImages(ctx, tx, productID)
		if err != nil {
			return err
		}
		have := make([]uuid.UUID, 0, len(existing))
		for _, i := range existing {
			have = append(have, i.ID)
		}
		want := slices.Clone(ids)
		slices.SortFunc(have, func(a, b uuid.UUID) int { return slices.Compare(a[:], b[:]) })
		slices.SortFunc(want, func(a, b uuid.UUID) int { return slices.Compare(a[:], b[:]) })
		if !slices.Equal(have, want) {
			return apierr.Validation("The order must list each gallery image exactly once.")
		}
		return repos.SetImagePositions(ctx, tx, productID, ids)
	})
	if err != nil {
		return models.StudioProduct{}, err
	}
	return s.Product(ctx, ownerID, productID)
}

// SetVideo saves the featured video link; an empty link removes it.
func (s *StudioService) SetVideo(ctx context.Context, ownerID, productID uuid.UUID, link string) (models.StudioProduct, error) {
	v, err := videolink.Parse(link)
	if err != nil {
		return models.StudioProduct{}, apierr.Validation(videolink.Message)
	}
	stored := ""
	if v != nil {
		stored = v.URL
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := lockOwnedContent(ctx, tx, ownerID, productID); err != nil {
			return err
		}
		return repos.SetProductVideo(ctx, tx, productID, stored)
	})
	if err != nil {
		return models.StudioProduct{}, err
	}
	return s.Product(ctx, ownerID, productID)
}

// OpenImage returns a gallery image. Like logos, images are public and addressed
// by an unguessable id.
func (s *StudioService) OpenImage(ctx context.Context, imageID uuid.UUID) ([]byte, string, error) {
	file, err := repos.ProductImageFile(ctx, s.pool, imageID)
	if err != nil {
		if errors.Is(err, repos.ErrNotFound) {
			return nil, "", apierr.NotFound("Image not found.")
		}
		return nil, "", err
	}
	return readImage(ctx, s.images, storage.PrefixProductImages, file, "Image not found.")
}
