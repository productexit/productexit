package service

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/weblinks"
)

// SetLinks replaces the product's social profiles and labeled links. Blank
// entries are dropped, so sending empty values clears them. Allowed on a live
// listing.
func (s *StudioService) SetLinks(ctx context.Context, ownerID, productID uuid.UUID, socials map[string]string, links []models.LabeledLink) (models.StudioProduct, error) {
	cleanSocials, msg := weblinks.Socials(socials)
	if msg != "" {
		return models.StudioProduct{}, apierr.Validation(msg)
	}
	cleanLinks, msg := weblinks.Links(links)
	if msg != "" {
		return models.StudioProduct{}, apierr.Validation(msg)
	}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := lockOwnedContent(ctx, tx, ownerID, productID); err != nil {
			return err
		}
		_, stored, err := repos.LinksFor(ctx, tx, productID)
		if err != nil {
			return err
		}
		if err := requireCleanText(addedText(linkLabels(stored), linkLabels(cleanLinks))...); err != nil {
			return err
		}
		return repos.SetProductLinks(ctx, tx, productID, cleanSocials, cleanLinks)
	})
	if err != nil {
		return models.StudioProduct{}, err
	}
	return s.Product(ctx, ownerID, productID)
}

func linkLabels(links []models.LabeledLink) []string {
	labels := make([]string, len(links))
	for i, l := range links {
		labels[i] = l.Label
	}
	return labels
}
