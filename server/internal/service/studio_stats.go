package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/storage"
)

const (
	maxTraction       = 6
	maxTractionValue  = 1_000_000_000_000
	maxPayingCustomer = 100_000_000
)

// earliestStart is the oldest start date a seller can claim.
var earliestStart = time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC)

// UpdateStatsInput replaces the seller-entered numbers on a listing. Every
// field is optional: null (or omitted) clears it, and the box disappears.
type UpdateStatsInput struct {
	MRRCents             *int64                  `json:"mrrCents"`
	TrailingRevenueCents *int64                  `json:"trailingRevenueCents"`
	PayingCustomers      *int                    `json:"payingCustomers"`
	ChurnBps             *int                    `json:"churnBps"`
	NRRBps               *int                    `json:"nrrBps"`
	ChurnedMRRCents      *int64                  `json:"churnedMrrCents"`
	NewCustomers         *int                    `json:"newCustomers"`
	MarketingSpendCents  *int64                  `json:"marketingSpendCents"`
	MonthlyCostsCents    *int64                  `json:"monthlyCostsCents"`
	StartedOn            string                  `json:"startedOn"` // YYYY-MM-DD; empty keeps the current date
	Traction             []models.TractionSignal `json:"traction"`
}

// UpdateStats saves the numbers behind a listing's stats boxes. It works on a
// draft or a live listing; revenue figures are labelled self-reported until a
// connector verifies them.
func (s *StudioService) UpdateStats(ctx context.Context, ownerID, productID uuid.UUID, in UpdateStatsInput) (models.StudioProduct, error) {
	for _, c := range []struct {
		label string
		v     *int64
	}{{"Monthly recurring revenue", in.MRRCents}, {"Trailing 12-month revenue", in.TrailingRevenueCents},
		{"Monthly costs", in.MonthlyCostsCents}, {"Churned MRR", in.ChurnedMRRCents},
		{"Marketing spend", in.MarketingSpendCents}} {
		if c.v != nil && (*c.v < 0 || *c.v > MaxPriceCents) {
			return models.StudioProduct{}, apierr.Validation(c.label + " is out of range.")
		}
	}
	if in.PayingCustomers != nil && (*in.PayingCustomers < 0 || *in.PayingCustomers > maxPayingCustomer) {
		return models.StudioProduct{}, apierr.Validation("Paying customers is out of range.")
	}
	if in.NewCustomers != nil && (*in.NewCustomers < 0 || *in.NewCustomers > maxPayingCustomer) {
		return models.StudioProduct{}, apierr.Validation("New customers is out of range.")
	}
	if in.ChurnBps != nil && (*in.ChurnBps < 0 || *in.ChurnBps > 10000) {
		return models.StudioProduct{}, apierr.Validation("Monthly churn must be between 0% and 100%.")
	}
	if in.NRRBps != nil && (*in.NRRBps < 0 || *in.NRRBps > 100000) {
		return models.StudioProduct{}, apierr.Validation("Net revenue retention must be between 0% and 1,000%.")
	}

	var started *time.Time
	if d := strings.TrimSpace(in.StartedOn); d != "" {
		t, err := time.Parse("2006-01-02", d)
		if err != nil || t.Before(earliestStart) || t.After(time.Now().UTC().AddDate(0, 0, 1)) {
			return models.StudioProduct{}, apierr.Validation("Start date must be a past date (YYYY-MM-DD).")
		}
		started = &t
	}

	if len(in.Traction) > maxTraction {
		return models.StudioProduct{}, apierr.Validation(fmt.Sprintf("Add at most %d traction numbers.", maxTraction))
	}
	traction := make([]models.TractionSignal, 0, len(in.Traction))
	seen := map[string]bool{}
	for _, t := range in.Traction {
		t.Label = strings.TrimSpace(t.Label)
		if t.Label == "" && t.Value == 0 {
			continue // an untouched blank row
		}
		if err := checkLen("Traction label", t.Label, 1, 40); err != nil {
			return models.StudioProduct{}, err
		}
		if t.Value < 0 || t.Value > maxTractionValue {
			return models.StudioProduct{}, apierr.Validation(fmt.Sprintf("%s is out of range.", t.Label))
		}
		if key := strings.ToLower(t.Label); seen[key] {
			return models.StudioProduct{}, apierr.Validation(fmt.Sprintf("%q is listed twice.", t.Label))
		} else {
			seen[key] = true
		}
		traction = append(traction, t)
	}

	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := lockOwnedContent(ctx, tx, ownerID, productID); err != nil {
			return err
		}
		if err := requireNotChannel(ctx, tx, productID); err != nil {
			return err
		}
		stored, err := repos.TractionSignals(ctx, tx, productID)
		if err != nil {
			return err
		}
		if err := requireCleanText(addedText(tractionLabels(stored), tractionLabels(traction))...); err != nil {
			return err
		}
		costs := in.MonthlyCostsCents
		if costs != nil {
			// A figure that matches the account inventory stays linked to it.
			services, err := repos.ProductServices(ctx, tx, productID)
			if err != nil {
				return err
			}
			if sum := repos.SumServiceCosts(services); sum != nil && *sum == *costs {
				costs = nil
			}
		}
		return repos.SaveProductStats(ctx, tx, productID, repos.StatsWrite{
			MRRCents: in.MRRCents, TrailingRevenueCents: in.TrailingRevenueCents, PayingCustomers: in.PayingCustomers,
			ChurnBps: in.ChurnBps, NRRBps: in.NRRBps, ChurnedMRRCents: in.ChurnedMRRCents, NewCustomers: in.NewCustomers,
			MarketingSpendCents: in.MarketingSpendCents, MonthlyCostsCents: costs, StartedOn: started, Traction: traction,
		})
	})
	if err != nil {
		return models.StudioProduct{}, err
	}
	return s.Product(ctx, ownerID, productID)
}

func tractionLabels(signals []models.TractionSignal) []string {
	labels := make([]string, len(signals))
	for i, t := range signals {
		labels[i] = t.Label
	}
	return labels
}

// SaveLogo stores a JPEG, PNG or WebP logo for the product.
func (s *StudioService) SaveLogo(ctx context.Context, ownerID, productID uuid.UUID, data []byte) (models.StudioProduct, error) {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := lockOwnedContent(ctx, tx, ownerID, productID); err != nil {
			return err
		}
		name, err := saveImage(ctx, s.images, storage.PrefixLogos, logoBase(productID), data)
		if err != nil {
			return err
		}
		return repos.SetProductLogo(ctx, tx, productID, name)
	})
	if err != nil {
		return models.StudioProduct{}, err
	}
	return s.Product(ctx, ownerID, productID)
}

// RemoveLogo clears the product's logo, so listings fall back to its initial.
func (s *StudioService) RemoveLogo(ctx context.Context, ownerID, productID uuid.UUID) (models.StudioProduct, error) {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := lockOwnedContent(ctx, tx, ownerID, productID); err != nil {
			return err
		}
		if err := repos.SetProductLogo(ctx, tx, productID, ""); err != nil {
			return err
		}
		deleteImage(ctx, s.images, storage.PrefixLogos, logoBase(productID))
		return nil
	})
	if err != nil {
		return models.StudioProduct{}, err
	}
	return s.Product(ctx, ownerID, productID)
}

// OpenLogo returns a product's logo. Like profile photos, logos are public.
func (s *StudioService) OpenLogo(ctx context.Context, productID uuid.UUID) ([]byte, string, error) {
	file, err := repos.ProductLogo(ctx, s.pool, productID)
	if err != nil {
		if errors.Is(err, repos.ErrNotFound) {
			return nil, "", apierr.NotFound("Logo not found.")
		}
		return nil, "", err
	}
	return readImage(ctx, s.images, storage.PrefixLogos, file, "Logo not found.")
}

func logoBase(productID uuid.UUID) string { return "logo-" + productID.String() }
