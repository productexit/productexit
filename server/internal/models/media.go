package models

import (
	"time"

	"github.com/google/uuid"
)

// MaxGalleryImages is how many gallery images one product can have.
const MaxGalleryImages = 12

// MediaImage is one gallery image.
type MediaImage struct {
	ID  uuid.UUID `json:"id"`
	URL string    `json:"url"`
}

// MediaVideo is a product's featured video. EmbedURL is safe to put in an iframe.
type MediaVideo struct {
	Provider string `json:"provider"` // youtube | vimeo | loom
	URL      string `json:"url"`
	EmbedURL string `json:"embedUrl"`
}

// ImageURL is the public path for a gallery image. Files never change once
// stored, so no cache-busting version is needed.
func ImageURL(id uuid.UUID) string { return "/api/v1/product-images/" + id.String() }

// ProductImage is a stored gallery image row.
type ProductImage struct {
	ID        uuid.UUID
	File      string
	Position  int
	CreatedAt time.Time
}
