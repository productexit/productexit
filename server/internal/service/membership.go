package service

import (
	"context"
	"errors"
	"net/http"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

// isMember reports whether the viewer is a Pro buyer. An anonymous viewer isn't.
func isMember(ctx context.Context, db repos.DBTX, viewerID *uuid.UUID) (bool, error) {
	if viewerID == nil {
		return false, nil
	}
	return hasEntitlement(ctx, db, *viewerID, models.BuyerPro, UserSubject())
}

// membershipRequired is the 403 for something only Pro buyers may do.
func membershipRequired(msg string) error {
	return apierr.New(http.StatusForbidden, "MEMBERSHIP_REQUIRED", msg)
}

// freeLimit reads a free-plan limit from platform_settings.
func freeLimit(ctx context.Context, db repos.DBTX, key string, fallback int) (int, error) {
	n := fallback
	if err := repos.GetSetting(ctx, db, key, &n); err != nil && !errors.Is(err, repos.ErrNotFound) {
		return 0, err
	}
	return max(n, 0), nil
}
