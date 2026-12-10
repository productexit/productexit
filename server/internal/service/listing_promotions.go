package service

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

// SetListingPromotionInput is an admin's choice of how long a listing is
// featured for free. EndEarlyAccess ends the listing's early-access window too.
type SetListingPromotionInput struct {
	EndRule        string `json:"endRule"`
	Days           int    `json:"days"`
	EndsOn         string `json:"endsOn"` // YYYY-MM-DD, UTC
	Note           string `json:"note"`
	EndEarlyAccess bool   `json:"endEarlyAccess"`
}

const maxPromotionDays = 3650

// SetListingPromotion features one listing for free and waives its success
// fee for deals opened while it runs, replacing any earlier promotion.
func (s *AdminService) SetListingPromotion(ctx context.Context, actorID, listingID uuid.UUID, in SetListingPromotionInput) error {
	if err := s.Authorize(ctx, actorID); err != nil {
		return err
	}
	in.Note = strings.TrimSpace(in.Note)
	if err := checkLen("The note", in.Note, 0, 500); err != nil {
		return err
	}
	now := time.Now().UTC()
	var endsAt *time.Time
	switch in.EndRule {
	case models.PromotionDays:
		if in.Days < 1 || in.Days > maxPromotionDays {
			return apierr.Validation("Days must be between 1 and 3650.")
		}
		t := now.AddDate(0, 0, in.Days)
		endsAt = &t
	case models.PromotionDate:
		day, err := time.Parse("2006-01-02", in.EndsOn)
		if err != nil {
			return apierr.Validation("Choose an end date.")
		}
		today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
		if !day.After(today) {
			return apierr.Validation("The end date must be after today.")
		}
		t := day.AddDate(0, 0, 1)
		endsAt = &t
	case models.PromotionUntilSold, models.PromotionUntilRemoved:
	default:
		return apierr.Validation("Choose how the promotion ends.")
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		l, err := repos.LockListingModeration(ctx, tx, listingID)
		if errors.Is(err, repos.ErrNotFound) {
			return errAdminListingNotFound
		}
		if err != nil {
			return err
		}
		switch l.Status {
		case models.ListingSold, models.ListingRemoved, models.ListingEnded, models.ListingWithdrawn:
			return apierr.Conflict("A " + l.Status + " listing can't be promoted.")
		}
		if err := repos.UpsertListingPromotion(ctx, tx, listingID, actorID, in.EndRule, endsAt, in.Note); err != nil {
			return err
		}
		if in.EndEarlyAccess {
			if _, err := endEarlyAccessTx(ctx, tx, actorID, listingID, l.Status); err != nil {
				return err
			}
		}
		return repos.AddAudit(ctx, tx, actorID, "listing.promotion_set", "listing", listingID, map[string]any{
			"endRule": in.EndRule, "endsAt": endsAt, "note": in.Note,
		})
	})
}

// EndListingPromotion stops a listing's promotion now. Ending one that already
// ended or ran out is not an error.
func (s *AdminService) EndListingPromotion(ctx context.Context, actorID, listingID uuid.UUID) error {
	if err := s.Authorize(ctx, actorID); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := repos.LockListingModeration(ctx, tx, listingID); errors.Is(err, repos.ErrNotFound) {
			return errAdminListingNotFound
		} else if err != nil {
			return err
		}
		ended, err := repos.EndListingPromotion(ctx, tx, listingID, &actorID, "admin")
		if err != nil || !ended {
			return err
		}
		return repos.AddAudit(ctx, tx, actorID, "listing.promotion_ended", "listing", listingID, nil)
	})
}

// endEarlyAccessTx opens a published listing to everyone now and alerts the
// saved searches that were waiting. It does nothing, and reports false, unless
// the listing is published and its public date is still ahead.
func endEarlyAccessTx(ctx context.Context, tx pgx.Tx, actorID, listingID uuid.UUID, status string) (bool, error) {
	if status != models.ListingPublished {
		return false, nil
	}
	early, err := repos.ListingInEarlyAccess(ctx, tx, listingID)
	if err != nil || !early {
		return false, err
	}
	if err := repos.ShowListingToEveryone(ctx, tx, listingID); err != nil {
		return false, err
	}
	if err := matchSavedSearches(ctx, tx, listingID); err != nil {
		return false, err
	}
	return true, repos.AddAudit(ctx, tx, actorID, "listing.early_access_ended", "listing", listingID, nil)
}

// ShowListingToEveryone ends a published listing's early-access window.
func (s *AdminService) ShowListingToEveryone(ctx context.Context, actorID, listingID uuid.UUID) error {
	if err := s.Authorize(ctx, actorID); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		l, err := repos.LockListingModeration(ctx, tx, listingID)
		if errors.Is(err, repos.ErrNotFound) {
			return errAdminListingNotFound
		}
		if err != nil {
			return err
		}
		ended, err := endEarlyAccessTx(ctx, tx, actorID, listingID, l.Status)
		if err != nil {
			return err
		}
		if !ended {
			return apierr.Conflict("Only a published listing in early access can be made public.")
		}
		return nil
	})
}
