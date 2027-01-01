package service

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/guides"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/storage"
)

// SEOOptions configures the SEO renderer.
type SEOOptions struct {
	// Origin is the public site address (no trailing slash): canonical URLs and the sitemap.
	Origin string
	// ShellURL is where the SPA's index.html can be fetched. The API injects meta tags into it.
	ShellURL string
	// Images caches Open Graph cards and reads logos. Nil uses MediaDir on local disk.
	Images *storage.Images
	// MediaDir is the local directory for Open Graph cards when Images is nil.
	MediaDir string
}

// SEOService renders the meta-only HTML shell for public routes, the sitemap,
// robots.txt and Open Graph images. Everything it shows about a listing comes
// from the anonymous visitor's view, so NDA-hidden sections never leak.
type SEOService struct {
	pool       *pgxpool.Pool
	listings   *ListingService
	profiles   *ProfileService
	categories *CategoryService
	sold       *SoldService
	guides     *GuideService
	images     *storage.Images
	opts       SEOOptions
	client     *http.Client

	mu      sync.Mutex
	shell   string
	shellAt time.Time
	// shellFailedAt is the last failed fetch; see shellRetry.
	shellFailedAt time.Time
	fetchHook     func(ctx context.Context) (string, error) // tests
}

// NewSEOService creates an SEOService.
func NewSEOService(pool *pgxpool.Pool, listings *ListingService, profiles *ProfileService, categories *CategoryService,
	sold *SoldService, guides *GuideService, opts SEOOptions) *SEOService {
	opts.Origin = strings.TrimRight(opts.Origin, "/")
	images := opts.Images
	if images == nil {
		images = storage.NewImages(opts.MediaDir, nil)
	}
	return &SEOService{
		pool: pool, listings: listings, profiles: profiles, categories: categories, sold: sold, guides: guides,
		images: images, opts: opts,
		client: &http.Client{Timeout: 3 * time.Second},
	}
}

// SEOPage is a rendered page: an HTML body, or a redirect.
type SEOPage struct {
	Status   int
	Location string // set with a 301
	HTML     string
	// ListingID is set when the page is a live listing, so an AI agent's
	// fetch can be counted as a view.
	ListingID *uuid.UUID
}

const shellTTL = time.Minute

// shellRetry is how long a failed fetch is remembered. Fetches are serialised,
// so without it every page would wait out the timeout in turn while the web
// server is down.
const shellRetry = 5 * time.Second

// ErrShellUnavailable means the SPA shell could not be fetched; the web
// server falls back to serving its own index.html.
var ErrShellUnavailable = apierr.Unavailable("The page shell is not available.")

func (s *SEOService) getShell(ctx context.Context) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.shell != "" && time.Since(s.shellAt) < shellTTL {
		return s.shell, nil
	}
	if time.Since(s.shellFailedAt) < shellRetry {
		return s.staleShell()
	}
	fetch := s.fetchShell
	if s.fetchHook != nil {
		fetch = s.fetchHook
	}
	body, err := fetch(ctx)
	if err != nil || !strings.Contains(body, "</head>") {
		if ctx.Err() == nil { // the visitor leaving says nothing about the web server
			s.shellFailedAt = time.Now()
		}
		return s.staleShell()
	}
	s.shell, s.shellAt, s.shellFailedAt = body, time.Now(), time.Time{}
	return body, nil
}

// staleShell is the last shell fetched, which beats nothing. s.mu is held.
func (s *SEOService) staleShell() (string, error) {
	if s.shell != "" {
		return s.shell, nil
	}
	return "", ErrShellUnavailable
}

func (s *SEOService) fetchShell(ctx context.Context) (string, error) {
	if s.opts.ShellURL == "" {
		return "", errors.New("no shell URL")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.opts.ShellURL, nil)
	if err != nil {
		return "", err
	}
	res, err := s.client.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("shell: status %d", res.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, 2<<20))
	return string(b), err
}

// pageMeta is what a page puts in its head.
type pageMeta struct {
	Status      int
	Title       string
	Description string
	Path        string // canonical path
	Image       string // absolute URL
	NoIndex     bool
	JSONLD      []any
	BodyHTML    string // the page's text and links as HTML, for crawlers that don't run scripts (seo_body.go)
	ListingID   *uuid.UUID
}

// defaultOGImagePath is the link-preview image for pages with no image of their
// own (a static file in clients/web/public).
const defaultOGImagePath = "/og-default.png"

const defaultDescription = "Buy and sell software and YouTube channels on Product Exit, with escrow on every deal and a guided handover."

// Render builds the page for a public path. A path with the wrong slug, or
// the old /listings/<uuid> form, answers a 301 to the canonical address.
func (s *SEOService) Render(ctx context.Context, rawPath string) (SEOPage, error) {
	return s.RenderWithQuery(ctx, rawPath, "")
}

// maxCarriedQuery bounds the page query a redirect carries.
const maxCarriedQuery = 1024

// RenderWithQuery is Render for a page requested with a query string
// (nginx's X-Original-Query). The query is used only on a 301, so a renamed
// listing keeps its ?src= and utm_* tags: it is parsed and re-encoded (no raw
// bytes, no CR or LF), and dropped when longer than 1 KB or unparsable.
func (s *SEOService) RenderWithQuery(ctx context.Context, rawPath, originalQuery string) (SEOPage, error) {
	page, err := s.render(ctx, rawPath)
	if err == nil && page.Location != "" {
		if q := carriedQuery(originalQuery); q != "" {
			page.Location += "?" + q
		}
	}
	return page, err
}

// carriedQuery re-encodes a page query for a redirect, or returns "".
func carriedQuery(raw string) string {
	if raw == "" || len(raw) > maxCarriedQuery {
		return ""
	}
	values, err := url.ParseQuery(raw)
	if err != nil {
		return ""
	}
	return values.Encode()
}

func (s *SEOService) render(ctx context.Context, rawPath string) (SEOPage, error) {
	path := rawPath
	if i := strings.IndexAny(path, "?#"); i >= 0 {
		path = path[:i]
	}
	if !strings.HasPrefix(path, "/") || len(path) > 300 {
		return SEOPage{}, apierr.BadRequest("path must be an absolute path.")
	}
	path = strings.TrimRight(path, "/")
	if path == "" {
		path = "/"
	}

	m, redirect, err := s.metaFor(ctx, path)
	if err != nil {
		return SEOPage{}, err
	}
	if redirect != "" {
		return SEOPage{Status: http.StatusMovedPermanently, Location: s.opts.Origin + redirect}, nil
	}
	shell, err := s.getShell(ctx)
	if err != nil {
		return SEOPage{}, err
	}
	return SEOPage{Status: m.Status, HTML: s.inject(shell, m), ListingID: m.ListingID}, nil
}

func (s *SEOService) metaFor(ctx context.Context, path string) (pageMeta, string, error) {
	if page, ok := fixedPages[path]; ok {
		m := fixedMeta(path, page)
		switch path {
		case "/help":
			m.BodyHTML += guideLinks(slices.DeleteFunc(slices.Clone(s.guides.List()), func(g guides.Guide) bool { return !slices.Contains(g.Tags, "help") }))
		case "/pricing":
			body, err := s.pricingBody(ctx)
			if err != nil {
				return pageMeta{}, "", err
			}
			m.BodyHTML += body
		case "/valuation":
			m.BodyHTML += valuationBody()
		}
		return m, "", nil
	}
	if page, ok := salePageFor(path); ok {
		m, err := s.saleListMeta(ctx, page)
		return m, "", err
	}
	switch {
	case path == "/":
		m, err := s.homeMeta(ctx)
		return m, "", err
	case path == "/about":
		m, err := s.aboutMeta(ctx)
		return m, "", err
	case path == "/listings":
		m, err := s.browseMeta(ctx)
		return m, "", err
	case strings.HasPrefix(path, "/listings/"):
		return s.listingMeta(ctx, strings.TrimPrefix(path, "/listings/"), path)
	case strings.HasPrefix(path, "/u/"):
		return s.profileMeta(ctx, strings.TrimPrefix(path, "/u/"))
	case strings.HasPrefix(path, "/c/"):
		return s.categoryMeta(ctx, strings.TrimPrefix(path, "/c/"))
	case strings.HasPrefix(path, "/legal/"):
		m, err := s.legalMeta(ctx, path)
		return m, "", err
	case path == "/sold":
		m := soldIndexMeta()
		body, err := s.soldBody(ctx)
		m.BodyHTML += body
		return m, "", err
	case strings.HasPrefix(path, "/sold/stories/"):
		return s.storyMeta(ctx, strings.TrimPrefix(path, "/sold/stories/"), path)
	case strings.HasPrefix(path, "/sold/"):
		return s.saleMeta(ctx, strings.TrimPrefix(path, "/sold/"), path)
	case path == "/guides":
		return guidesIndexMeta(s.guides.List()), "", nil
	case strings.HasPrefix(path, "/guides/"):
		return s.guideMeta(strings.TrimPrefix(path, "/guides/"), path)
	}
	return notFoundMeta(path), "", nil
}

// fixedPage is the copy for a public page that isn't about one record.
type fixedPage struct{ title, heading, desc string }

// fixedPages are announced in the static sitemap. The web server must send each
// path here (clients/web/nginx.conf).
var fixedPages = map[string]fixedPage{
	"/valuation": {
		title:   "What is my SaaS worth? Free valuation calculator",
		heading: "What is my SaaS worth?",
		desc:    "Estimate what your SaaS or software business could sell for from a few numbers. Free, with no sign-up.",
	},
	"/pricing": {
		title:   "Pricing: seller fees and buyer plans",
		heading: "Pricing",
		desc:    "Listing is free, and sellers pay a success fee only when a sale closes. Browsing and making offers are free, and Pro is for buyers who want to move first.",
	},
	"/newsletter": {
		title:   "The weekly digest of software businesses for sale",
		heading: "The weekly digest",
		desc:    "Every Monday: the best new software businesses for sale, what recently sold and at what multiple, and one guide.",
	},
	"/help": {
		title:   "Help for buyers and sellers",
		heading: "Help",
		desc:    "Answers for buyers and sellers on Product Exit: the deal room, escrow, disputes and how to contact support.",
	},
}

func fixedMeta(path string, p fixedPage) pageMeta {
	return pageMeta{
		Status: http.StatusOK, Title: p.title + " · Product Exit", Description: p.desc, Path: path,
		BodyHTML: "<h1>" + html.EscapeString(p.heading) + "</h1><p>" + html.EscapeString(p.desc) + "</p>",
	}
}

func notFoundMeta(path string) pageMeta {
	return pageMeta{Status: http.StatusNotFound, Title: "Page not found · Product Exit", Description: defaultDescription, Path: path, NoIndex: true}
}

func (s *SEOService) listingMeta(ctx context.Context, ref, path string) (pageMeta, string, error) {
	if strings.Contains(ref, "/") {
		return notFoundMeta(path), "", nil
	}
	id, err := s.listings.Resolve(ctx, ref)
	if err != nil {
		return notFoundMeta(path), "", nil
	}
	d, err := s.listings.Detail(ctx, id, nil) // the anonymous view: NDA masks apply
	if err != nil {
		var ae *apierr.Error
		if errors.As(err, &ae) && ae.Status == http.StatusNotFound {
			return notFoundMeta(path), "", nil
		}
		return pageMeta{}, "", err
	}
	if path != d.Path {
		return pageMeta{}, d.Path, nil
	}
	hidden, err := repos.SearchHiddenListings(ctx, s.pool)
	if err != nil {
		return pageMeta{}, "", err
	}
	m := listingPageMeta(d, s.opts.Origin)
	m.ListingID = &d.ID
	m.NoIndex = m.NoIndex || hidden[d.ID]
	return m, "", nil
}

func moneyText(cents int64, currency string) string { return formatMoneyIn(cents, currency) }

func listingPageMeta(d models.ListingDetail, origin string) pageMeta {
	category := models.CategoryLabel(d.Category)
	price := moneyText(d.AskingPriceCents, d.Currency)
	title := fmt.Sprintf("%s: %s %s for sale · %s · Product Exit", d.Name, category, models.AssetNounOr(d.AssetType, "software"), price)

	var parts []string
	if d.Tagline != "" {
		parts = append(parts, strings.TrimRight(d.Tagline, ".")+".")
	}
	if m := shownMRR(d); m != nil {
		parts = append(parts, "MRR "+moneyText(*m, d.Currency)+".")
	}
	if d.Channel != nil && d.Channel.Subscribers != nil {
		parts = append(parts, countText(*d.Channel.Subscribers, "subscriber")+".")
	}
	if d.AgeMonths > 0 {
		parts = append(parts, fmt.Sprintf("%d months old.", d.AgeMonths))
	}
	parts = append(parts, "Asking "+price+".")
	desc := clip(strings.Join(parts, " "), 200)

	image := origin + "/api/v1/og/listings/" + d.ID.String() + ".png"
	url := origin + d.Path
	availability := "https://schema.org/InStock"
	if d.Status == models.ListingUnderOffer {
		availability = "https://schema.org/LimitedAvailability"
	}
	product := map[string]any{
		"@context": "https://schema.org", "@type": "Product", "name": d.Name, "description": desc,
		"url": url, "image": image, "category": category,
		"offers": map[string]any{
			"@type": "Offer", "price": fmt.Sprintf("%d.%02d", d.AskingPriceCents/100, d.AskingPriceCents%100),
			"priceCurrency": d.Currency, "availability": availability, "url": url,
		},
	}
	crumbs := map[string]any{
		"@context": "https://schema.org", "@type": "BreadcrumbList",
		"itemListElement": []any{
			map[string]any{"@type": "ListItem", "position": 1, "name": "Marketplace", "item": origin + "/"},
			map[string]any{"@type": "ListItem", "position": 2, "name": category, "item": origin + "/c/" + d.Category},
			map[string]any{"@type": "ListItem", "position": 3, "name": d.Name, "item": url},
		},
	}
	return pageMeta{
		Status: http.StatusOK, Title: title, Description: desc, Path: d.Path, Image: image,
		NoIndex: d.Status == models.ListingEnded, JSONLD: []any{product, crumbs}, BodyHTML: listingBody(d, desc),
	}
}

func (s *SEOService) profileMeta(ctx context.Context, ref string) (pageMeta, string, error) {
	path := "/u/" + ref
	id, err := uuid.Parse(ref)
	if err != nil {
		return notFoundMeta(path), "", nil
	}
	p, err := s.profiles.Public(ctx, id)
	if err != nil {
		var ae *apierr.Error
		if errors.As(err, &ae) && ae.Status == http.StatusNotFound {
			return notFoundMeta(path), "", nil
		}
		return pageMeta{}, "", err
	}
	desc := p.Headline
	if desc == "" {
		desc = clip(p.About, 200)
	}
	if desc == "" {
		desc = p.DisplayName + " on Product Exit."
	}
	desc = clip(desc, 200)
	return pageMeta{
		Status: http.StatusOK, Title: p.DisplayName + " · Product Exit", Description: desc, Path: path,
		JSONLD:   profileLD(p, desc, s.opts.Origin+path, s.opts.Origin),
		BodyHTML: "<h1>" + html.EscapeString(p.DisplayName) + "</h1><p>" + html.EscapeString(desc) + "</p>",
	}, "", nil
}

// profileLD is the structured data for a public profile: a ProfilePage about
// a Person and, once the person has a visible review, an AggregateRating whose
// itemReviewed is that Person.
//
// schema.org gives Person no aggregateRating property, and Google shows review
// stars only for its listed types (Product, Organization, LocalBusiness...),
// not for people. Putting the rating on the ProfilePage would claim the page
// itself was rated, and on a listing's Product it would pass reviews of the
// seller off as reviews of the business. A standalone AggregateRating with
// itemReviewed is valid markup that says exactly what was rated: the person,
// by the counterparties of their completed deals. The figures are p.Track's,
// which count only published, unhidden reviews (visibleReviewSQL), and name no
// listing, so NDA masks are not involved.
func profileLD(p models.PublicProfile, desc, url, origin string) []any {
	personID := url + "#person"
	person := map[string]any{"@type": "Person", "@id": personID, "name": p.DisplayName, "url": url}
	if desc != "" {
		person["description"] = desc
	}
	if p.AvatarURL != "" {
		person["image"] = origin + p.AvatarURL
	}
	out := []any{map[string]any{
		"@context": "https://schema.org", "@type": "ProfilePage", "url": url,
		"dateCreated": p.MemberSince.UTC().Format("2006-01-02"), "mainEntity": person,
	}}
	if p.Track.RatingCount > 0 && p.Track.RatingAverage != nil {
		out = append(out, map[string]any{
			"@context": "https://schema.org", "@type": "AggregateRating",
			"itemReviewed": map[string]any{"@type": "Person", "@id": personID, "name": p.DisplayName},
			"ratingValue":  fmt.Sprintf("%.1f", *p.Track.RatingAverage),
			"ratingCount":  p.Track.RatingCount,
			"bestRating":   5, "worstRating": 1,
		})
	}
	return out
}

func (s *SEOService) categoryMeta(ctx context.Context, slug string) (pageMeta, string, error) {
	path := "/c/" + slug
	page, err := s.categories.Get(ctx, slug)
	if err != nil {
		var ae *apierr.Error
		if errors.As(err, &ae) && ae.Status == http.StatusNotFound {
			return notFoundMeta(path), "", nil
		}
		return pageMeta{}, "", err
	}
	title := page.Label + " software and SaaS businesses for sale · Product Exit"
	// The description is the intro's first paragraph, or a plain line if an intro was never written.
	paras := IntroParagraphs(page.Intro)
	desc := "Buy and sell " + strings.ToLower(page.Label) + " software and SaaS businesses on Product Exit, with escrow and a guided handover."
	if len(paras) > 0 {
		desc = clip(paras[0], 200)
	}
	var body strings.Builder
	body.WriteString("<h1>" + html.EscapeString(page.Label) + " software and SaaS businesses for sale</h1>")
	body.WriteString(paragraphsHTML(paras))
	links, err := s.listingLinks(ctx, slug)
	if err != nil {
		return pageMeta{}, "", err
	}
	body.WriteString(links)
	// With nothing for sale the page still opens, but search engines skip it
	// until it has a listing (the sitemap leaves it out too).
	return pageMeta{
		Status: http.StatusOK, Title: title, Description: desc, Path: path,
		NoIndex: links == "", BodyHTML: body.String(),
	}, "", nil
}

func soldIndexMeta() pageMeta {
	title := "Recently sold software and SaaS businesses · Product Exit"
	desc := "What software businesses sold for on Product Exit: multiples of annual revenue, time to sell and category medians."
	return pageMeta{
		Status: http.StatusOK, Title: title, Description: desc, Path: "/sold",
		BodyHTML: "<h1>Recently sold software and SaaS businesses</h1><p>" + html.EscapeString(desc) + "</p>",
	}
}

// saleMeta is the page for one completed sale. A hidden sale is noindex.
func (s *SEOService) saleMeta(ctx context.Context, ref, path string) (pageMeta, string, error) {
	id, err := uuid.Parse(ref)
	if err != nil {
		return notFoundMeta(path), "", nil
	}
	sale, err := s.sold.Sale(ctx, id)
	if err != nil {
		var ae *apierr.Error
		if errors.As(err, &ae) && ae.Status == http.StatusNotFound {
			return notFoundMeta(path), "", nil
		}
		return pageMeta{}, "", err
	}
	category := models.CategoryLabel(sale.Category)
	subject := category + " " + models.AssetNounOr(sale.AssetType, "software business")
	if sale.Name != nil {
		subject = *sale.Name
	}
	priceText := "Sold in the " + sale.PriceBand + " range"
	if sale.PriceCents != nil {
		priceText = "Sold for " + moneyText(*sale.PriceCents, sale.Currency)
	}
	parts := []string{priceText + "."}
	if sale.MultipleX100 != nil {
		parts = append(parts, fmt.Sprintf("%.2fx annual revenue.", float64(*sale.MultipleX100)/100))
	}
	if sale.DaysToSell != nil {
		parts = append(parts, fmt.Sprintf("Sold in %d days.", *sale.DaysToSell))
	}
	desc := clip(strings.Join(parts, " "), 200)
	title := fmt.Sprintf("%s sold · %s · Product Exit", subject, category)
	return pageMeta{
		Status: http.StatusOK, Title: title, Description: desc, Path: path,
		JSONLD: []any{map[string]any{
			"@context": "https://schema.org", "@type": "BreadcrumbList",
			"itemListElement": []any{
				map[string]any{"@type": "ListItem", "position": 1, "name": "Recently sold", "item": s.opts.Origin + "/sold"},
				map[string]any{"@type": "ListItem", "position": 2, "name": subject, "item": s.opts.Origin + path},
			},
		}},
		BodyHTML: "<h1>" + html.EscapeString(title) + "</h1><p>" + html.EscapeString(desc) + "</p>",
	}, "", nil
}

// storyMeta is a published success story. Unpublished or withdrawn stories are not found.
func (s *SEOService) storyMeta(ctx context.Context, ref, path string) (pageMeta, string, error) {
	id, err := uuid.Parse(ref)
	if err != nil {
		return notFoundMeta(path), "", nil
	}
	cs, err := s.sold.CaseStudy(ctx, id)
	if err != nil {
		var ae *apierr.Error
		if errors.As(err, &ae) && ae.Status == http.StatusNotFound {
			return notFoundMeta(path), "", nil
		}
		return pageMeta{}, "", err
	}
	desc := cs.Summary
	if desc == "" {
		desc = cs.Headline
	}
	desc = clip(desc, 200)
	url := s.opts.Origin + path
	return pageMeta{
		Status: http.StatusOK, Title: cs.Headline + " · Product Exit", Description: desc, Path: path,
		JSONLD:   []any{articleLD(cs.Headline, desc, cs.PublishedAt, "Product Exit", url, nil)},
		BodyHTML: "<h1>" + html.EscapeString(cs.Headline) + "</h1><p>" + html.EscapeString(desc) + "</p>",
	}, "", nil
}

func guidesIndexMeta(list []guides.Guide) pageMeta {
	title := "Guides to buying and selling software and SaaS · Product Exit"
	desc := "Practical guides on valuing, preparing, structuring and handing over a software business."
	return pageMeta{
		Status: http.StatusOK, Title: title, Description: desc, Path: "/guides",
		BodyHTML: "<h1>Guides to buying and selling software and SaaS</h1><p>" + html.EscapeString(desc) + "</p>" + guideLinks(list),
	}
}

func (s *SEOService) guideMeta(slug, path string) (pageMeta, string, error) {
	g, err := s.guides.Get(slug)
	if err != nil {
		var ae *apierr.Error
		if errors.As(err, &ae) && ae.Status == http.StatusNotFound {
			return notFoundMeta(path), "", nil
		}
		return pageMeta{}, "", err
	}
	desc := clip(g.Description, 200)
	d := g.Date
	url := s.opts.Origin + path
	body, err := guideBody(g)
	if err != nil {
		return pageMeta{}, "", err
	}
	return pageMeta{
		Status: http.StatusOK, Title: g.Title + " · Product Exit", Description: desc, Path: path,
		JSONLD:   []any{articleLD(g.Title, desc, &d, g.Author, url, g.Tags)},
		BodyHTML: body,
	}, "", nil
}

// articleLD is schema.org Article markup for guides and success stories.
func articleLD(headline, desc string, published *time.Time, author, url string, tags []string) map[string]any {
	ld := map[string]any{
		"@context": "https://schema.org", "@type": "Article",
		"headline": headline, "description": desc, "url": url,
		"author":           map[string]any{"@type": "Organization", "name": author},
		"publisher":        map[string]any{"@type": "Organization", "name": "Product Exit"},
		"mainEntityOfPage": url,
	}
	if published != nil {
		ld["datePublished"] = published.Format("2006-01-02")
	}
	if len(tags) > 0 {
		ld["keywords"] = strings.Join(tags, ", ")
	}
	return ld
}

var legalTitles = map[string]string{
	"terms": "Terms of Service", "privacy": "Privacy Policy", "fees": "Fees", "acceptable-use": "Acceptable Use Policy", "cookies": "Cookie Policy",
}

// legalMeta covers /legal/<kind> and /legal/<kind>/v/<version>, for a version
// that was published. The version in force has one address, /legal/<kind>, which
// its numbered page names as canonical; other versions stay out of search.
func (s *SEOService) legalMeta(ctx context.Context, path string) (pageMeta, error) {
	parts := strings.Split(strings.TrimPrefix(path, "/legal/"), "/")
	title, ok := legalTitles[parts[0]]
	version := 0 // the one in force
	switch {
	case !ok || (len(parts) != 1 && (len(parts) != 3 || parts[1] != "v")):
		return notFoundMeta(path), nil
	case len(parts) == 3:
		n, err := strconv.ParseInt(parts[2], 10, 32)
		if err != nil || n < 1 || strconv.FormatInt(n, 10) != parts[2] {
			return notFoundMeta(path), nil
		}
		version = int(n)
	}
	m := pageMeta{
		Status: http.StatusOK, Title: title + " · Product Exit", Description: title + " for Product Exit, the marketplace for software businesses.", Path: path,
	}
	if parts[0] == "fees" {
		m.Title = "Fees for buyers and sellers · Product Exit"
		m.Description = "What it costs to buy or sell on Product Exit: the success fee, who pays the Escrow.com fee, and the price of optional extras."
	}
	doc, err := NewLegalService(s.pool).Get(ctx, parts[0], version)
	switch {
	case errors.Is(err, errLegalNotFound) && version == 0:
		return m, nil
	case errors.Is(err, errLegalNotFound):
		return notFoundMeta(path), nil
	case err != nil:
		return pageMeta{}, err
	}
	if version != 0 {
		if doc.Current {
			m.Path = "/legal/" + parts[0]
		} else {
			m.NoIndex = true
		}
	}
	m.BodyHTML, err = legalBody(doc)
	return m, err
}

func clip(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > max {
		return strings.TrimSpace(string(r[:max-1])) + "…"
	}
	return s
}

var (
	titleTag = regexp.MustCompile(`(?is)<title>.*?</title>`)
	descTag  = regexp.MustCompile(`(?is)<meta\s+name="description"[^>]*>`)
	rootDiv  = regexp.MustCompile(`(?i)<div id="root"></div>`)
	// shellSocialTag matches the shell's own default Open Graph and Twitter tags,
	// which a rendered page replaces so none appears twice.
	shellSocialTag = regexp.MustCompile(`(?is)<meta\s+(?:property="og:|name="twitter:)[^>]*>\s*`)
)

// pageTextStyle hides the page's text from people running scripts, who are about
// to get the app instead. Crawlers and anyone without scripts still have it.
const pageTextStyle = `<style>@media (scripting: enabled) { #page-text { display: none } }</style>`

// inject puts a page's meta into the SPA shell. Every value is escaped.
func (s *SEOService) inject(shell string, m pageMeta) string {
	esc := html.EscapeString
	out := titleTag.ReplaceAllLiteralString(shell, "<title>"+esc(m.Title)+"</title>")
	out = descTag.ReplaceAllLiteralString(out, `<meta name="description" content="`+esc(m.Description)+`" />`)
	out = shellSocialTag.ReplaceAllLiteralString(out, "")
	if m.Image == "" {
		m.Image = s.opts.Origin + defaultOGImagePath
	}

	var head strings.Builder
	url := s.opts.Origin + m.Path
	head.WriteString(`<link rel="canonical" href="` + esc(url) + `" />` + "\n")
	if m.NoIndex {
		head.WriteString(`<meta name="robots" content="noindex" />` + "\n")
	}
	head.WriteString(`<meta property="og:site_name" content="Product Exit" />` + "\n")
	head.WriteString(`<meta property="og:type" content="website" />` + "\n")
	head.WriteString(`<meta property="og:title" content="` + esc(m.Title) + `" />` + "\n")
	head.WriteString(`<meta property="og:description" content="` + esc(m.Description) + `" />` + "\n")
	head.WriteString(`<meta property="og:url" content="` + esc(url) + `" />` + "\n")
	if m.Image != "" {
		head.WriteString(`<meta property="og:image" content="` + esc(m.Image) + `" />` + "\n")
		head.WriteString(`<meta property="og:image:width" content="1200" />` + "\n")
		head.WriteString(`<meta property="og:image:height" content="630" />` + "\n")
		head.WriteString(`<meta name="twitter:card" content="summary_large_image" />` + "\n")
		head.WriteString(`<meta name="twitter:image" content="` + esc(m.Image) + `" />` + "\n")
	}
	head.WriteString(`<meta name="twitter:title" content="` + esc(m.Title) + `" />` + "\n")
	head.WriteString(`<meta name="twitter:description" content="` + esc(m.Description) + `" />` + "\n")
	for _, ld := range m.JSONLD {
		// json.Marshal escapes <, > and &, so the value can't close the script tag.
		if b, err := json.Marshal(ld); err == nil {
			head.WriteString(`<script type="application/ld+json">` + string(b) + `</script>` + "\n")
		}
	}
	if m.BodyHTML != "" {
		head.WriteString(pageTextStyle + "\n")
	}
	if i := strings.Index(strings.ToLower(out), "</head>"); i >= 0 {
		out = out[:i] + head.String() + out[i:]
	}
	if m.BodyHTML != "" {
		out = rootDiv.ReplaceAllLiteralString(out, `<div id="root"><main id="page-text">`+m.BodyHTML+`</main></div>`)
	}
	return out
}

// ---- robots and sitemap ----

// Robots is robots.txt: private areas stay out of search, the sitemap is listed.
func (s *SEOService) Robots() string {
	return "User-agent: *\n" +
		"Disallow: /studio\nDisallow: /deals\nDisallow: /messages\nDisallow: /admin\nDisallow: /account\n" +
		"Disallow: /profile\nDisallow: /watchlist\nDisallow: /billing\nDisallow: /github\nDisallow: /verify-email\nDisallow: /reset-password\nDisallow: /newsletter/confirm\n" +
		"\nSitemap: " + s.opts.Origin + "/sitemap.xml\n"
}

type sitemapURL struct {
	Loc     string `xml:"loc"`
	LastMod string `xml:"lastmod,omitempty"`
	// version changes whenever the page does, for IndexNow; LastMod is only a day.
	version string
}

func renderURLSet(urls []sitemapURL) string {
	var b strings.Builder
	b.WriteString(xml.Header)
	b.WriteString(`<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">` + "\n")
	for _, u := range urls {
		out, _ := xml.Marshal(struct {
			XMLName xml.Name `xml:"url"`
			sitemapURL
		}{sitemapURL: u})
		b.Write(out)
		b.WriteByte('\n')
	}
	b.WriteString("</urlset>\n")
	return b.String()
}

// sitemapNames are the sitemaps the index can point at.
var sitemapNames = []string{"listings", "categories", "static", "sold"}

type sitemapSection struct {
	name string
	urls []sitemapURL
}

// SitemapIndex points at the sitemaps that have something in them.
func (s *SEOService) SitemapIndex(ctx context.Context) (string, error) {
	sections := make([]sitemapSection, 0, len(sitemapNames))
	for _, name := range sitemapNames {
		urls, err := s.sitemapURLs(ctx, name)
		if err != nil {
			return "", err
		}
		sections = append(sections, sitemapSection{name: name, urls: urls})
	}
	return renderSitemapIndex(s.opts.Origin, sections), nil
}

// renderSitemapIndex leaves out empty sections, which Search Console reports as
// errors, and dates a section only when every entry in it is dated: search
// engines stop trusting a lastmod that isn't a real change.
func renderSitemapIndex(origin string, sections []sitemapSection) string {
	var b strings.Builder
	b.WriteString(xml.Header)
	b.WriteString(`<sitemapindex xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">` + "\n")
	for _, section := range sections {
		if len(section.urls) == 0 {
			continue
		}
		out, _ := xml.Marshal(struct {
			XMLName xml.Name `xml:"sitemap"`
			sitemapURL
		}{sitemapURL: sitemapURL{Loc: origin + "/sitemaps/" + section.name + ".xml", LastMod: newestLastMod(section.urls)}})
		b.Write(out)
		b.WriteByte('\n')
	}
	b.WriteString("</sitemapindex>\n")
	return b.String()
}

// newestLastMod is the latest date (YYYY-MM-DD), or "" if any entry has none.
func newestLastMod(urls []sitemapURL) string {
	newest := ""
	for _, u := range urls {
		if u.LastMod == "" {
			return ""
		}
		newest = max(newest, u.LastMod)
	}
	return newest
}

// Sitemap renders one of sitemapNames.
func (s *SEOService) Sitemap(ctx context.Context, name string) (string, error) {
	urls, err := s.sitemapURLs(ctx, name)
	if err != nil {
		return "", err
	}
	return renderURLSet(urls), nil
}

func (s *SEOService) sitemapURLs(ctx context.Context, name string) ([]sitemapURL, error) {
	switch name {
	case "listings":
		rows, err := repos.SitemapListings(ctx, s.pool, 50_000)
		if err != nil {
			return nil, err
		}
		hidden, err := repos.SearchHiddenListings(ctx, s.pool)
		if err != nil {
			return nil, err
		}
		urls := make([]sitemapURL, 0, len(rows))
		for _, r := range rows {
			if hidden[r.ID] {
				continue
			}
			urls = append(urls, sitemapURL{
				Loc:     s.opts.Origin + models.ListingPathFor(r.AssetType, r.ID, r.Name, r.NDA.Hides(models.NDASectionIdentity)),
				LastMod: r.UpdatedAt.UTC().Format("2006-01-02"),
				version: r.UpdatedAt.UTC().Format(time.RFC3339Nano),
			})
		}
		return urls, nil
	case "categories":
		// Only pages with something for sale; the empty ones are noindex.
		hidden, err := repos.SearchHiddenListings(ctx, s.pool)
		if err != nil {
			return nil, err
		}
		stocked, err := repos.StockedCategories(ctx, s.pool, slices.Collect(maps.Keys(hidden)))
		if err != nil {
			return nil, err
		}
		urls := make([]sitemapURL, 0, len(salePages)+len(stocked))
		for _, p := range salePages {
			_, total, err := s.indexableListings(ctx, p.filter)
			if err != nil {
				return nil, err
			}
			if total > 0 {
				urls = append(urls, sitemapURL{Loc: s.opts.Origin + p.path})
			}
		}
		for _, c := range stocked {
			urls = append(urls, sitemapURL{Loc: s.opts.Origin + "/c/" + c})
		}
		return urls, nil
	case "static":
		urls := []sitemapURL{{Loc: s.opts.Origin + "/"}, {Loc: s.opts.Origin + "/listings"}, {Loc: s.opts.Origin + "/about"}, {Loc: s.opts.Origin + "/sold"}, {Loc: s.opts.Origin + "/guides"}}
		for _, k := range []string{"terms", "privacy", "fees", "acceptable-use", "cookies"} {
			urls = append(urls, sitemapURL{Loc: s.opts.Origin + "/legal/" + k})
		}
		for _, path := range slices.Sorted(maps.Keys(fixedPages)) {
			urls = append(urls, sitemapURL{Loc: s.opts.Origin + path})
		}
		for _, g := range s.guides.List() {
			d := g.Date.UTC().Format("2006-01-02")
			urls = append(urls, sitemapURL{Loc: s.opts.Origin + "/guides/" + g.Slug, LastMod: d})
		}
		return urls, nil
	case "sold":
		sales, err := repos.PublicSaleIDs(ctx, s.pool, 50_000)
		if err != nil {
			return nil, err
		}
		stories, err := repos.PublicCaseStudies(ctx, s.pool, 50_000)
		if err != nil {
			return nil, err
		}
		urls := make([]sitemapURL, 0, len(sales)+len(stories))
		for _, sale := range sales {
			urls = append(urls, sitemapURL{
				Loc:     s.opts.Origin + "/sold/" + sale.ID.String(),
				LastMod: sale.CompletedAt.UTC().Format("2006-01-02"),
			})
		}
		for _, cs := range stories {
			u := sitemapURL{Loc: s.opts.Origin + "/sold/stories/" + cs.ID.String()}
			if cs.PublishedAt != nil {
				u.LastMod = cs.PublishedAt.UTC().Format("2006-01-02")
			}
			urls = append(urls, u)
		}
		return urls, nil
	}
	return nil, apierr.NotFound("No such sitemap.")
}
