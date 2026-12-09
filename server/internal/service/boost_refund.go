package service

// Why a boost ended, which decides its refund (epic 32.B7). The founders are
// to confirm the policy; the numbers are integer cents, rounded down.
const (
	// Full refund of the price paid.
	boostCauseSellerCancelled = "seller_cancelled"    // the seller cancelled before it ran
	boostCauseRejected        = "rejected"            // staff (or Meta) refused the ad
	boostCauseNotStarted      = "not_started"         // ineligible when the payment arrived
	boostCauseUnavailable     = "listing_unavailable" // sold, ended or under offer before it ran
	boostCauseStaffCancelled  = "staff_cancelled"     // staff ended it before it ran
	// No refund.
	boostCauseRefunded  = "refunded"  // staff already refunded it in full in Stripe
	boostCauseRemoved   = "removed"   // moderation removed the listing
	boostCauseSuspended = "suspended" // the seller was suspended
	// Unspent media budget.
	boostCauseSold         = "sold"          // the listing sold while it ran
	boostCauseListingEnded = "listing_ended" // the listing ended (auction, or under offer and not back)
	boostCauseStaffEnded   = "staff_ended"   // staff ended it early
	// Reach shortfall.
	boostCauseCompleted = "completed" // ran to the end
)

// boostMoney is what a refund is computed from.
type boostMoney struct {
	PriceCents       int64
	MediaBudgetCents int64
	SpendCents       int64
	Reach            int64
	MinReach         int64
}

// boostRefundCents is the refund the policy table gives for a cause:
//
//	cancelled before running, rejected, never started  -> the full price
//	removed by moderation, seller suspended             -> nothing
//	sold, ended or under offer and not back, staff end  -> media budget - spend
//	ran to the end with reach < min_reach               -> media x (1 - reach/min_reach), rounded down
//	ran to the end and met min_reach                    -> nothing
//
// Spend above the budget never makes a refund negative.
func boostRefundCents(cause string, m boostMoney) int64 {
	switch cause {
	case boostCauseSellerCancelled, boostCauseRejected, boostCauseNotStarted, boostCauseUnavailable, boostCauseStaffCancelled:
		return max(m.PriceCents, 0)
	case boostCauseSold, boostCauseListingEnded, boostCauseStaffEnded:
		return max(m.MediaBudgetCents-m.SpendCents, 0)
	case boostCauseCompleted:
		if m.MinReach <= 0 || m.Reach >= m.MinReach || m.MediaBudgetCents <= 0 {
			return 0
		}
		reach := max(m.Reach, 0)
		// media x (min - reach) / min, in integers: the division rounds down.
		return m.MediaBudgetCents * (m.MinReach - reach) / m.MinReach
	}
	return 0 // removed, suspended, refunded, or unknown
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
	case boostCauseCompleted:
		return "The boost ran its full length."
	}
	return ""
}
