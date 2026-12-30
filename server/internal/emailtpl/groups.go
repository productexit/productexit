package emailtpl

// Groups are the headings the admin list of emails is sorted under, in order.
var Groups = []string{
	"Offers", "Auctions", "Deals", "NDAs and data room", "Messages", "Listings and boosts", "Seller reports",
	"Buyer alerts and digest", "Reviews", "Account and security", "Team", "Other",
}

var groupKeys = map[string][]string{
	"Offers":   {OfferReceived, OfferAccepted, OfferDeclined, OfferCountered, OfferExpired, OfferPaused, OfferWithdrawn, CounterAccepted, CounterDeclined},
	"Auctions": {AuctionCancelled, AuctionEndedSeller, AuctionReserveNotMet, AuctionWon, BidReceived, BidsVoided, Outbid},
	"Deals": {LOIOpened, LOIUpdated, LOISignatureNeeded, LOIExecuted, LOIProceedRequested, LOIProceeded, ExclusivityEnding, ExclusivityEnded,
		ExclusivityProposed, ExclusivityExtended, DealAgreementsReady, DealAgreementsUpdated, DealAgreementsReissued, DealAwaitingFunding, DealFunded,
		DealHandoverItemSent, DealHandoverItemConfirmed, DealInspectionStarted, DealCompleted, DealCancelled, DealRefunded, DealDisputeOpened,
		DealDisputeResolved, DealSupportMessage, DealInstallmentDue, DealEarnoutMeasured, DealEarnoutWaiting, ExecutedDocument, RevenueSourceRetired,
		RevenueConnectPrompt, SaleVisibilityAsk},
	"NDAs and data room": {NDASignedCopy, NDANewSignature, NDAApproved, NDADeclined, DDQuestionAsked, DDQuestionAnswered, DDQuestionClosed,
		DDReviewDelivered, ProofOfFundsExpiring},
	"Messages": {NewMessage, DealMessage},
	"Listings and boosts": {ListingApproved, ListingChangesRequested, ListingRemoved, ListingRestored, PlanNotPublished, FeaturedEnding,
		ChannelReviewApproved, ChannelReviewDeclined, BoostReviewReady, BoostChangesRequested, BoostNotStarted, BoostLive, BoostPaused, BoostResumed, BoostEnded},
	"Seller reports":          {ListingWeeklyReport, DraftReminder, ValuationReport},
	"Buyer alerts and digest": {WeeklyDigest, NewsletterConfirm, WatchlistUpdate, SavedSearchMatch, SavedSearchDigest, ListingInvitation},
	"Reviews":                 {DealReviewRequest, DealReviewReminder, ReviewPublished},
	"Account and security": {VerifyEmail, EmailChanged, PasswordReset, PasswordChanged, LoginLocked, MFAEnabled, MFADisabled, MFAReset, MFAResetRequested,
		AdminSecurityAlert, AccountSuspended, AccountReinstated, AccountDeletionScheduled, AccountDeleted, DataExportRequested, DataExportReady},
	"Team":  {TeamInvitation, TeamMemberJoined, TeamMemberLeft, TeamMemberRemoved},
	"Other": {TermsUpdated},
}

// Group is the heading the email is listed under, or "" when it has none.
func (d Def) Group() string {
	for group, keys := range groupKeys {
		for _, k := range keys {
			if k == d.Key {
				return group
			}
		}
	}
	return ""
}
