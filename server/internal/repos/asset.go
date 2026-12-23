package repos

import (
	"context"
	"slices"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/models"
)

// notChannelSQL is true for software (product p). A social channel has no MRR,
// billing model or revenue connector, so SaaS figures and their filters,
// medians and comparables leave channels out.
const notChannelSQL = `p.asset_type <> '` + models.AssetSocialChannel + `'`

// dropSoftwareFigures makes sure a channel's page carries no MRR and no
// "verified revenue", whatever rows exist. Its revenue is in d.Channel, as the
// seller states it.
func dropSoftwareFigures(d *models.ListingDetail) {
	if d.AssetType != models.AssetSocialChannel {
		return
	}
	d.Metrics = models.ListingMetrics{MonthlyCostsCents: d.Metrics.MonthlyCostsCents}
	d.MRRHistory = []models.MRRPoint{}
	d.MRRCaveats = []models.MRRCaveat{}
	d.SaaSMetrics = []models.SaaSMetric{}
	d.Verifications = slices.DeleteFunc(d.Verifications, func(v models.Verification) bool {
		return v.Kind == models.VerificationRevenue
	})
}

// IsChannel reports whether a product is a social channel.
func IsChannel(ctx context.Context, db DBTX, productID uuid.UUID) (bool, error) {
	var channel bool
	err := db.QueryRow(ctx, `SELECT NOT (`+notChannelSQL+`) FROM products p WHERE p.id = $1`, productID).Scan(&channel)
	return channel, translate(err)
}
