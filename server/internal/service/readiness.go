package service

import (
	"fmt"
	"time"

	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

// Readiness derives the "Ready to list?" checklist. Every item is computed
// from stored state, so the client can never mark a step done by itself, and
// Publish re-checks the same rules.
func Readiness(in repos.ReadinessInput) []models.ReadinessItem {
	deref := func(s *string) string {
		if s == nil {
			return ""
		}
		return *s
	}

	// Pre-revenue used to ask sellers to "Show traction". That step is not on
	// the checklist. Building and post-revenue show revenue verification as an
	// optional step: without it the figures are labelled self-reported.
	var revenueDone bool
	revenueDetail := "Optional: connect your payment provider so buyers see verified revenue. Without it, your figures show as self-reported"
	switch in.Stage {
	case models.StagePostRevenue:
		revenueDone = in.RevenueVerified
		if src := deref(in.RevenueSource); revenueDone && src != "" && src != "self_reported" {
			revenueDetail = sourceName(src) + " · read-only access"
		}
	case models.StagePreRevenue:
		revenueDetail = "Waitlist, analytics or GitHub stars"
	default: // building: nothing to verify yet
		revenueDetail = "Available once you have users"
	}

	domainDetail := "DNS record or a meta tag on your site"
	if in.DomainRef != nil {
		domainDetail = *in.DomainRef
	}

	// A product with no domain to verify (extension, app, API) skips the step
	// and lists with an "Unverified domain" badge instead (F-28).
	domainOptional := in.NoDomainKind != nil && !in.DomainVerified
	if domainOptional {
		domainDetail = "Optional: listed as an unverified domain (" + noDomainLabel(*in.NoDomainKind) + ")"
	}

	accountsDetail := "Services that transfer with the product"
	switch {
	case in.ServiceCount > 0:
		accountsDetail = fmt.Sprintf("%d services that transfer with the product", in.ServiceCount)
	case in.NoThirdPartyAccounts:
		accountsDetail = "No third-party accounts"
	}

	handoverDetail := "Choose the support window and non-compete, then sign"
	switch {
	case in.HasHandoverTerms && in.HandoverSigned:
		handoverDetail = "Signed non-compete and post-sale support"
	case in.HasHandoverTerms:
		handoverDetail = "Sign the non-compete and post-sale support contract"
	}

	// Source repo, code scan, and the README/runbook are not listing requirements.
	// Pre-revenue products also skip the traction step.
	items := make([]models.ReadinessItem, 0, 7)
	if in.AssetType == models.AssetSocialChannel {
		return channelReadiness(in, handoverDetail)
	}
	if in.Stage != models.StagePreRevenue {
		items = append(items, models.ReadinessItem{Key: models.ReadyRevenue, Done: revenueDone, Detail: revenueDetail, Optional: true})
	}
	items = append(items,
		models.ReadinessItem{Key: models.ReadyDomain, Done: in.DomainVerified, Detail: domainDetail, Optional: domainOptional},
		models.ReadinessItem{Key: models.ReadyAccounts, Done: in.ServiceCount > 0 || in.NoThirdPartyAccounts, Detail: accountsDetail},
		models.ReadinessItem{Key: models.ReadyListingCopy, Done: in.HasDescription && in.HasSaleReason, Detail: "Description and why you are selling"},
		models.ReadinessItem{Key: models.ReadyPrice, Done: in.PriceConfirmed, Detail: "Fixed price or auction, set on the right, then confirm here"},
		models.ReadinessItem{Key: models.ReadyHandoverTerms, Done: in.HasHandoverTerms && in.HandoverSigned, Detail: handoverDetail},
	)
	// Pre-revenue products aren't asked to verify revenue, but connecting a
	// source is recommended: it makes the numbers buyers see verified.
	if in.Stage == models.StagePreRevenue {
		detail := "Recommended: connect your payment provider so buyers see verified revenue"
		if in.RevenueVerified {
			detail = sourceName(deref(in.RevenueSource)) + " · read-only access"
		}
		items = append(items, models.ReadinessItem{Key: models.ReadyRevenueSource, Done: in.RevenueVerified, Detail: detail, Optional: true})
	}
	return items
}

// channelReviewMaxAge is how old a staff revenue review may be when a channel
// is published.
const channelReviewMaxAge = 90 * 24 * time.Hour

// channelReadiness is the checklist for a social channel. It has no domain,
// billing connector or account inventory; revenue is proved by a staff review.
func channelReadiness(in repos.ReadinessInput, handoverDetail string) []models.ReadinessItem {
	items := []models.ReadinessItem{
		{Key: models.ReadyChannelDetails, Done: in.HasChannelDetails, Detail: "Channel link, audience, monetization and revenue"},
	}
	if in.Stage == models.StagePostRevenue {
		done := in.ChannelReviewedAt != nil && time.Since(*in.ChannelReviewedAt) < channelReviewMaxAge
		detail := "Upload Studio or AdSense exports for our team to review"
		if done {
			detail = "Reviewed by staff on " + in.ChannelReviewedAt.UTC().Format("Jan 2, 2006")
		} else if in.ChannelReviewedAt != nil {
			detail = "The last review is over 90 days old. Upload newer exports"
		}
		items = append(items, models.ReadinessItem{Key: models.ReadyChannelReview, Done: done, Detail: detail})
	}
	return append(items,
		models.ReadinessItem{Key: models.ReadyListingCopy, Done: in.HasDescription && in.HasSaleReason, Detail: "Description and why you are selling"},
		models.ReadinessItem{Key: models.ReadyPrice, Done: in.PriceConfirmed, Detail: "Fixed price or auction, set on the right, then confirm here"},
		models.ReadinessItem{Key: models.ReadyHandoverTerms, Done: in.HasHandoverTerms && in.HandoverSigned, Detail: handoverDetail},
	)
}

// readyCount counts the finished required items. Optional ones never count.
func readyCount(items []models.ReadinessItem) int {
	n := 0
	for _, it := range items {
		if it.Done && !it.Optional {
			n++
		}
	}
	return n
}

// requiredCount counts the items a listing needs before it can publish.
func requiredCount(items []models.ReadinessItem) int {
	n := 0
	for _, it := range items {
		if !it.Optional {
			n++
		}
	}
	return n
}

func noDomainLabel(kind string) string {
	switch kind {
	case models.NoDomainBrowserExtension:
		return "browser extension"
	case models.NoDomainMobileApp:
		return "mobile app"
	case models.NoDomainAPIOnly:
		return "API only"
	default:
		return "no website"
	}
}

func sourceName(source string) string {
	switch source {
	case "stripe":
		return "Stripe"
	case "paddle":
		return "Paddle"
	case "lemon_squeezy":
		return "Lemon Squeezy"
	case "dodo_payments":
		return "Dodo Payments"
	default:
		return source
	}
}

// studioColumn places a product in the Studio pipeline.
func studioColumn(stage string, listingStatus *string) string {
	if listingStatus != nil {
		switch *listingStatus {
		case models.ListingPublished, models.ListingUnderOffer, models.ListingEnded, models.ListingSold,
			models.ListingPendingReview, models.ListingRemoved:
			return models.ColumnListed
		}
	}
	switch stage {
	case models.StagePreRevenue:
		return models.ColumnPreRevenue
	case models.StagePostRevenue:
		return models.ColumnPostRevenue
	default:
		return models.ColumnBuilding
	}
}

// suggestedPrice is 2.5x annualized MRR rounded to $500, or $5,000 without revenue.
func suggestedPrice(mrrCents *int64) int64 {
	const step = 50_000 // $500
	if mrrCents == nil || *mrrCents <= 0 {
		return 500_000
	}
	p := *mrrCents * 30
	p = (p + step/2) / step * step
	if p < step {
		p = step
	}
	return p
}
