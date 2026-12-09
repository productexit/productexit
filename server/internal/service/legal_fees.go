package service

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

// This file fills the {{...}} placeholders of the legal documents from
// platform_settings and the billing catalog, so the fees page says what is
// charged today. An item is shown with a price only when it can be bought: the
// catalog entry is active and has a Stripe price for its current amount.

// The statements shown when there is nothing to sell.
const (
	notOnSaleText     = "Not on sale at the moment."
	noPlansText       = "No paid listing plans are offered at the moment."
	noFeaturedText    = "No featured placements are on sale at the moment."
	noProText         = "Pro is not on sale at the moment."
	noRewardsText     = "No referral rewards are offered at the moment."
	noTeamSeatsText   = "Team seats are not offered at the moment, because Pro is not on sale."
	noBoostsText      = "Boosts: Not on sale at the moment."
	valuationKey      = "valuation_report"
	ddReviewKey       = "dd_review"
	backgroundKey     = "background_check"
	freeCheckText     = "Free: Product Exit pays for the check."
	defaultGraceDays  = 7
	defaultHoldDays   = 14
	defaultRewardBps  = 2000
	defaultEarlyHours = 48
)

// legalValues reads each setting and the catalog at most once per rendering.
type legalValues struct {
	ctx     context.Context
	db      repos.DBTX
	catalog []models.BillingProduct // sellable entries only
	loaded  bool
}

// legalPlaceholders maps each placeholder name to what fills it. Only the ones
// a document uses are looked up.
var legalPlaceholders = map[string]func(*legalValues) (string, error){
	"success_fee_percent":     (*legalValues).successFee,
	"escrow_fee_payer":        (*legalValues).escrowFeePayer,
	"tax_treatment":           (*legalValues).taxTreatment,
	"seller_note_fee":         (*legalValues).sellerNoteFee,
	"broker_fee_invoice":      (*legalValues).brokerFeeInvoice,
	"listing_plans":           (*legalValues).listingPlans,
	"featured_placements":     (*legalValues).featuredPlacements,
	"referral_perk":           (*legalValues).referralPerk,
	"buyer_pro_plans":         (*legalValues).buyerProPlans,
	"team_seats":              (*legalValues).teamSeats,
	"boost_packages":          (*legalValues).boostPackages,
	"early_access_benefit":    (*legalValues).earlyAccessBenefit,
	"free_saved_search_limit": (*legalValues).freeSavedSearchLimit,
	"free_watchlist_limit":    (*legalValues).freeWatchlistLimit,
	"billing_grace":           (*legalValues).billingGrace,
	"valuation_report_price":  (*legalValues).valuationReportPrice,
	"dd_review_price":         (*legalValues).ddReviewPrice,
	"background_check_price":  (*legalValues).backgroundCheckPrice,
	"other_products":          (*legalValues).otherProducts,
	"managed_sale_min":        (*legalValues).managedSaleMin,
	"referral_program":        (*legalValues).referralProgram,
}

// render fills the placeholders from the live settings and catalog, so the fee
// page can't drift from what is charged. Unknown placeholders are left as
// written. Replacement is a single pass: filled-in text is never expanded again.
func (s *LegalService) render(ctx context.Context, body string) (string, error) {
	if !strings.Contains(body, "{{") {
		return body, nil
	}
	v := &legalValues{ctx: ctx, db: s.pool}
	var pairs []string
	for name, fill := range legalPlaceholders {
		token := "{{" + name + "}}"
		if !strings.Contains(body, token) {
			continue
		}
		text, err := fill(v)
		if err != nil {
			return "", fmt.Errorf("legal placeholder %s: %w", name, err)
		}
		pairs = append(pairs, token, text)
	}
	return strings.NewReplacer(pairs...).Replace(body), nil
}

// optional reads a setting into dst, keeping dst's value when it isn't set.
func (v *legalValues) optional(key string, dst any) error {
	if err := repos.GetSetting(v.ctx, v.db, key, dst); err != nil && !errors.Is(err, repos.ErrNotFound) {
		return fmt.Errorf("%s: %w", key, err)
	}
	return nil
}

func (v *legalValues) count(key string, fallback int) (int, error) {
	return freeLimit(v.ctx, v.db, key, fallback)
}

// sellable lists the catalog entries that can be bought now, sorted by key.
func (v *legalValues) sellable(match func(models.BillingProduct) bool) ([]models.BillingProduct, error) {
	if !v.loaded {
		all, err := repos.ListBillingProducts(v.ctx, v.db, true)
		if err != nil {
			return nil, err
		}
		v.catalog = slices.DeleteFunc(all, func(p models.BillingProduct) bool { return !p.Synced })
		v.loaded = true
	}
	var out []models.BillingProduct
	for _, p := range v.catalog {
		if match(p) {
			out = append(out, p)
		}
	}
	return out, nil
}

func (v *legalValues) baseFeeBps() (int, error) {
	var bps int
	if err := repos.GetSetting(v.ctx, v.db, "success_fee_bps", &bps); err != nil {
		return 0, fmt.Errorf("success_fee_bps: %w", err)
	}
	return bps, nil
}

// bpsPercent writes basis points as a percentage: 350 is "3.5%".
func bpsPercent(bps int) string {
	whole, frac := bps/100, bps%100
	if frac == 0 {
		return strconv.Itoa(whole) + "%"
	}
	return strconv.Itoa(whole) + "." + strings.TrimRight(fmt.Sprintf("%02d", frac), "0") + "%"
}

func (v *legalValues) successFee() (string, error) {
	bps, err := v.baseFeeBps()
	return bpsPercent(bps), err
}

func (v *legalValues) escrowFeePayer() (string, error) {
	payer := "buyer"
	if err := v.optional("escrow_fee_payer", &payer); err != nil {
		return "", err
	}
	if text := map[string]string{"buyer": "the buyer", "seller": "the seller", "split": "the buyer and the seller, split equally"}[payer]; text != "" {
		return text, nil
	}
	return escapeMarkdown(payer), nil
}

func (v *legalValues) taxTreatment() (string, error) {
	var autoTax bool
	if err := v.optional("billing_automatic_tax", &autoTax); err != nil {
		return "", err
	}
	if autoTax {
		return taxStatementOn, nil
	}
	return taxStatementOff, nil
}

func (v *legalValues) sellerNoteFee() (string, error) {
	var on bool
	if err := v.optional("seller_note_fee_billing", &on); err != nil {
		return "", err
	}
	text := "If part of the price is paid later under a seller note, the success fee is still on the full price. " +
		"The fee on the part paid at closing goes through Escrow.com. "
	if on {
		return text + fmt.Sprintf("The fee on the part covered by the note is invoiced to the seller through Stripe after the deal completes, and is due within %d days.", feeInvoiceDays), nil
	}
	return text + "The fee on the part covered by the note is recorded as due from the seller. We are not invoicing it automatically at the moment.", nil
}

// brokerFeeInvoice is a further bullet, or nothing while the invoices are off.
func (v *legalValues) brokerFeeInvoice() (string, error) {
	var on bool
	if err := v.optional("broker_fee_invoicing", &on); err != nil || !on {
		return "", err
	}
	return "\n- After a deal completes, we also send an invoice for the success fee collected through Escrow.com, marked as already paid. It is not a second charge.", nil
}

func (v *legalValues) listingPlans() (string, error) {
	plans, err := loadPlans(v.ctx, v.db)
	if err != nil {
		return "", err
	}
	base, err := v.baseFeeBps()
	if err != nil {
		return "", err
	}
	var sections []string
	for _, plan := range []string{models.PlanPlus, models.PlanPremium} {
		cfg, ok := plans[plan]
		if !ok {
			continue
		}
		offers, err := v.sellable(func(p models.BillingProduct) bool {
			return plans.planFor(p) == plan && p.Kind == models.BillingKindOneTime && p.Subject() == models.SubjectListing
		})
		if err != nil {
			return "", err
		}
		lines := []string{"### " + models.PlanName(plan) + " plan", ""}
		if len(offers) == 0 {
			lines = append(lines, "- **Price:** "+notOnSaleText)
		}
		for _, p := range offers {
			lines = append(lines, "- **Price:** "+formatPrice(p.AmountCents, p.Currency)+", paid once per listing.")
		}
		fee := base
		if cfg.FeeBps != nil {
			fee = *cfg.FeeBps
		}
		lines = append(lines,
			"- **Success fee on a sale:** "+bpsPercent(fee)+".",
			"- A "+models.PlanName(plan)+" badge.",
			"- A place ahead of listings on lower plans published the same day, in the newest-first order.",
			"- A higher rank than listings on lower plans among new listings in the weekly digest, which has limited space.",
			"- The valuation report for the product while the listing is on this plan.")
		if cfg.HomepageDays > 0 {
			lines = append(lines, "- A place in the homepage featured area for "+plural(cfg.HomepageDays, "day")+".")
		}
		if plan == models.PlanPremium {
			lines = append(lines, "- A listing review call with our team.")
		}
		sections = append(sections, strings.Join(lines, "\n"))
	}
	if len(sections) == 0 {
		return noPlansText, nil
	}
	return strings.Join(sections, "\n\n"), nil
}

func isFeaturedOffer(p models.BillingProduct) bool {
	return p.IsFeatured() && p.Kind == models.BillingKindOneTime && p.Subject() == models.SubjectListing && p.DurationDays() > 0
}

func (v *legalValues) featuredPlacements() (string, error) {
	offers, err := v.sellable(isFeaturedOffer)
	if err != nil || len(offers) == 0 {
		return noFeaturedText, err
	}
	slices.SortStableFunc(offers, func(a, b models.BillingProduct) int { return a.DurationDays() - b.DurationDays() })
	lines := make([]string, len(offers))
	for i, p := range offers {
		lines[i] = "- **" + escapeMarkdown(p.Name) + ":** " + formatPrice(p.AmountCents, p.Currency) + " for " + plural(p.DurationDays(), "day") + "."
	}
	return strings.Join(lines, "\n"), nil
}

// referralPerk is a further bullet. The perk is only granted when the 7-day
// featured entry is in the catalog, whether or not it is on sale.
func (v *legalValues) referralPerk() (string, error) {
	p, err := repos.GetBillingProduct(v.ctx, v.db, models.Featured7Days)
	if errors.Is(err, repos.ErrNotFound) || (err == nil && p.DurationDays() <= 0) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return "- A seller who signed up through a referral link gets one free featured placement of " +
		plural(p.DurationDays(), "day") + " when a listing of theirs first goes live, unless the referral is held for review or has been cancelled.", nil
}

// isBoostOffer is a boost package that can be sold as one (checkBoostProduct).
func isBoostOffer(p models.BillingProduct) bool { return p.IsBoost() && checkBoostProduct(p) == nil }

// boostPackages lists each boost on sale: price, days, the ad budget in it
// and the minimum reach promised.
func (v *legalValues) boostPackages() (string, error) {
	offers, err := v.sellable(isBoostOffer)
	if err != nil || len(offers) == 0 {
		return noBoostsText, err
	}
	slices.SortStableFunc(offers, func(a, b models.BillingProduct) int { return a.DurationDays() - b.DurationDays() })
	lines := make([]string, len(offers))
	for i, p := range offers {
		lines[i] = "- **" + escapeMarkdown(p.Name) + ":** " + formatPrice(p.AmountCents, p.Currency) + " for " +
			plural(p.DurationDays(), "day") + ", of which " + formatPrice(p.MediaBudgetCents(), p.Currency) +
			" is ad budget. Minimum reach: " + formatCount(p.MinReach()) + " people."
	}
	return strings.Join(lines, "\n"), nil
}

func isProOffer(p models.BillingProduct) bool {
	return p.Grants() == models.BuyerPro && p.Kind == models.BillingKindSubscription && p.Subject() == models.SubjectUser
}

func (v *legalValues) buyerProPlans() (string, error) {
	offers, err := v.sellable(isProOffer)
	if err != nil || len(offers) == 0 {
		return noProText, err
	}
	// Shortest billing period first.
	slices.SortStableFunc(offers, func(a, b models.BillingProduct) int { return intervalRank(a.Interval) - intervalRank(b.Interval) })
	return priceList(offers), nil
}

// isSeatOffer is a team seat add-on: anything granting buyer_pro_seat, under
// that key or metadata.grants, as checkout and the seat count find it.
func isSeatOffer(p models.BillingProduct) bool {
	return p.Grants() == models.BuyerProSeat && p.Subject() == models.SubjectUser
}

// seatCount is the seats a catalog entry gives: metadata.seats, or 1, as
// repos.seatCountSQL reads it.
func seatCount(p models.BillingProduct) int {
	var n int
	switch v := p.Metadata["seats"].(type) {
	case float64:
		n = int(v)
	case int:
		n = v
	}
	return max(n, 1)
}

func (v *legalValues) teamSeats() (string, error) {
	pro, err := v.sellable(isProOffer)
	if err != nil {
		return "", err
	}
	addOns, err := v.sellable(isSeatOffer)
	if err != nil {
		return "", err
	}
	return teamSeatsText(pro, addOns), nil
}

// teamSeatsText lists the seats each Pro plan on sale includes and the seat
// add-ons on sale. Add-ons only count alongside the buyer's own Pro, so with no
// Pro on sale nothing about seats is offered.
func teamSeatsText(pro, addOns []models.BillingProduct) string {
	if len(pro) == 0 {
		return noTeamSeatsText
	}
	slices.SortStableFunc(pro, func(a, b models.BillingProduct) int { return intervalRank(a.Interval) - intervalRank(b.Interval) })
	same := true
	for _, p := range pro {
		same = same && seatCount(p) == seatCount(pro[0])
	}
	var included string
	if same {
		included = plural(seatCount(pro[0]), "seat")
	} else {
		parts := make([]string, len(pro))
		for i, p := range pro {
			parts[i] = plural(seatCount(p), "seat") + " with " + escapeMarkdown(p.Name)
		}
		included = strings.Join(parts, ", ")
	}
	lines := []string{"- **Included with Pro:** " + included + ", counting the subscriber's own."}
	if len(addOns) == 0 {
		lines = append(lines, "- **Extra seats:** "+notOnSaleText)
	}
	slices.SortStableFunc(addOns, func(a, b models.BillingProduct) int { return intervalRank(a.Interval) - intervalRank(b.Interval) })
	for _, p := range addOns {
		lines = append(lines, "- **"+escapeMarkdown(p.Name)+":** "+formatPrice(p.AmountCents, p.Currency)+", "+priceTerms(p)+
			", for "+plural(seatCount(p), "extra seat")+".")
	}
	return strings.Join(lines, "\n")
}

func intervalRank(interval string) int {
	switch interval {
	case "month":
		return 1
	case "year":
		return 2
	}
	return 0
}

// priceList is one bullet per catalog entry.
func priceList(offers []models.BillingProduct) string {
	lines := make([]string, len(offers))
	for i, p := range offers {
		lines[i] = "- **" + escapeMarkdown(p.Name) + ":** " + formatPrice(p.AmountCents, p.Currency) + ", " + priceTerms(p) + "."
	}
	return strings.Join(lines, "\n")
}

// priceTerms says how an entry is paid: "per month", "paid once, for 7 days".
func priceTerms(p models.BillingProduct) string {
	switch {
	case p.Kind == models.BillingKindSubscription:
		return "per " + p.Interval
	case p.DurationDays() > 0:
		return "paid once, for " + plural(p.DurationDays(), "day")
	}
	return "paid once"
}

func (v *legalValues) earlyAccessBenefit() (string, error) {
	hours, err := v.count("early_access_hours", defaultEarlyHours)
	if err != nil {
		return "", err
	}
	if hours == 0 {
		return "- Early access to new listings is not switched on at the moment.", nil
	}
	return "- Early access: Pro buyers see new listings " + plural(hours, "hour") +
		" before they are public. A seller can switch this off or end it early.", nil
}

func (v *legalValues) freeSavedSearchLimit() (string, error) {
	n, err := v.count("free_saved_search_limit", 3)
	return strconv.Itoa(n), err
}

func (v *legalValues) freeWatchlistLimit() (string, error) {
	n, err := v.count("free_watchlist_limit", 25)
	return strconv.Itoa(n), err
}

func (v *legalValues) billingGrace() (string, error) {
	days, err := v.count("billing_grace_days", defaultGraceDays)
	if err != nil {
		return "", err
	}
	if days == 0 {
		return "If a renewal payment fails, Pro ends.", nil
	}
	return "If a renewal payment fails, Pro stays on for " + plural(days, "day") +
		" while the payment is retried, and then ends unless a payment has succeeded.", nil
}

func (v *legalValues) offerOrNone(match func(models.BillingProduct) bool) (string, error) {
	offers, err := v.sellable(match)
	if err != nil || len(offers) == 0 {
		return notOnSaleText, err
	}
	return priceList(offers), nil
}

// The valuation report is checked per listing, under its key or a grant of it.
func isValuationOffer(p models.BillingProduct) bool {
	return p.Grants() == valuationKey && p.Subject() == models.SubjectListing
}

// An assisted review is only ever used up under its own key.
func isDDReviewOffer(p models.BillingProduct) bool { return p.Key == ddReviewKey }

func (v *legalValues) valuationReportPrice() (string, error) {
	return v.offerOrNone(isValuationOffer)
}

func (v *legalValues) ddReviewPrice() (string, error) { return v.offerOrNone(isDDReviewOffer) }

func isBackgroundCheckOffer(p models.BillingProduct) bool { return p.Key == backgroundKey }

// backgroundCheckPrice says the check is free when the platform pays for it.
func (v *legalValues) backgroundCheckPrice() (string, error) {
	required, err := backgroundCheckRequiresPayment(v.ctx, v.db)
	if err != nil || !required {
		return freeCheckText, err
	}
	return v.offerOrNone(isBackgroundCheckOffer)
}

// otherProducts is a whole section for anything else on sale, or nothing.
func (v *legalValues) otherProducts() (string, error) {
	plans, err := loadPlans(v.ctx, v.db)
	if err != nil {
		return "", err
	}
	offers, err := v.sellable(func(p models.BillingProduct) bool {
		return plans.planFor(p) == "" && !isFeaturedOffer(p) && !isProOffer(p) && !isSeatOffer(p) && !isValuationOffer(p) && !isDDReviewOffer(p) && !isBackgroundCheckOffer(p) && !p.IsBoost()
	})
	if err != nil || len(offers) == 0 {
		return "", err
	}
	return "## Other items on sale\n\n" + priceList(offers) + "\n\n", nil
}

func (v *legalValues) managedSaleMin() (string, error) {
	cents := int64(managedDefaultMinCents)
	if err := v.optional("managed_sale_min_cents", &cents); err != nil {
		return "", err
	}
	// The threshold is set in US cents.
	return formatPrice(cents, "usd"), nil
}

func (v *legalValues) referralProgram() (string, error) {
	reward, err := v.count("referral_reward_bps", defaultRewardBps)
	if err != nil {
		return "", err
	}
	const intro = "Referrals do not change what anyone pays in success fees."
	if reward == 0 {
		return intro + " " + noRewardsText, nil
	}
	hold, err := v.count("referral_hold_days", defaultHoldDays)
	if err != nil {
		return "", err
	}
	threshold, err := w9Threshold(v.ctx, v.db)
	if err != nil {
		return "", err
	}
	out := intro + "\n\n" +
		"- If someone you referred sells on Product Exit, you earn " + bpsPercent(reward) + " of the success fee on that deal.\n" +
		"- It is earned when the deal completes, if the seller's identity is verified and the referral has not been held for review or cancelled. " +
		"We hold some referrals for review, for example when the two accounts appear to be connected.\n" +
		"- A reward is held for " + plural(hold, "day") + " before it can be paid, and is cancelled if the deal is refunded.\n" +
		"- We pay rewards outside the platform."
	if threshold > 0 {
		out += "\n- Once payments to you in a calendar year would exceed " + formatPrice(threshold, "usd") +
			", we need a W-9 form from you before paying more."
	}
	return out, nil
}

// Currencies whose Stripe amounts don't have two decimal places.
var (
	zeroDecimalCurrencies  = []string{"BIF", "CLP", "DJF", "GNF", "JPY", "KMF", "KRW", "MGA", "PYG", "RWF", "VND", "VUV", "XAF", "XOF", "XPF"}
	threeDecimalCurrencies = []string{"BHD", "JOD", "KWD", "OMR", "TND"}
)

// formatPrice writes an amount in a currency's smallest unit, as the catalog
// and Stripe hold it, with the ISO code so currencies can't be confused:
// "USD 1,490", "EUR 9.50", "JPY 500". No floating point is used.
func formatPrice(amount int64, currency string) string {
	code := strings.ToUpper(strings.TrimSpace(currency))
	digits, unit := 2, int64(100)
	switch {
	case slices.Contains(zeroDecimalCurrencies, code):
		digits, unit = 0, 1
	case slices.Contains(threeDecimalCurrencies, code):
		digits, unit = 3, 1000
	}
	whole := strconv.FormatInt(amount/unit, 10)
	for i := len(whole) - 3; i > 0; i -= 3 {
		whole = whole[:i] + "," + whole[i:]
	}
	if rem := amount % unit; rem != 0 {
		whole += fmt.Sprintf(".%0*d", digits, rem)
	}
	return code + " " + whole
}

var markdownEscaper = strings.NewReplacer(
	`\`, `\\`, "`", "\\`", "*", `\*`, "_", `\_`, "[", `\[`, "]", `\]`, "<", `\<`, ">", `\>`,
	"#", `\#`, "|", `\|`, "~", `\~`, "&", `\&`, "{", `\{`, "}", `\}`,
)

// escapeMarkdown makes text an admin typed (a catalog name) show as written, on one line.
func escapeMarkdown(s string) string {
	return markdownEscaper.Replace(strings.Join(strings.Fields(s), " "))
}
