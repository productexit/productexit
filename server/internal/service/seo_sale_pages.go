package service

import (
	"context"
	"html"
	"net/http"
	"slices"
	"strings"

	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

// This file renders the "for sale" pages: lists that answer a question buyers
// ask a search engine or an assistant. The app shows the same words and listings
// (clients/web/src/features/marketplace/sale-pages.ts, compared by
// TestSalePagesMatchTheApp). Add a page only when there is stock for it.

const salePagesRoot = "/software-businesses-for-sale"

type saleQuestion struct{ question, answer string }

type salePage struct {
	path      string
	heading   string
	intro     string
	filter    repos.ListingFilter
	questions []saleQuestion // the page's own, before saleQuestions
}

// softwareTypes is every asset type but a channel.
var softwareTypes = slices.DeleteFunc(slices.Clone(models.AssetTypes), func(t string) bool { return t == models.AssetSocialChannel })

var salePages = []salePage{
	{
		path:    salePagesRoot,
		heading: "Software businesses for sale",
		intro:   "Web apps, mobile apps, browser extensions, APIs and whole software companies for sale on Product Exit. Every sale is paid through escrow.",
		filter:  repos.ListingFilter{AssetTypes: softwareTypes},
	},
	{
		path:    salePagesRoot + "/under-5000",
		heading: "Software businesses for sale under $5,000",
		intro:   "Small software products with a price below $5,000: apps, SaaS and tools you can take over and grow.",
		// The app filters in whole dollars, so this does too.
		filter: repos.ListingFilter{AssetTypes: softwareTypes, MaxPriceCents: 4_999_00, Currency: "USD"},
		questions: []saleQuestion{{
			"What can I buy for under $5,000?",
			"Expect small or pre-revenue products. You are mostly paying for finished code, a design and a head start, not for an income.",
		}},
	},
	{
		path:    salePagesRoot + "/mobile-apps",
		heading: "Mobile apps for sale",
		intro:   "iOS and Android apps for sale on Product Exit, with their price, stage and tech stack.",
		filter:  repos.ListingFilter{AssetTypes: []string{models.AssetMobileApp}},
	},
}

// saleQuestions are answered on every "for sale" page.
var saleQuestions = []saleQuestion{
	{
		"What do I get when I buy?",
		"What the listing says is included, such as the code, hosting, domain, accounts and brand files. Each item goes on a handover checklist that you confirm as it arrives.",
	},
	{
		"How is my payment protected?",
		"Escrow.com holds your money during the handover. It pays the seller when you accept, or when the inspection period ends without a problem being raised there.",
	},
	{
		"Are the revenue figures verified?",
		"Some are. Sellers can connect a payment provider such as Stripe, so the figure comes from the source. Each listing says whether its revenue is verified or self-reported. Pre-revenue listings have none to check.",
	},
	{
		"What does it cost to buy?",
		"Browsing and making offers are free. The seller normally pays the success fee to Product Exit. Who pays the Escrow.com fee is shown before you pay.",
	},
}

func salePageFor(path string) (salePage, bool) {
	i := slices.IndexFunc(salePages, func(p salePage) bool { return p.path == path })
	if i < 0 {
		return salePage{}, false
	}
	return salePages[i], true
}

// saleListMeta renders one "for sale" page. With nothing to list it still opens,
// but is noindex and left out of the sitemap.
func (s *SEOService) saleListMeta(ctx context.Context, p salePage) (pageMeta, error) {
	list, total, err := s.indexableListings(ctx, p.filter)
	if err != nil {
		return pageMeta{}, err
	}
	var b strings.Builder
	b.WriteString(textHTML("h1", p.heading) + textHTML("p", p.intro))
	desc := p.intro
	m := pageMeta{Status: http.StatusOK, Title: p.heading + " · Product Exit", Path: p.path, NoIndex: total == 0}
	if total > 0 {
		newest := slices.MaxFunc(list, func(a, b models.ListingSummary) int { return a.PublishedAt.Compare(b.PublishedAt) })
		stock := countText(int64(total), "listing") + " for sale now. Newest listed " + newest.PublishedAt.UTC().Format("January 2, 2006") + "."
		desc = countText(int64(total), "listing") + " for sale now. " + p.intro
		b.WriteString(textHTML("p", stock) + saleTable(list))
		m.JSONLD = []any{saleListLD(p, list, s.opts.Origin)}
	}
	m.Description = clip(desc, 200)
	b.WriteString("<h2>Questions buyers ask</h2>")
	for _, q := range slices.Concat(p.questions, saleQuestions) {
		b.WriteString(textHTML("h3", q.question) + textHTML("p", q.answer))
	}
	b.WriteString("<h2>More for sale</h2><ul>")
	for _, other := range salePages {
		if other.path != p.path {
			b.WriteString("<li>" + linkHTML(other.path, other.heading) + "</li>")
		}
	}
	b.WriteString("<li>" + linkHTML("/listings", "Search and filter every listing") + "</li></ul>")
	m.BodyHTML = b.String()
	return m, nil
}

// saleTable lists masked summaries: what the NDA hides is already gone from them.
func saleTable(list []models.ListingSummary) string {
	var b strings.Builder
	b.WriteString("<table><thead><tr>")
	for _, h := range []string{"Listing", "Type", "Category", "Price", "Stage", "Revenue", "Tech stack"} {
		b.WriteString(textHTML("th", h))
	}
	b.WriteString("</tr></thead><tbody>")
	for _, l := range list {
		name := linkHTML(l.Path, l.Name)
		if l.Tagline != "" {
			name += ": " + html.EscapeString(l.Tagline)
		}
		b.WriteString("<tr><td>" + name + "</td>")
		for _, cell := range []string{
			assetTypeText(l.AssetType), models.CategoryLabel(l.Category), salePriceText(l), stageText(l.Stage), saleRevenueText(l), strings.Join(l.TechStack, ", "),
		} {
			b.WriteString(textHTML("td", cell))
		}
		b.WriteString("</tr>")
	}
	b.WriteString("</tbody></table>")
	return b.String()
}

func salePriceText(l models.ListingSummary) string {
	price := moneyText(l.PriceNow(), l.Currency)
	switch {
	case l.Auction == nil:
		return price
	case l.Auction.CurrentBidCents != nil:
		return price + " (current bid)"
	}
	return price + " (starting bid)"
}

// saleRevenueText gives a figure without saying who stands behind it: a summary
// doesn't know its source, and the listing page says.
func saleRevenueText(l models.ListingSummary) string {
	switch {
	case l.Stage == models.StagePreRevenue:
		return "None yet"
	case l.MRRCents != nil && *l.MRRCents > 0:
		return moneyText(*l.MRRCents, l.Currency) + " MRR"
	}
	return "See listing"
}

func saleListLD(p salePage, list []models.ListingSummary, origin string) map[string]any {
	items := make([]any, 0, len(list))
	for i, l := range list {
		items = append(items, map[string]any{"@type": "ListItem", "position": i + 1, "name": l.Name, "url": origin + l.Path})
	}
	return map[string]any{
		"@context": "https://schema.org", "@type": "ItemList", "name": p.heading, "url": origin + p.path, "itemListElement": items,
	}
}
