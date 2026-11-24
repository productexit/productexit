package repos

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/models"
)

// LinksFor returns a product's social profiles and labeled links.
func LinksFor(ctx context.Context, db DBTX, productID uuid.UUID) ([]models.SocialLink, []models.LabeledLink, error) {
	var socials, links []byte
	if err := db.QueryRow(ctx, `SELECT socials, custom_links FROM products WHERE id = $1`, productID).Scan(&socials, &links); err != nil {
		return nil, nil, translate(err)
	}
	s, l := []models.SocialLink{}, []models.LabeledLink{}
	if err := json.Unmarshal(socials, &s); err != nil {
		return nil, nil, err
	}
	if err := json.Unmarshal(links, &l); err != nil {
		return nil, nil, err
	}
	return s, l, nil
}

// SetProductLinks replaces both link lists.
func SetProductLinks(ctx context.Context, db DBTX, productID uuid.UUID, socials []models.SocialLink, links []models.LabeledLink) error {
	s, err := json.Marshal(socials)
	if err != nil {
		return err
	}
	l, err := json.Marshal(links)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `UPDATE products SET socials = $2, custom_links = $3, updated_at = now() WHERE id = $1`, productID, s, l)
	return err
}
