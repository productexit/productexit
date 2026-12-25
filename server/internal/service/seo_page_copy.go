package service

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/productexit/productexit/server/internal/models"
)

// This file writes the text of /about, /pricing, /valuation and /sold for
// crawlers. The app shows the same words from clients/web/src/lib/page-copy.ts;
// TestPageCopyMatchesTheApp compares the two.

type copySection struct{ heading, body string }

type copyFact struct{ label, text string }

const companyLegalName = "Lextures LLC"

// socialAccounts are SOCIAL_ACCOUNTS in clients/web/src/lib/social-accounts.ts.
var socialAccounts = []string{
	"https://x.com/Product_Exit",
	"https://www.instagram.com/productexit/",
	"https://www.linkedin.com/company/product-exit",
}

const aboutIntro = "Product Exit is a marketplace where people buy and sell software and YouTube channels. It is run by Lextures LLC."

var aboutSections = []copySection{
	{"What is sold here", "Web apps, mobile apps, browser extensions, APIs, whole companies and YouTube channels. Some earn already and some have no revenue yet. Each listing says which."},
	{"How a sale works", "The buyer makes an offer or wins an auction. Both sides sign the agreements in a deal room. The buyer pays Escrow.com, and the seller hands everything over against a checklist. Escrow.com pays the seller when the buyer accepts, or when the inspection period ends without a problem being raised there."},
}

const aboutChecksIntro = "Sellers can prove parts of their listing, and the listing shows the checks it has passed. Everything else is the word of the seller, so check it before you buy."

var aboutChecks = []copyFact{
	{"Revenue", "read from the payment provider of the seller: Stripe, Paddle, Lemon Squeezy or Dodo Payments."},
	{"Traffic", "read from the Plausible account of the seller."},
	{"Domain", "the seller proved they control it."},
	{"Identity", "Stripe checked the ID of the person."},
}

var aboutLimits = copySection{"What we do not do", "Product Exit is a venue. We are not the buyer or the seller in any sale, we never hold the purchase money, and we do not give legal, tax or investment advice."}

const valuationMethod = "Small SaaS businesses usually sell for a multiple of their annual recurring revenue. We start from a typical multiple for your category, based on public small-business SaaS benchmarks until we have enough sales on Product Exit, then adjust it. The low and high figures are a fixed spread around the middle."

var valuationFactors = []copyFact{
	{"Growth", "growing revenue raises the multiple, and shrinking revenue lowers it."},
	{"Churn", "losing 2% of revenue a month or less raises it. More than 5% lowers it."},
	{"Profit margin", "40% or more raises it. Under 10% lowers it."},
	{"Age", "three years or more raises it. Under a year lowers it."},
	{"Owner time", "10 hours a week or less raises it. More than 40 lowers it."},
	{"Customers", "one customer paying 20% of revenue or more lowers it."},
	{"Verified revenue", "revenue read from the payment provider raises it."},
}

const (
	valuationExample = "Take a two-year-old SaaS with $5,000 in monthly recurring revenue, or $60,000 a year. It grows 30% a year, loses 3% of revenue a month and keeps a 50% profit margin. The owner works 15 hours a week, and the largest customer pays 15% of revenue. It starts at 3 times annual revenue, gains 0.18 for growth and 0.4 for margin, and ends at 3.58 times. That is about $215,000, in a range from $172,000 to $269,000."
	valuationCaveat  = "This is an estimate, not financial advice. What a buyer pays depends on the buyer and on diligence."
)

var soldReading = []copyFact{
	{"Multiple", "the sale price divided by a year of revenue, taken as 12 times the monthly recurring revenue on the day the deal closed. A business with no revenue has none."},
	{"Medians", "shown once a category has 5 public sales, so one unusual sale does not set the figure."},
	{"Privacy", "the seller chooses whether a sale is shown by name, anonymously or not at all."},
}

func sectionsHTML(sections ...copySection) string {
	var b strings.Builder
	for _, s := range sections {
		b.WriteString(textHTML("h2", s.heading) + textHTML("p", s.body))
	}
	return b.String()
}

func factsHTML(facts []copyFact) string {
	var b strings.Builder
	b.WriteString("<ul>")
	for _, f := range facts {
		b.WriteString(textHTML("li", f.label+": "+f.text))
	}
	b.WriteString("</ul>")
	return b.String()
}

// aboutMeta is /about: who runs the site, how a sale works, fees and checks.
func (s *SEOService) aboutMeta(ctx context.Context) (pageMeta, error) {
	v := &legalValues{ctx: ctx, db: s.pool}
	fee, err := v.successFee()
	if err != nil {
		return pageMeta{}, err
	}
	payer, err := v.escrowFeePayer()
	if err != nil {
		return pageMeta{}, err
	}
	cost := "Browsing and listing are free. When a sale closes, the seller pays a success fee, normally " + fee +
		" of the sale price. The Escrow.com fee is paid by " + payer + "."
	return pageMeta{
		Status: http.StatusOK, Title: "About Product Exit", Description: clip(aboutIntro, 200), Path: "/about",
		JSONLD: []any{withContext(s.organizationLD())},
		BodyHTML: textHTML("h1", "About Product Exit") + textHTML("p", aboutIntro) + sectionsHTML(aboutSections...) +
			sectionsHTML(copySection{"What it costs", cost}) + "<p>" + linkHTML("/legal/fees", "All fees") + "</p>" +
			sectionsHTML(copySection{"What we check", aboutChecksIntro}) + factsHTML(aboutChecks) + sectionsHTML(aboutLimits) +
			"<h2>Contact</h2><p>" + linkHTML("mailto:support@productexit.com", "support@productexit.com") + "</p>",
	}, nil
}

// pricingBody is the plan comparison (comparison in pricing-page.tsx) with
// today's limits, and the prices that can be bought now.
func (s *SEOService) pricingBody(ctx context.Context) (string, error) {
	settings, err := NewSettingsService(s.pool).Public(ctx)
	if err != nil {
		return "", err
	}
	v := &legalValues{ctx: ctx, db: s.pool}
	plans, err := v.sellable(isProOffer)
	if err != nil {
		return "", err
	}
	free, pro := "As they are published", "As they are published"
	if settings.EarlyAccessHours > 0 {
		hours := strconv.Itoa(settings.EarlyAccessHours) + " hours"
		free, pro = "After "+hours, hours+" early"
	}
	var b strings.Builder
	b.WriteString("<table><thead><tr><th>Feature</th><th>Free</th><th>Pro</th></tr></thead><tbody>")
	for _, row := range [][3]string{
		{"New listings", free, pro},
		{"Saved searches", strconv.Itoa(settings.FreeSavedSearchLimit), "Unlimited"},
		{"Search alerts", "Daily or weekly", "Instant, daily or weekly"},
		{"Watchlist", strconv.Itoa(settings.FreeWatchlistLimit) + " listings", "Unlimited"},
		{"Metrics history", "Last 12 months", "Full history"},
		{"CSV export of metrics", "Not included", "Included"},
		{"“Pro buyer” badge for sellers to see", "Not included", "Included"},
	} {
		b.WriteString("<tr>" + textHTML("th", row[0]) + textHTML("td", row[1]) + textHTML("td", row[2]) + "</tr>")
	}
	b.WriteString("</tbody></table><h2>Get Pro</h2>")
	if len(plans) == 0 {
		b.WriteString(textHTML("p", noProText))
	} else {
		slices.SortStableFunc(plans, func(a, b models.BillingProduct) int { return intervalRank(a.Interval) - intervalRank(b.Interval) })
		b.WriteString("<ul>")
		for _, p := range plans {
			b.WriteString(textHTML("li", p.Name+": "+formatPrice(p.AmountCents, p.Currency)+" "+priceTerms(p)))
		}
		b.WriteString("</ul>")
	}
	b.WriteString(textHTML("h2", "Selling") + textHTML("p", sellingCost(bpsPercent(settings.SuccessFeeBps))) +
		"<p>" + linkHTML("/legal/fees", "All fees") + "</p>")
	return b.String(), nil
}

func sellingCost(fee string) string {
	return "Listing is free. When a sale closes, the seller pays a success fee, normally " + fee + " of the sale price."
}

func valuationBody() string {
	return sectionsHTML(copySection{"How this works", valuationMethod}) + textHTML("h2", "What moves the multiple") + factsHTML(valuationFactors) +
		sectionsHTML(copySection{"A worked example", valuationExample}) + textHTML("p", valuationCaveat)
}

// soldBody explains the figures, then gives the medians there are and the sales.
func (s *SEOService) soldBody(ctx context.Context) (string, error) {
	stats, err := s.sold.Aggregates(ctx)
	if err != nil {
		return "", err
	}
	stats = slices.DeleteFunc(stats, func(c models.SoldCategoryStats) bool { return c.SampleSize == 0 })
	links, err := s.soldLinks(ctx)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	if len(stats) > 0 {
		b.WriteString("<h2>Category medians</h2><ul>")
		for _, c := range stats {
			line := c.Label + ": " + countText(int64(c.SampleSize), "sale")
			if c.MedianMultipleX100 != nil {
				line += ", median " + strconv.FormatFloat(float64(*c.MedianMultipleX100)/100, 'f', 2, 64) + "x annual revenue"
			}
			if c.MedianDaysToSell != nil {
				line += ", median " + countText(int64(*c.MedianDaysToSell), "day") + " to sell"
			}
			b.WriteString(textHTML("li", line))
		}
		b.WriteString("</ul>")
	}
	if links != "" {
		b.WriteString("<h2>Sales</h2>" + links)
	} else {
		b.WriteString(textHTML("p", "No sales are public yet."))
	}
	b.WriteString("<h2>How to read these figures</h2>" + factsHTML(soldReading))
	b.WriteString("<p>" + linkHTML("/valuation", "Estimate what your business is worth") + "</p>")
	return b.String(), nil
}

// organizationLD describes Product Exit itself, for the homepage and /about.
func (s *SEOService) organizationLD() map[string]any {
	origin := s.opts.Origin
	return map[string]any{
		"@type": "Organization", "@id": origin + "/#organization", "name": "Product Exit", "url": origin + "/",
		"logo": origin + "/icon-512.png", "description": defaultDescription, "email": "support@productexit.com",
		"sameAs":             socialAccounts,
		"parentOrganization": map[string]any{"@type": "Organization", "name": companyLegalName},
	}
}

func (s *SEOService) websiteLD() map[string]any {
	origin := s.opts.Origin
	return map[string]any{
		"@type": "WebSite", "@id": origin + "/#website", "name": "Product Exit", "alternateName": "productexit.com", "url": origin + "/",
		"publisher": map[string]any{"@id": origin + "/#organization"},
	}
}

func withContext(ld map[string]any) map[string]any {
	ld["@context"] = "https://schema.org"
	return ld
}
