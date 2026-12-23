package repos

import (
	"context"

	"github.com/google/uuid"
)

// ListingIsChannel reports whether a listing sells a social channel.
func ListingIsChannel(ctx context.Context, db DBTX, listingID uuid.UUID) (bool, error) {
	var yes bool
	err := db.QueryRow(ctx, `SELECT p.asset_type = 'social_channel' FROM listings l JOIN products p ON p.id = l.product_id WHERE l.id = $1`, listingID).Scan(&yes)
	return yes, translate(err)
}

// channelReviewedAtSQL is when staff approved the current revenue exports of
// the channel p, or NULL. An approval counts only while the channel and its
// revenue are still the ones reviewed.
const channelReviewedAtSQL = `(SELECT max(rr.decided_at) FROM channel_revenue_reviews rr
	  JOIN channel_details rd ON rd.product_id = rr.product_id
	 WHERE rr.product_id = p.id AND rr.status = 'approved'
	   AND rr.channel_url = rd.channel_url AND rr.monthly_revenue_cents = rd.monthly_revenue_cents)`

// listingChannelSQL is a models.ListingChannel as JSON for the product p, or
// NULL when it is not a social channel. NDASettings masks it afterwards.
const listingChannelSQL = `(SELECT jsonb_build_object(
	    'platform', cd.platform, 'channelUrl', cd.channel_url, 'niche', cd.niche,
	    'subscribers', cd.subscribers, 'monthlyViews', cd.monthly_views, 'monetized', cd.monetized,
	    'brandAccount', cd.brand_account, 'activeStrikes', cd.active_strikes, 'contentNotes', cd.content_notes,
	    'monthlyRevenueCents', cd.monthly_revenue_cents, 'monthlyProfitCents', cd.monthly_profit_cents,
	    'revenueReviewedAt', ` + channelReviewedAtSQL + `)
	  FROM channel_details cd WHERE cd.product_id = p.id AND p.asset_type = 'social_channel')`
