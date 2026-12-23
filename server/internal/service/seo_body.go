package service

import (
	"context"
	"html"
	"net/http"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"

	"github.com/productexit/productexit/server/internal/guides"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

// This file writes the HTML a crawler reads without running the app: the
// page's own text and plain links to the pages below it, so listings, guides
// and sales are found from the first response. It goes in the page's
// <noscript>, so people with JavaScript never see it. Like the rest of the
// head, it shows only what an anonymous visitor may see.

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

// listingLinks lists the public listings a visitor with no account sees, newest
// first. An empty category means all of them. Search masks NDA-hidden names and
// leaves out early access, as it does for the marketplace.
func (s *SEOService) listingLinks(ctx context.Context, category string) (string, error) {
	f := repos.ListingFilter{Limit: MaxListingPageSize}
	if category != "" {
		f.Categories = []string{category}
	}
	page, err := s.listings.Search(ctx, f, nil)
	if err != nil || len(page.Listings) == 0 {
		return "", err
	}
	var b strings.Builder
	b.WriteString("<h2>Listings</h2><ul>")
	for _, l := range page.Listings {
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
		{"/listings", "All listings"}, {"/sold", "Recently sold"}, {"/guides", "Guides"}, {"/valuation", "Valuation calculator"},
		{"/pricing", "Buyer plans"}, {"/newsletter", "Weekly digest"}, {"/help", "Help"},
	} {
		b.WriteString("<li>" + linkHTML(l[0], l[1]) + "</li>")
	}
	b.WriteString("</ul>")
	return pageMeta{
		Status: http.StatusOK, Title: "Product Exit: buy and sell software and YouTube channels", Description: defaultDescription, Path: "/",
		Noscript: b.String(),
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
		Noscript: textHTML("h1", "Software and YouTube channels for sale") + textHTML("p", desc) + links,
	}, nil
}

// listingBody is a listing's text, from the already masked anonymous view.
func listingBody(d models.ListingDetail, desc string) string {
	return textHTML("h1", d.Name) + textHTML("p", desc) + paragraphsHTML(IntroParagraphs(d.Description)) +
		"<p>" + linkHTML("/c/"+d.Category, "More in "+models.CategoryLabel(d.Category)) + "</p>"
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
