package service

import (
	"context"
	"html"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"

	"github.com/productexit/productexit/server/internal/guides"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

// This file writes the HTML a crawler reads without running the app: the
// page's own text and plain links to the pages below it, so listings, guides
// and sales are found from the first response. It goes inside #root as ordinary
// markup, because some text extractors drop <noscript>. React clears #root when
// it renders the app, and pageTextStyle hides the text until then. Like the rest
// of the head, it shows only what an anonymous visitor may see.

// guideHTML renders our own guides (with tables, as the app does). Raw HTML in
// a guide is dropped, not passed through.
var guideHTML = goldmark.New(goldmark.WithExtensions(extension.GFM))

func textHTML(tag, text string) string {
	return "<" + tag + ">" + html.EscapeString(text) + "</" + tag + ">"
}

func linkHTML(path, text string) string {
	return `<a href="` + html.EscapeString(path) + `">` + html.EscapeString(text) + `</a>`
}

func paragraphsHTML(paras []string) string {
	var b strings.Builder
	for _, p := range paras {
		b.WriteString(textHTML("p", p))
	}
	return b.String()
}

// indexableListings are the listings matching f that a visitor with no account
// sees, newest first, and how many there are. Search masks NDA-hidden names and
// figures and leaves out early access, as it does for the marketplace. Listings
// kept out of search engines (search_hidden_listings) are left out here.
func (s *SEOService) indexableListings(ctx context.Context, f repos.ListingFilter) ([]models.ListingSummary, int, error) {
	f.Limit = MaxListingPageSize
	page, err := s.listings.Search(ctx, f, nil)
	if err != nil {
		return nil, 0, err
	}
	hidden, err := repos.SearchHiddenListings(ctx, s.pool)
	if err != nil {
		return nil, 0, err
	}
	found := len(page.Listings)
	list := slices.DeleteFunc(page.Listings, func(l models.ListingSummary) bool { return hidden[l.ID] })
	return list, page.Total - (found - len(list)), nil
}

// listingLinks lists the indexable listings with links. An empty category means
// all of them. It is "" when there are none.
func (s *SEOService) listingLinks(ctx context.Context, category string) (string, error) {
	f := repos.ListingFilter{}
	if category != "" {
		f.Categories = []string{category}
	}
	list, _, err := s.indexableListings(ctx, f)
	if err != nil || len(list) == 0 {
		return "", err
	}
	var b strings.Builder
	b.WriteString("<h2>Listings</h2><ul>")
	for _, l := range list {
		b.WriteString("<li>" + linkHTML(l.Path, l.Name))
		if l.Tagline != "" {
			b.WriteString(": " + html.EscapeString(l.Tagline))
		}
		b.WriteString(" (" + html.EscapeString(moneyText(l.PriceNow(), l.Currency)) + ")</li>")
	}
	b.WriteString("</ul>")
	return b.String(), nil
}

func (s *SEOService) homeMeta(ctx context.Context) (pageMeta, error) {
	links, err := s.listingLinks(ctx, "")
	if err != nil {
		return pageMeta{}, err
	}
	var b strings.Builder
	b.WriteString(textHTML("h1", "Buy and sell software and YouTube channels") + textHTML("p", defaultDescription) + links)
	b.WriteString("<h2>Categories</h2><ul>")
	for _, c := range models.Categories {
		b.WriteString("<li>" + linkHTML("/c/"+c, models.CategoryLabel(c)) + "</li>")
	}
	b.WriteString("</ul><h2>More</h2><ul>")
	for _, l := range [][2]string{
		{"/listings", "All listings"}, {salePagesRoot, "Software businesses for sale"}, {"/sold", "Recently sold"}, {"/guides", "Guides"}, {"/valuation", "Valuation calculator"},
		{"/pricing", "Pricing"}, {"/legal/fees", "Fees"}, {"/newsletter", "Weekly digest"}, {"/help", "Help"}, {"/about", "About"},
	} {
		b.WriteString("<li>" + linkHTML(l[0], l[1]) + "</li>")
	}
	b.WriteString("</ul>")
	return pageMeta{
		Status: http.StatusOK, Title: "Product Exit: buy and sell software and YouTube channels", Description: defaultDescription, Path: "/",
		JSONLD:   []any{map[string]any{"@context": "https://schema.org", "@graph": []any{s.organizationLD(), s.websiteLD()}}},
		BodyHTML: b.String(),
	}, nil
}

// browseMeta is the marketplace itself (/listings). Filters and page numbers are
// in the query, so every view of it shares this canonical address.
func (s *SEOService) browseMeta(ctx context.Context) (pageMeta, error) {
	links, err := s.listingLinks(ctx, "")
	if err != nil {
		return pageMeta{}, err
	}
	desc := "Browse web apps, mobile apps, browser extensions, APIs, companies and YouTube channels for sale on Product Exit. No account needed."
	return pageMeta{
		Status: http.StatusOK, Title: "Software and YouTube channels for sale · Product Exit", Description: desc, Path: "/listings",
		BodyHTML: textHTML("h1", "Software and YouTube channels for sale") + textHTML("p", desc) + links,
	}, nil
}

// listingBody is a listing's text, from the already masked anonymous view.
func listingBody(d models.ListingDetail, desc string) string {
	return textHTML("h1", d.Name) + textHTML("p", desc) + paragraphsHTML(IntroParagraphs(d.Description)) + listingFacts(d) +
		"<p>" + linkHTML("/c/"+d.Category, "More in "+models.CategoryLabel(d.Category)) + "</p>"
}

// listingFacts is what the listing page shows as badges and figures, written out
// for crawlers. d is the masked view, so a section the NDA hides is empty here
// and its line is left out. A figure says who stands behind it, as on the page.
func listingFacts(d models.ListingDetail) string {
	const selfReported = " (self-reported)"
	channel := d.AssetType == models.AssetSocialChannel
	var b strings.Builder
	fact := func(label, value string) {
		if value != "" {
			b.WriteString(textHTML("li", label+": "+value))
		}
	}
	b.WriteString("<h2>Details</h2><ul>")
	fact("Type", assetTypeText(d.AssetType))
	fact("Category", models.CategoryLabel(d.Category))
	if channel {
		if c := d.Channel; c != nil {
			fact("Niche", c.Niche)
			if c.Subscribers != nil {
				fact("Subscribers", groupThousands(*c.Subscribers)+selfReported)
			}
		}
	} else {
		fact("Stage", stageText(d.Stage))
		fact("Billing", billingText(d.BillingModel))
		if d.Stage == models.StagePostRevenue {
			if m := shownMRR(d); m != nil {
				source := selfReported
				if connectorRevenueSource(d.Metrics.RevenueSource) && slices.ContainsFunc(d.Verifications, func(v models.Verification) bool {
					return v.Kind == models.VerificationRevenue && v.Status == "passed"
				}) {
					source = " (verified)"
				}
				fact("MRR", moneyText(*m, d.Currency)+source)
			}
		} else {
			for _, t := range d.Traction {
				fact(t.Label, groupThousands(t.Value)+selfReported)
			}
		}
	}
	switch {
	case d.Auction == nil:
		fact("Asking price", moneyText(d.AskingPriceCents, d.Currency))
	case d.Auction.CurrentBidCents != nil:
		fact("Current bid", moneyText(*d.Auction.CurrentBidCents, d.Currency))
	default:
		fact("Starting bid", moneyText(d.Auction.StartingBidCents, d.Currency))
	}
	switch d.Status {
	case models.ListingPublished:
		fact("Status", "For sale")
	case models.ListingUnderOffer:
		fact("Status", "Under offer")
	case models.ListingEnded:
		fact("Status", "Auction ended")
	}
	fact("Listed", d.PublishedAt.UTC().Format("January 2, 2006"))
	if d.AgeMonths > 0 {
		fact("Age", countText(int64(d.AgeMonths), "month"))
	}
	fact("Tech stack", strings.Join(d.TechStack, ", "))
	b.WriteString("</ul>")
	if len(d.Inclusions) > 0 {
		b.WriteString(textHTML("h2", "What's included") + "<ul>")
		for _, item := range d.Inclusions {
			b.WriteString(textHTML("li", item))
		}
		b.WriteString("</ul>")
	}
	return b.String()
}

// assetTypeText names a listing's type as the page's badge does
// (assetTypeLabel in clients/web features/marketplace/labels.ts).
func assetTypeText(assetType string) string {
	switch assetType {
	case models.AssetWebApp:
		return "Web app"
	case models.AssetMobileApp:
		return "Mobile app"
	case models.AssetBrowserExtension:
		return "Browser extension"
	case models.AssetAPI:
		return "API"
	case models.AssetCompany:
		return "Company"
	case models.AssetSocialChannel:
		return "YouTube channel"
	case models.AssetOther:
		return "Other software"
	}
	return ""
}

func billingText(model string) string {
	switch model {
	case models.BillingSubscription:
		return "Subscription"
	case models.BillingUsageBased:
		return "Usage-based"
	case models.BillingSeatBased:
		return "Seat-based"
	case models.BillingOneTime:
		return "One-time purchase"
	case models.BillingNone:
		return "None (free)"
	}
	return ""
}

func (s *SEOService) soldLinks(ctx context.Context) (string, error) {
	sales, err := s.sold.Sales(ctx, "") // public sales only, named only when the seller chose to
	if err != nil || len(sales) == 0 {
		return "", err
	}
	var b strings.Builder
	b.WriteString("<ul>")
	for _, sale := range sales {
		name := sale.CategoryLabel + " " + models.AssetNounOr(sale.AssetType, "software business")
		if sale.Name != nil {
			name = *sale.Name
		}
		b.WriteString("<li>" + linkHTML("/sold/"+sale.ID.String(), name) + "</li>")
	}
	b.WriteString("</ul>")
	return b.String(), nil
}

func guideLinks(list []guides.Guide) string {
	if len(list) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("<ul>")
	for _, g := range list {
		b.WriteString("<li>" + linkHTML("/guides/"+g.Slug, g.Title) + ": " + html.EscapeString(g.Description) + "</li>")
	}
	b.WriteString("</ul>")
	return b.String()
}

func guideBody(g guides.Guide) (string, error) {
	var b strings.Builder
	b.WriteString(textHTML("h1", g.Title) + textHTML("p", g.Description))
	if err := guideHTML.Convert([]byte(g.Body), &b); err != nil {
		return "", err
	}
	return b.String(), nil
}

// legalBody is a legal document as its page shows it, placeholders filled in.
// The text starts with its own heading.
func legalBody(d models.LegalDocument) (string, error) {
	var b strings.Builder
	if err := guideHTML.Convert([]byte(d.Body), &b); err != nil {
		return "", err
	}
	b.WriteString(textHTML("p", "Version "+strconv.Itoa(d.Version)+", effective "+d.EffectiveAt.UTC().Format("January 2, 2006")))
	return b.String(), nil
}
