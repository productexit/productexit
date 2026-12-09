package service

import "time"

// Why a boost ended, which decides its refund (epic 32.B7). The founders are
// to confirm the policy; the numbers are integer cents, rounded down.
const (
	// Full refund of the price paid (unspent media if the ad may have spent).
	boostCauseSellerCancelled = "seller_cancelled"    // the seller cancelled before it ran
	boostCauseRejected        = "rejected"            // staff (or Meta) refused the ad before it ran
	boostCauseNotStarted      = "not_started"         // ineligible when the payment arrived
	boostCauseUnavailable     = "listing_unavailable" // sold, ended or under offer before it ran
	boostCauseStaffCancelled  = "staff_cancelled"     // staff ended it before it ran
	// No refund.
	boostCauseRefunded  = "refunded"  // staff already refunded it in full in Stripe
	boostCauseRemoved   = "removed"   // moderation removed the listing
	boostCauseSuspended = "suspended" // the seller was suspended
	boostCauseRevoked   = "revoked"   // staff revoked the entitlement
	// Unspent media budget.
	boostCauseSold             = "sold"              // the listing sold while it ran
	boostCauseListingEnded     = "listing_ended"     // the listing ended (auction, or under offer and not back)
	boostCauseStaffEnded       = "staff_ended"       // staff ended it early
	boostCausePlatformRejected = "platform_rejected" // Meta disapproved the ad after it ran
	// Reach shortfall.
	boostCauseCompleted = "completed" // ran to the end
)

// boostUnderOfferMaxPause is how long a boost waits paused under offer. After
// it, with the listing still not back on sale (a deal that stalled, or ended
// without relisting), the boost ends as listing_ended.
const boostUnderOfferMaxPause = 14 * 24 * time.Hour

// boostMoney is what a refund is computed from.
type boostMoney struct {
	PriceCents       int64
	MediaBudgetCents int64
	SpendCents       int64
	Impressions      int64
	Reach            int64
	MinReach         int64
	// SpendUnknown: the campaign was switched on in Meta and its final figures
	// aren't in yet, so the ad may have spent even though it never showed as
	// delivering.
	SpendUnknown bool
}

// boostRefundCents is the total refund the policy table gives for a cause:
//
//	cancelled before running, rejected before it ran,
//	never started                                -> the full price, when nothing was spent;
//	                                                media budget - spend when anything was,
//	                                                or may have been (Meta's final figures
//	                                                aren't in: recomputed once they are)
//	removed, seller suspended, entitlement revoked -> nothing
//	sold, ended or under offer and not back,
//	staff end, Meta rejected it after it ran     -> media budget - spend
//	ran to the end with reach < min_reach        -> media x (1 - reach/min_reach), rounded down
//	ran to the end and met min_reach             -> nothing
//
// Spend above the budget never makes a refund negative, and no refund is
// more than the price paid (a comped boost, price 0, never refunds; a
// discounted one refunds at most what was paid).
func boostRefundCents(cause string, m boostMoney) int64 {
	var cents int64
	switch cause {
	case boostCauseSellerCancelled, boostCauseRejected, boostCauseNotStarted, boostCauseUnavailable, boostCauseStaffCancelled:
		cents = m.PriceCents
		if m.SpendCents > 0 || m.Impressions > 0 || m.SpendUnknown {
			cents = m.MediaBudgetCents - m.SpendCents
		}
	case boostCauseSold, boostCauseListingEnded, boostCauseStaffEnded, boostCausePlatformRejected:
		cents = m.MediaBudgetCents - m.SpendCents
	case boostCauseCompleted:
		if m.MinReach <= 0 || m.Reach >= m.MinReach || m.MediaBudgetCents <= 0 {
			return 0
		}
		reach := max(m.Reach, 0)
		// media x (min - reach) / min, in integers: the division rounds down.
		cents = m.MediaBudgetCents * (m.MinReach - reach) / m.MinReach
	}
	return min(max(cents, 0), max(m.PriceCents, 0)) // removed, suspended, revoked, refunded, unknown: 0
}

// boostCauseText is a cause in words, for the seller's email and staff.
func boostCauseText(cause string) string {
	switch cause {
	case boostCauseSellerCancelled:
		return "You cancelled the boost before it started."
	case boostCauseRejected:
		return "The ad could not be approved."
	case boostCauseNotStarted:
		return "The listing could no longer be boosted when the payment arrived."
	case boostCauseUnavailable:
		return "The listing stopped being available before the boost started."
	case boostCauseStaffCancelled:
		return "Product Exit cancelled the boost before it started."
	case boostCauseRefunded:
		return "The payment was refunded."
	case boostCauseRemoved:
		return "The listing was removed."
	case boostCauseSuspended:
		return "The account was suspended."
	case boostCauseSold:
		return "The listing sold."
	case boostCauseListingEnded:
		return "The listing ended."
	case boostCauseStaffEnded:
		return "Product Exit ended the boost early."
	case boostCausePlatformRejected:
		return "The ad platform stopped the ad after it had run, so the boost ended early."
	case boostCauseRevoked:
		return "Product Exit withdrew the boost."
	case boostCauseCompleted:
		return "The boost ran its full length."
	}
	return ""
}
