package service

import (
	"context"
	"errors"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/repos"
)

// channelListingsEnabled reads platform_settings.channel_listings_enabled.
// Missing means off.
func channelListingsEnabled(ctx context.Context, db repos.DBTX) (bool, error) {
	var on bool
	err := repos.GetSetting(ctx, db, "channel_listings_enabled", &on)
	if errors.Is(err, repos.ErrNotFound) {
		return false, nil
	}
	return on, err
}

// requireChannelListings refuses new social channels while they are switched off.
func requireChannelListings(ctx context.Context, db repos.DBTX) error {
	on, err := channelListingsEnabled(ctx, db)
	if err != nil {
		return err
	}
	if !on {
		return apierr.Conflict("Social channels can't be listed on Product Exit yet.")
	}
	return nil
}
