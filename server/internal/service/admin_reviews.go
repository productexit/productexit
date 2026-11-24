package service

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

// ReviewReports lists reported reviews with their reports. status is open or closed.
// Staff see the review whether or not it is hidden.
func (s *AdminService) ReviewReports(ctx context.Context, actorID uuid.UUID, status string) ([]models.ReportedReview, error) {
	if _, err := s.AuthorizeStaff(ctx, actorID); err != nil {
		return nil, err
	}
	if status != "open" && status != "closed" {
		return nil, apierr.Validation("Status must be open or closed.")
	}
	ids, err := repos.ReportedReviewIDs(ctx, s.pool, status, 50)
	if err != nil {
		return nil, err
	}
	out := make([]models.ReportedReview, 0, len(ids))
	for _, id := range ids {
		r, err := repos.GetReview(ctx, s.pool, id)
		if err != nil {
			return nil, err
		}
		reason, name, err := repos.ReviewHiddenReason(ctx, s.pool, id)
		if err != nil {
			return nil, err
		}
		reports, err := repos.ReviewReports(ctx, s.pool, id, status)
		if err != nil {
			return nil, err
		}
		out = append(out, models.ReportedReview{Review: r, RevieweeName: name, HiddenReason: reason, Reports: reports, Status: status})
	}
	return out, nil
}

// HideReview takes a review off the public profile and out of the rating, and
// closes its open reports. The reason is kept in the audit log. A hidden
// review still counts in "deals completed".
func (s *AdminService) HideReview(ctx context.Context, actorID, reviewID uuid.UUID, reason string) error {
	if err := s.Authorize(ctx, actorID); err != nil {
		return err
	}
	reason = strings.TrimSpace(reason)
	if reason == "" || utf8.RuneCountInString(reason) > 2000 {
		return apierr.Validation("Give a reason of 1 to 2,000 characters.")
	}
	return s.moderateReview(ctx, actorID, reviewID, models.ReviewReportHide, reason)
}

// DismissReviewReports closes the open reports on a review and leaves it public.
func (s *AdminService) DismissReviewReports(ctx context.Context, actorID, reviewID uuid.UUID) error {
	if err := s.Authorize(ctx, actorID); err != nil {
		return err
	}
	return s.moderateReview(ctx, actorID, reviewID, models.ReviewReportDismiss, "")
}

func (s *AdminService) moderateReview(ctx context.Context, actorID, reviewID uuid.UUID, action, reason string) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, _, _, err := repos.LockReview(ctx, tx, reviewID); errors.Is(err, repos.ErrNotFound) {
			return errReviewNotFound
		} else if err != nil {
			return err
		}
		if action == models.ReviewReportHide {
			if err := repos.SetReviewHidden(ctx, tx, reviewID, actorID, true, reason); err != nil {
				return err
			}
		}
		reporters, err := repos.CloseReviewReports(ctx, tx, reviewID, actorID, action)
		if err != nil {
			return err
		}
		if action == models.ReviewReportDismiss && len(reporters) == 0 {
			return apierr.Conflict("This review has no open reports.")
		}
		return repos.AddAudit(ctx, tx, actorID, "review."+action, "deal_review", reviewID,
			map[string]any{"reason": reason, "reports": len(reporters)})
	})
}

// UnhideReview puts a hidden review back on the profile.
func (s *AdminService) UnhideReview(ctx context.Context, actorID, reviewID uuid.UUID) error {
	if err := s.Authorize(ctx, actorID); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, _, _, err := repos.LockReview(ctx, tx, reviewID); errors.Is(err, repos.ErrNotFound) {
			return errReviewNotFound
		} else if err != nil {
			return err
		}
		if err := repos.SetReviewHidden(ctx, tx, reviewID, actorID, false, ""); err != nil {
			return err
		}
		return repos.AddAudit(ctx, tx, actorID, "review.unhide", "deal_review", reviewID, nil)
	})
}
