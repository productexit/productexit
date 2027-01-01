package service

import (
	"bytes"
	"context"
	"image/png"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/content"
	"github.com/productexit/productexit/server/internal/guides"
	"github.com/productexit/productexit/server/internal/models"
)

const testShell = `<!doctype html><html><head><title>Product Exit</title><meta name="description" content="x" /></head><body><div id="root"></div></body></html>`

func newSEO(t *testing.T, pool *pgxpool.Pool) *SEOService {
	t.Helper()
	svc := NewSEOService(pool, NewListingService(pool), NewProfileService(pool, nil, ProfileOptions{AvatarDir: t.TempDir()}),
		NewCategoryService(pool), NewSoldService(pool, nil), NewGuideService(nil),
		SEOOptions{Origin: "https://productexit.test", MediaDir: t.TempDir()})
	svc.fetchHook = func(context.Context) (string, error) { return testShell, nil }
	return svc
}

// seoListing inserts a published listing and returns its id.
func seoListing(t *testing.T, pool *pgxpool.Pool, name, status string) (uuid.UUID, string) {
	t.Helper()
	token := "zz" + strings.ReplaceAll(uuid.NewString(), "-", "")[:10]
	insertListings(t, pool, token, []testListing{{
		name: name, category: "finance", billing: "subscription", stage: "post_revenue", status: status,
		stack: []string{"Go"}, priceCents: 6_400_000, mrrCents: 214_000, daysAgo: 1, revenueVerified: true,
	}})
	var id uuid.UUID
	if err := pool.QueryRow(context.Background(), `SELECT l.id FROM listings l JOIN products p ON p.id = l.product_id WHERE p.name = $1`,
		name+" "+token).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id, name + " " + token
}

func TestSEOListingMeta(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	seo := newSEO(t, pool)
	id, fullName := seoListing(t, pool, "Secretco", "published")
	slug := models.Slugify(fullName)
	canonical := "/listings/" + slug + "-" + models.ListingShortID(id)

	page, err := seo.Render(ctx, canonical)
	if err != nil || page.Status != 200 {
		t.Fatalf("render: %v %+v", err, page.Status)
	}
	for _, want := range []string{
		"<title>" + fullName + ": Finance software for sale · $64,000 · Product Exit</title>",
		`<link rel="canonical" href="https://productexit.test` + canonical + `" />`,
		`property="og:image" content="https://productexit.test/api/v1/og/listings/` + id.String() + `.png"`,
		`name="twitter:card" content="summary_large_image"`,
		`"@type":"Product"`, `"@type":"BreadcrumbList"`, `"priceCurrency":"USD"`, "MRR $2,140.", `<main id="page-text">`,
	} {
		if !strings.Contains(page.HTML, want) {
			t.Errorf("missing %q in\n%s", want, page.HTML)
		}
	}
	if strings.Contains(page.HTML, "noindex") {
		t.Error("a published listing must be indexable")
	}
	if page.ListingID == nil || *page.ListingID != id {
		t.Errorf("a listing page must name its listing so agent views count: %v", page.ListingID)
	}

	// The old uuid form and a stale slug both 301 to the canonical address.
	for _, p := range []string{"/listings/" + id.String(), "/listings/old-name-" + models.ListingShortID(id), "/listings/" + models.ListingShortID(id)} {
		page, err := seo.Render(ctx, p)
		if err != nil || page.Status != 301 || page.Location != "https://productexit.test"+canonical {
			t.Errorf("%s: %v status=%d location=%q", p, err, page.Status, page.Location)
		}
	}

	// A stale slug keeps the page's query (boost and social tags), re-encoded;
	// a query that is too long or unparsable is dropped, and a page that
	// doesn't redirect ignores it.
	stale := "/listings/old-name-" + models.ListingShortID(id)
	for query, want := range map[string]string{
		"src=boost&utm_source=meta&utm_campaign=b%201": "?src=boost&utm_campaign=b+1&utm_source=meta",
		"src=social_post":                "?src=social_post",
		"a=%0d%0aSet-Cookie:x":           "?a=%0D%0ASet-Cookie%3Ax",
		"bad=%zz":                        "",
		"a=1;b=2":                        "",
		"x=" + strings.Repeat("y", 1100): "",
		"":                               "",
	} {
		page, err := seo.RenderWithQuery(ctx, stale, query)
		if err != nil || page.Status != 301 || page.Location != "https://productexit.test"+canonical+want {
			t.Errorf("query %.40q: %v location=%q", query, err, page.Location)
		}
	}
	if page, err := seo.RenderWithQuery(ctx, canonical, "src=boost"); err != nil || page.Status != 200 || page.Location != "" {
		t.Errorf("canonical page with a query: %v %d %q", err, page.Status, page.Location)
	}

	// A draft, or an unknown id, is a noindex 404 shell.
	draftID, _ := seoListing(t, pool, "Hidden Draft", "draft")
	for _, p := range []string{"/listings/x-" + models.ListingShortID(draftID), "/listings/nothing-00000000", "/listings/garbage"} {
		page, err := seo.Render(ctx, p)
		if err != nil || page.Status != 404 || !strings.Contains(page.HTML, `content="noindex"`) {
			t.Errorf("%s: %v status=%d", p, err, page.Status)
		}
	}
}

func TestSEORespectsNDAMask(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	seo := newSEO(t, pool)
	id, fullName := seoListing(t, pool, "Mysteryco", "published")
	exec(t, pool, `UPDATE products SET tagline = 'Quiet billing tool', description = 'Detailed secret sauce' WHERE id = (SELECT product_id FROM listings WHERE id = $1)`, id)

	cases := [][]string{
		nil, {models.NDASectionIdentity}, {models.NDASectionFinancials}, {models.NDASectionDescription},
		{models.NDASectionTraction}, {models.NDASectionMedia}, {models.NDASectionTech}, models.NDASections,
	}
	for _, hidden := range cases {
		mode := "builtin"
		if hidden == nil {
			mode = "none"
			hidden = []string{}
		}
		exec(t, pool, `UPDATE products SET nda_mode = $2, nda_hidden = $3 WHERE id = (SELECT product_id FROM listings WHERE id = $1)`, id, mode, hidden)

		// Whatever the URL, the page the crawler gets is built from the masked view.
		identityHidden := mode != "none" && hasSection(hidden, models.NDASectionIdentity)
		path := models.ListingPath(id, fullName, identityHidden)
		page, err := seo.Render(ctx, path)
		if err != nil || page.Status != 200 {
			t.Fatalf("hidden=%v: render %s: %v status=%d", hidden, path, err, page.Status)
		}
		if identityHidden {
			if strings.Contains(page.HTML, "Mysteryco") || strings.Contains(page.HTML, strings.ToLower(models.Slugify(fullName))) {
				t.Errorf("hidden=%v: the real name leaked:\n%s", hidden, page.HTML)
			}
			if !strings.Contains(page.HTML, models.ConfidentialName) || !strings.Contains(path, "/saas-business-") {
				t.Errorf("hidden=%v: expected the confidential name and generic slug", hidden)
			}
		} else if !strings.Contains(page.HTML, "Mysteryco") {
			t.Errorf("hidden=%v: the name should show", hidden)
		}
		if hasSection(hidden, models.NDASectionFinancials) && mode != "none" && strings.Contains(page.HTML, "MRR") {
			t.Errorf("hidden=%v: MRR leaked", hidden)
		}
		descriptionHidden := mode != "none" && hasSection(hidden, models.NDASectionDescription)
		if strings.Contains(page.HTML, "Detailed secret sauce") == descriptionHidden {
			t.Errorf("hidden=%v: the description must show only while the NDA doesn't hide it", hidden)
		}
		techHidden := mode != "none" && hasSection(hidden, models.NDASectionTech)
		if strings.Contains(page.HTML, "Tech stack: Go") == techHidden {
			t.Errorf("hidden=%v: the tech stack must show only while the NDA doesn't hide it", hidden)
		}
		// The links on the home and category pages are masked too.
		for _, index := range []string{"/", "/c/finance"} {
			page, err := seo.Render(ctx, index)
			if err != nil || !strings.Contains(page.HTML, `<a href="`+path+`">`) {
				t.Errorf("hidden=%v: %s doesn't link %s (%v)", hidden, index, path, err)
			}
			if identityHidden && strings.Contains(strings.ToLower(page.HTML), "mysteryco") {
				t.Errorf("hidden=%v: %s leaked the real name", hidden, index)
			}
		}
		// The sitemap announces the same canonical address.
		sm, err := seo.Sitemap(ctx, "listings")
		if err != nil || !strings.Contains(sm, "https://productexit.test"+path) {
			t.Errorf("hidden=%v: sitemap lacks %s", hidden, path)
		}
		// And the old slug no longer matches: it redirects to the masked one.
		if identityHidden {
			old := "/listings/" + models.Slugify(fullName) + "-" + models.ListingShortID(id)
			page, _ := seo.Render(ctx, old)
			if page.Status != 301 || strings.Contains(page.Location, "mysteryco") {
				t.Errorf("hidden=%v: stale named URL should redirect to the generic one, got %d %s", hidden, page.Status, page.Location)
			}
		}
	}
}

func hasSection(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func TestSEOEscapesAndPages(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	seo := newSEO(t, pool)
	id, fullName := seoListing(t, pool, `Evil </script><script>alert(1)</script> "x"`, "published")
	page, err := seo.Render(ctx, models.ListingPath(id, fullName, false))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(page.HTML, "<script>alert(1)") || strings.Contains(page.HTML, `"x"`) {
		t.Fatalf("unescaped input in the shell:\n%s", page.HTML)
	}

	// Category pages, robots and static sitemaps.
	cat, err := seo.Render(ctx, "/c/finance")
	if err != nil || cat.Status != 200 || !strings.Contains(cat.HTML, "<title>Finance software and SaaS businesses for sale · Product Exit</title>") {
		t.Fatalf("category: %v %d", err, cat.Status)
	}
	if strings.Contains(cat.HTML, "noindex") || strings.Contains(cat.HTML, `name="description" content=""`) {
		t.Fatalf("a category with a listing is noindex or has no description:\n%s", cat.HTML)
	}
	if bad, _ := seo.Render(ctx, "/c/nonsense"); bad.Status != 404 {
		t.Fatalf("unknown category = %d", bad.Status)
	}
	if home, _ := seo.Render(ctx, "/"); !strings.Contains(home.HTML, "Buy and sell") {
		t.Fatal("home meta missing")
	}
	// The marketplace has its own page and address, with or without a trailing slash.
	for _, path := range []string{"/listings", "/listings/"} {
		browse, err := seo.Render(ctx, path)
		if err != nil || browse.Status != 200 || strings.Contains(browse.HTML, "noindex") ||
			!strings.Contains(browse.HTML, "<title>Software and YouTube channels for sale · Product Exit</title>") ||
			!strings.Contains(browse.HTML, `<link rel="canonical" href="https://productexit.test/listings" />`) {
			t.Fatalf("%s: %v %d\n%s", path, err, browse.Status, browse.HTML)
		}
	}
	if static, err := seo.Sitemap(ctx, "static"); err != nil || !strings.Contains(static, "<loc>https://productexit.test/listings</loc>") {
		t.Fatalf("the static sitemap lacks /listings: %v", err)
	}
	robots := seo.Robots()
	for _, want := range []string{"Disallow: /studio", "Disallow: /deals", "Disallow: /messages", "Disallow: /admin", "Disallow: /account", "Disallow: /profile", "Disallow: /watchlist", "Disallow: /billing", "Disallow: /github", "Disallow: /verify-email", "Disallow: /reset-password", "Disallow: /newsletter/confirm", "Sitemap: https://productexit.test/sitemap.xml"} {
		if !strings.Contains(robots, want) {
			t.Errorf("robots.txt lacks %q", want)
		}
	}
	idx, err := seo.SitemapIndex(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"listings", "categories", "static"} {
		if !strings.Contains(idx, "https://productexit.test/sitemaps/"+n+".xml") {
			t.Errorf("sitemap index lacks %s", n)
		}
	}
	draftID, draftName := seoListing(t, pool, "Notyet", "draft")
	sm, _ := seo.Sitemap(ctx, "listings")
	if strings.Contains(sm, models.ListingShortID(draftID)) || strings.Contains(sm, strings.ToLower(models.Slugify(draftName))) {
		t.Error("drafts must not be in the sitemap")
	}
	if _, err := seo.Sitemap(ctx, "nope"); err == nil {
		t.Error("unknown sitemap should fail")
	}
}

func TestSEOOGImage(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	seo := newSEO(t, pool)
	id, _ := seoListing(t, pool, "Pictureco", "published")

	b, err := seo.OGImage(ctx, id.String()+".png")
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(b))
	if err != nil || cfg.Width != 1200 || cfg.Height != 630 {
		t.Fatalf("image: %v %+v", err, cfg)
	}
	again, err := seo.OGImage(ctx, id.String()+".png")
	if err != nil || !bytes.Equal(b, again) {
		t.Fatalf("second call should come from the cache: %v", err)
	}
	// An edit changes the key, so the image is redrawn, and only one file is kept.
	exec(t, pool, `UPDATE listings SET asking_price_cents = 9_900_000 WHERE id = $1`, id)
	changed, _ := seo.OGImage(ctx, id.String()+".png")
	if bytes.Equal(b, changed) {
		t.Fatal("the image should change with the price")
	}
	for _, bad := range []string{"nonsense.png", id.String(), "00000000-0000-0000-0000-000000000000.png"} {
		if _, err := seo.OGImage(ctx, bad); err == nil {
			t.Errorf("%q should not render", bad)
		}
	}
}

func TestSEOProfileAggregateRating(t *testing.T) {
	f := openReviewDeal(t, "Ratedco")
	ctx := context.Background()
	seo := newSEO(t, f.pool)
	path := "/u/" + f.seller.String()

	// No visible review yet: a ProfilePage, but no rating.
	page, err := seo.Render(ctx, path)
	if err != nil || page.Status != 200 {
		t.Fatalf("render: %v %d", err, page.Status)
	}
	if !strings.Contains(page.HTML, `"@type":"ProfilePage"`) || !strings.Contains(page.HTML, `"@type":"Person"`) {
		t.Errorf("profile page markup missing:\n%s", page.HTML)
	}
	if strings.Contains(page.HTML, "AggregateRating") {
		t.Error("no rating should be marked up before a review is visible")
	}

	// Published reviews count; an unpublished or hidden one never does.
	f.complete(t, time.Hour)
	extra := []uuid.UUID{newUser(t, f.pool, "R1"), newUser(t, f.pool, "R2"), newUser(t, f.pool, "R3")}
	cleanupUsers(t, f.pool, extra...)
	for _, r := range []struct {
		reviewer          uuid.UUID
		rating            int
		published, hidden bool
	}{{f.buyer, 4, true, false}, {extra[0], 5, true, false}, {extra[1], 1, false, false}, {extra[2], 1, true, true}} {
		exec(t, f.pool, `
			INSERT INTO deal_reviews (deal_id, reviewer_id, reviewee_id, rating, accuracy, communication, handover, published_at, hidden_at)
			VALUES ($1, $2, $3, $4, 5, 5, 5, CASE WHEN $5 THEN now() END, CASE WHEN $6 THEN now() END)`,
			f.dealID, r.reviewer, f.seller, r.rating, r.published, r.hidden)
	}
	// The deal's listing hides its identity: the profile markup names no listing anyway.
	exec(t, f.pool, `UPDATE products SET nda_mode = 'builtin', nda_hidden = ARRAY['identity'] WHERE owner_id = $1`, f.seller)

	page, err = seo.Render(ctx, path)
	if err != nil || page.Status != 200 {
		t.Fatalf("render: %v %d", err, page.Status)
	}
	for _, want := range []string{
		`"@type":"AggregateRating"`, `"ratingValue":"4.5"`, `"ratingCount":2`, `"bestRating":5`,
		`"itemReviewed":{"@id":"https://productexit.test` + path + `#person"`,
	} {
		if !strings.Contains(page.HTML, want) {
			t.Errorf("missing %q in\n%s", want, page.HTML)
		}
	}
	if strings.Contains(page.HTML, "Ratedco") {
		t.Error("an NDA-hidden listing name leaked into the profile page")
	}
}

// The public pages that aren't about one record have their own title and
// canonical link, and are announced in the sitemap.
func TestSEOFixedPages(t *testing.T) {
	ctx := context.Background()
	seo := newSEO(t, newTestPool(t)) // /pricing reads the plans
	static, err := seo.Sitemap(ctx, "static")
	if err != nil {
		t.Fatal(err)
	}
	for path, title := range map[string]string{
		"/valuation":  "What is my SaaS worth? Free valuation calculator · Product Exit",
		"/pricing":    "Pricing: seller fees and buyer plans · Product Exit",
		"/newsletter": "The weekly digest of software businesses for sale · Product Exit",
		"/help":       "Help for buyers and sellers · Product Exit",
	} {
		for _, asked := range []string{path, path + "/"} {
			page, err := seo.Render(ctx, asked)
			if err != nil || page.Status != 200 {
				t.Fatalf("%s: %v %d", asked, err, page.Status)
			}
			for _, want := range []string{
				"<title>" + title + "</title>",
				`<link rel="canonical" href="https://productexit.test` + path + `" />`,
				`<main id="page-text"><h1>`,
			} {
				if !strings.Contains(page.HTML, want) {
					t.Errorf("%s lacks %q in\n%s", asked, want, page.HTML)
				}
			}
			if strings.Contains(page.HTML, defaultDescription) || strings.Contains(page.HTML, "noindex") {
				t.Errorf("%s is noindex or has the home page's description", asked)
			}
		}
		if !strings.Contains(static, "<loc>https://productexit.test"+path+"</loc>") {
			t.Errorf("the static sitemap lacks %s", path)
		}
	}
}

// Crawlers get the legal text itself. The version in force has one address, and
// earlier versions stay out of search.
func TestSEOLegalPages(t *testing.T) {
	ctx := context.Background()
	pool := newTestPool(t)
	seo := newSEO(t, pool)
	for _, kind := range []string{"terms", "privacy", "fees", "acceptable-use", "cookies"} {
		doc, err := NewLegalService(pool).Get(ctx, kind, 0)
		if err != nil {
			t.Fatal(err)
		}
		canonical := `<link rel="canonical" href="https://productexit.test/legal/` + kind + `" />`
		for _, path := range []string{"/legal/" + kind, "/legal/" + kind + "/v/" + strconv.Itoa(doc.Version)} {
			page, err := seo.Render(ctx, path)
			if err != nil || page.Status != 200 {
				t.Fatalf("%s: %v %d", path, err, page.Status)
			}
			if !strings.Contains(page.HTML, canonical) || strings.Contains(page.HTML, "noindex") {
				t.Errorf("%s should be indexable at /legal/%s", path, kind)
			}
			_, text, _ := strings.Cut(page.HTML, `<main id="page-text">`)
			if strings.Count(text, "<h1") != 1 || !strings.Contains(text, "Version "+strconv.Itoa(doc.Version)+", effective ") || strings.Contains(text, "{{") {
				t.Errorf("%s lacks the document's text:\n%s", path, text)
			}
		}
		for _, v := range doc.Versions {
			if v.Version == doc.Version {
				continue
			}
			page, err := seo.Render(ctx, "/legal/"+kind+"/v/"+strconv.Itoa(v.Version))
			if err != nil || page.Status != 200 || !strings.Contains(page.HTML, "noindex") {
				t.Errorf("%s version %d: %v %d, want a noindex page", kind, v.Version, err, page.Status)
			}
		}
	}
	fees, err := seo.Render(ctx, "/legal/fees")
	if err != nil || !strings.Contains(fees.HTML, "1.5%") {
		t.Errorf("the fees page lacks the success fee: %v", err)
	}
	for _, path := range []string{"/legal/terms/v/999", "/legal/terms/v/0", "/legal/nonsense"} {
		if page, err := seo.Render(ctx, path); err != nil || page.Status != 404 {
			t.Errorf("%s: %v %d, want 404", path, err, page.Status)
		}
	}
}

func TestSEOUnknownPathIsNotFound(t *testing.T) {
	seo := newSEO(t, nil)
	for _, path := range []string{"/no-such-page", "/valuation/extra"} {
		page, err := seo.Render(context.Background(), path)
		if err != nil || page.Status != 404 || !strings.Contains(page.HTML, `content="noindex"`) {
			t.Errorf("%s: %v %d, want a noindex 404", path, err, page.Status)
		}
	}
}

func TestSitemapIndexIsHonest(t *testing.T) {
	got := renderSitemapIndex("https://productexit.test", []sitemapSection{
		{"listings", []sitemapURL{{Loc: "a", LastMod: "2026-03-01"}, {Loc: "b", LastMod: "2026-05-09"}}},
		{"static", []sitemapURL{{Loc: "c"}, {Loc: "d", LastMod: "2026-04-01"}}},
		{"sold", nil},
	})
	if !strings.Contains(got, "<loc>https://productexit.test/sitemaps/listings.xml</loc><lastmod>2026-05-09</lastmod>") {
		t.Errorf("a section's lastmod should be its newest entry's:\n%s", got)
	}
	// One undated entry means the section's last change isn't known.
	if !strings.Contains(got, "<loc>https://productexit.test/sitemaps/static.xml</loc></sitemap>") {
		t.Errorf("a section with an undated entry should have no lastmod:\n%s", got)
	}
	// Search Console reports a sitemap with no <url> as an error.
	if strings.Contains(got, "sold.xml") {
		t.Errorf("an empty section should be left out:\n%s", got)
	}
}

// Crawlers find listings from links in the first response, without running the
// app; drafts and listings in early access are not among them.
func TestSEOIndexPagesLinkPublicListings(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	seo := newSEO(t, pool)
	id, name := seoListing(t, pool, "Linkedco", "published")
	draftID, _ := seoListing(t, pool, "Draftco", "draft")
	earlyID, _ := seoListing(t, pool, "Earlyco", "published")
	exec(t, pool, `UPDATE listings SET public_at = now() + interval '1 day' WHERE id = $1`, earlyID)
	for _, index := range []string{"/", "/c/finance"} {
		page, err := seo.Render(ctx, index)
		if err != nil || page.Status != 200 {
			t.Fatalf("%s: %v %d", index, err, page.Status)
		}
		if want := `<a href="` + models.ListingPath(id, name, false) + `">`; !strings.Contains(page.HTML, want) {
			t.Errorf("%s lacks %q", index, want)
		}
		for _, hidden := range []uuid.UUID{draftID, earlyID} {
			if strings.Contains(page.HTML, models.ListingShortID(hidden)) {
				t.Errorf("%s links a listing that isn't public", index)
			}
		}
	}
	if other, err := seo.Render(ctx, "/c/agriculture"); err != nil || strings.Contains(other.HTML, models.ListingShortID(id)) {
		t.Errorf("another category links the listing (%v)", err)
	}
}

func TestSEOGuideText(t *testing.T) {
	list, err := guides.Load(content.Guides, "guides")
	if err != nil {
		t.Fatal(err)
	}
	seo := newSEO(t, nil)
	seo.guides = NewGuideService(list)
	page, err := seo.Render(context.Background(), "/guides/contacting-support")
	if err != nil || !strings.Contains(page.HTML, `<a href="/guides/disputes">Disputes</a>`) {
		t.Errorf("the guide's text and links are missing (%v)", err)
	}
	for _, index := range []string{"/guides", "/help"} {
		page, err := seo.Render(context.Background(), index)
		if err != nil || !strings.Contains(page.HTML, `<a href="/guides/contacting-support">`) {
			t.Errorf("%s doesn't link the guides (%v)", index, err)
		}
	}
	body, err := guideBody(guides.Guide{Title: "T", Body: "Hi </main><script>alert(1)</script>"})
	if err != nil || strings.Contains(body, "<script>") || strings.Contains(body, "</main>") {
		t.Errorf("raw HTML in a guide must be dropped: %q (%v)", body, err)
	}
}

// A listing named in search_hidden_listings still opens, but search engines are
// told to skip it and nothing written for crawlers links it.
func TestSEOSearchHiddenListing(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	seo := newSEO(t, pool)
	hiddenID, hiddenName := seoListing(t, pool, "Sampleco", "published")
	shownID, shownName := seoListing(t, pool, "Realco", "published")
	hiddenPath, shownPath := models.ListingPath(hiddenID, hiddenName, false), models.ListingPath(shownID, shownName, false)

	check := func(wantHidden bool) {
		t.Helper()
		for path, wantNoIndex := range map[string]bool{hiddenPath: wantHidden, shownPath: false} {
			page, err := seo.Render(ctx, path)
			if err != nil || page.Status != 200 || strings.Contains(page.HTML, `content="noindex"`) != wantNoIndex {
				t.Errorf("%s: %v status=%d, want noindex=%v", path, err, page.Status, wantNoIndex)
			}
		}
		texts := map[string]string{}
		for _, index := range []string{"/", "/listings", "/c/finance"} {
			page, err := seo.Render(ctx, index)
			if err != nil {
				t.Fatal(err)
			}
			texts[index] = page.HTML
		}
		sm, err := seo.Sitemap(ctx, "listings")
		if err != nil {
			t.Fatal(err)
		}
		texts["sitemap"] = sm
		for where, text := range texts {
			if strings.Contains(text, hiddenPath) == wantHidden {
				t.Errorf("%s: lists the hidden listing = %v", where, !wantHidden)
			}
			if !strings.Contains(text, shownPath) {
				t.Errorf("%s: lacks the other listing", where)
			}
		}
	}

	setSetting(t, pool, "search_hidden_listings", `["`+strings.ToUpper(hiddenID.String())+`", "not-an-id"]`)
	check(true)
	// A value of the wrong shape hides nothing and breaks no page.
	setSetting(t, pool, "search_hidden_listings", `{"oops": true}`)
	check(false)
}

func TestListingFacts(t *testing.T) {
	ptr := func(n int64) *int64 { return &n }
	base := models.ListingDetail{
		AssetType: models.AssetMobileApp, Category: "productivity", BillingModel: models.BillingSubscription, Stage: models.StagePreRevenue,
		ListingType: models.ListingTypeFixed, AskingPriceCents: 150_000, Currency: "USD", Status: models.ListingPublished,
		PublishedAt: time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC), AgeMonths: 1,
		TechStack: []string{"Swift", "<b>Kotlin</b>"}, Inclusions: []string{"Source code", "App Store listing"},
		Traction: []models.TractionSignal{{Label: "Downloads", Value: 1200}},
	}
	with := func(change func(*models.ListingDetail)) models.ListingDetail {
		d := base
		change(&d)
		return d
	}
	revenue := func(source string, status string) models.ListingDetail {
		return with(func(d *models.ListingDetail) {
			d.Stage = models.StagePostRevenue
			d.Metrics = models.ListingMetrics{MRRCents: ptr(214_000), RevenueSource: source}
			d.Verifications = []models.Verification{{Kind: models.VerificationRevenue, Status: status}}
		})
	}
	cases := []struct {
		name         string
		d            models.ListingDetail
		want, absent []string
	}{
		{"pre-revenue app", base, []string{
			"<li>Type: Mobile app</li>", "<li>Category: Productivity</li>", "<li>Stage: Pre-revenue</li>", "<li>Billing: Subscription</li>",
			"<li>Asking price: $1,500</li>", "<li>Status: For sale</li>", "<li>Listed: December 14, 2026</li>", "<li>Age: 1 month</li>",
			"<li>Tech stack: Swift, &lt;b&gt;Kotlin&lt;/b&gt;</li>", "<li>Downloads: 1,200 (self-reported)</li>",
			"<h2>What&#39;s included</h2><ul><li>Source code</li><li>App Store listing</li></ul>",
		}, []string{"MRR", "<b>"}},
		{"free product", with(func(d *models.ListingDetail) { d.BillingModel = "none" }), []string{"<li>Billing: None (free)</li>"}, nil},
		{"sold once", with(func(d *models.ListingDetail) { d.BillingModel = "one_time" }), []string{"<li>Billing: One-time purchase</li>"}, nil},
		{"nothing optional", with(func(d *models.ListingDetail) {
			d.TechStack, d.Inclusions, d.Traction, d.AgeMonths = nil, nil, nil, 0
		}), []string{"Type: Mobile app"}, []string{"Tech stack", "included", "Age:", "Downloads"}},
		{"self-reported revenue", revenue("self_reported", "none"), []string{"<li>MRR: $2,140 (self-reported)</li>"}, []string{"verified", "Downloads"}},
		{"verified revenue", revenue("stripe", "passed"), []string{"<li>MRR: $2,140 (verified)</li>"}, []string{"self-reported"}},
		{"verification withdrawn", revenue("stripe", "failed"), []string{"<li>MRR: $2,140 (self-reported)</li>"}, []string{"(verified)"}},
		{"auction with a bid", with(func(d *models.ListingDetail) {
			d.ListingType = models.ListingTypeAuction
			d.Auction = &models.AuctionDetail{AuctionSummary: models.AuctionSummary{StartingBidCents: 10_000, CurrentBidCents: ptr(25_000)}}
		}), []string{"<li>Current bid: $250</li>"}, []string{"Asking price"}},
		{"auction without bids", with(func(d *models.ListingDetail) {
			d.ListingType = models.ListingTypeAuction
			d.Auction = &models.AuctionDetail{AuctionSummary: models.AuctionSummary{StartingBidCents: 10_000}}
		}), []string{"<li>Starting bid: $100</li>"}, []string{"Asking price"}},
		{"under offer", with(func(d *models.ListingDetail) { d.Status = models.ListingUnderOffer }), []string{"<li>Status: Under offer</li>"}, []string{"For sale"}},
		{"channel", with(func(d *models.ListingDetail) {
			d.AssetType, d.Traction, d.Stage = models.AssetSocialChannel, nil, models.StagePostRevenue
			d.Channel = &models.ListingChannel{Niche: "Woodworking", Subscribers: ptr(52_000), MonthlyRevenueCents: ptr(90_000)}
		}), []string{"<li>Type: YouTube channel</li>", "<li>Niche: Woodworking</li>", "<li>Subscribers: 52,000 (self-reported)</li>"},
			[]string{"MRR", "Billing", "Stage", "$900"}},
	}
	for _, c := range cases {
		got := listingFacts(c.d)
		for _, want := range c.want {
			if !strings.Contains(got, want) {
				t.Errorf("%s: missing %q in\n%s", c.name, want, got)
			}
		}
		for _, bad := range c.absent {
			if strings.Contains(got, bad) {
				t.Errorf("%s: has %q in\n%s", c.name, bad, got)
			}
		}
	}
}

// Some text extractors drop <noscript>, so a page's text has to be ordinary body
// markup. It sits inside #root, which React clears when it renders the app, and
// a style hides it from anyone running scripts so it never flashes up first.
func TestPageTextIsInTheBody(t *testing.T) {
	s := &SEOService{}
	out := s.inject(testShell, pageMeta{Title: "T", Description: "D", Path: "/", BodyHTML: "<h1>Hello</h1><p>World</p>"})
	if want := `<div id="root"><main id="page-text"><h1>Hello</h1><p>World</p></main></div>`; !strings.Contains(out, want) {
		t.Errorf("the page's text isn't inside #root:\n%s", out)
	}
	if strings.Contains(out, "<noscript") {
		t.Error("the page's text is still in a noscript")
	}
	head, _, _ := strings.Cut(out, "</head>")
	if !strings.Contains(head, pageTextStyle) {
		t.Error("the head has no style to hide the text while the app loads")
	}

	// A page with no text (a 404) keeps the plain shell.
	empty := s.inject(testShell, pageMeta{Title: "T", Path: "/x"})
	if !strings.Contains(empty, `<div id="root"></div>`) || strings.Contains(empty, pageTextStyle) {
		t.Errorf("a page without text should keep an empty root:\n%s", empty)
	}
}
