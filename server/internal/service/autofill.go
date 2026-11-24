package service

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/siteinfo"
)

// AutofillService reads a product's website to pre-fill a new listing.
type AutofillService struct {
	fetcher *siteinfo.Fetcher
	logger  *slog.Logger
}

// NewAutofillService builds an AutofillService.
func NewAutofillService(fetcher *siteinfo.Fetcher, logger *slog.Logger) *AutofillService {
	return &AutofillService{fetcher: fetcher, logger: logger}
}

// Draft fetches rawURL and returns the listing fields it could fill in.
// Nothing is stored; the seller reviews the draft before creating anything.
func (s *AutofillService) Draft(ctx context.Context, rawURL string) (models.AutofillDraft, error) {
	u, err := siteinfo.NormalizeURL(rawURL)
	if err != nil {
		return models.AutofillDraft{}, apierr.Validation("Enter your product's website, like https://example.com.")
	}
	page, err := s.fetcher.Fetch(ctx, u)
	if err != nil {
		if !errors.Is(err, siteinfo.ErrBlocked) && !errors.Is(err, siteinfo.ErrNotHTML) {
			s.logger.InfoContext(ctx, "listing autofill fetch failed", "host", u.Host, "err", err)
		}
		return models.AutofillDraft{}, apierr.New(http.StatusUnprocessableEntity, "SITE_UNREADABLE",
			"We couldn't read that website. Check the address, or fill in the details yourself.")
	}
	info := siteinfo.Extract(page)
	d := models.AutofillDraft{
		WebsiteURL:  u.String(), // what the seller entered, not where it redirected
		Name:        info.Name,
		Tagline:     info.Tagline,
		Description: info.Description,
		TechStack:   info.TechStack,
	}
	if models.Valid(info.Category, models.Categories) {
		d.Category = &info.Category
	}
	if models.Valid(info.BillingModel, models.BillingModels) {
		d.BillingModel = &info.BillingModel
	}
	if d.TechStack == nil {
		d.TechStack = []string{}
	}
	return d, nil
}
