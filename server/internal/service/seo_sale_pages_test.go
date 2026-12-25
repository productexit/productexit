package service

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/models"
)

// The app replaces the server's text when it starts, so both must say the same.
func TestSalePagesMatchTheApp(t *testing.T) {
	raw, err := os.ReadFile("../../../clients/web/src/features/marketplace/sale-pages.ts")
	if err != nil {
		t.Fatal(err)
	}
	app := string(raw)
	var want []string
	for _, p := range salePages {
		want = append(want, "heading: '"+p.heading+"'", "intro: '"+p.intro+"'")
		path := "path: SALE_PAGES_ROOT,"
		if p.path != salePagesRoot {
			path = "path: `${SALE_PAGES_ROOT}" + strings.TrimPrefix(p.path, salePagesRoot) + "`,"
		}
		want = append(want, path)
		for _, q := range p.questions {
			want = append(want, "question: '"+q.question+"'", "answer: '"+q.answer+"'")
		}
	}
	for _, q := range saleQuestions {
		want = append(want, "question: '"+q.question+"'", "answer: '"+q.answer+"'")
	}
	want = append(want, "maxPrice: 4999, currency: 'USD'", "assetTypes: ['mobile_app']")
	for _, w := range want {
		if !strings.Contains(app, w) {
			t.Errorf("sale-pages.ts lacks %s", w)
		}
	}
	if got := strings.Count(app, "heading: '"); got != len(salePages) {
		t.Errorf("sale-pages.ts has %d pages, the server %d", got, len(salePages))
	}
	if got, want := strings.Count(app, "question: '"), strings.Count(strings.Join(want, "\n"), "question: '"); got != want {
		t.Errorf("sale-pages.ts has %d questions, the server %d", got, want)
	}
}

// emptyMarket takes every other listing off the marketplace until the test ends.
func emptyMarket(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	rows, err := pool.Query(ctx, `UPDATE listings SET public_at = now() + interval '1 day' FROM (
		SELECT id, public_at FROM listings WHERE status = 'published') old
		WHERE listings.id = old.id RETURNING old.id, old.public_at::text`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	before := map[uuid.UUID]*string{}
	for rows.Next() {
		var id uuid.UUID
		var at *string
		if err := rows.Scan(&id, &at); err != nil {
			t.Fatal(err)
		}
		before[id] = at
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for id, at := range before {
			if _, err := pool.Exec(ctx, `UPDATE listings SET public_at = $2::timestamptz WHERE id = $1`, id, at); err != nil {
				t.Error(err)
			}
		}
	})
}

func TestSalePages(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	seo := newSEO(t, pool)
	emptyMarket(t, pool)

	// paths are the pages in search: indexable, and in the sitemap.
	check := func(when string, inSearch map[string]bool) {
		t.Helper()
		sm, err := seo.Sitemap(ctx, "categories")
		if err != nil {
			t.Fatal(err)
		}
		for path, want := range inSearch {
			page, err := seo.Render(ctx, path)
			if err != nil || page.Status != 200 {
				t.Fatalf("%s, %s: %v %d", when, path, err, page.Status)
			}
			if got := !strings.Contains(page.HTML, `content="noindex"`); got != want {
				t.Errorf("%s, %s: indexable = %v, want %v", when, path, got, want)
			}
			if got := strings.Contains(sm, "<loc>https://productexit.test"+path+"</loc>"); got != want {
				t.Errorf("%s, %s: in the sitemap = %v, want %v", when, path, got, want)
			}
		}
	}
	under, mobile := salePagesRoot+"/under-5000", salePagesRoot+"/mobile-apps"
	check("empty", map[string]bool{salePagesRoot: false, under: false, mobile: false, "/c/finance": false, "/c/agriculture": false})

	id, name := seoListing(t, pool, "Saleco", "published")
	path := models.ListingPath(id, name, false)
	check("one web app", map[string]bool{salePagesRoot: true, under: false, mobile: false, "/c/finance": true, "/c/agriculture": false})
	page, err := seo.Render(ctx, salePagesRoot)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"<title>Software businesses for sale · Product Exit</title>", "<p>1 listing for sale now. Newest listed ",
		`<td><a href="` + path + `">`, "<td>Web app</td><td>Finance</td><td>$64,000</td><td>Post-revenue</td><td>$2,140 MRR</td><td>Go</td>",
		`"@type":"ItemList"`, "<h3>How is my payment protected?</h3>", `<a href="` + under + `">`,
	} {
		if !strings.Contains(page.HTML, want) {
			t.Errorf("the main page lacks %q in\n%s", want, page.HTML)
		}
	}

	// The price limit is below $5,000, and a price at it doesn't count.
	exec(t, pool, `UPDATE listings SET asking_price_cents = 500000 WHERE id = $1`, id)
	check("at $5,000", map[string]bool{under: false})
	exec(t, pool, `UPDATE listings SET asking_price_cents = 499900 WHERE id = $1`, id)
	exec(t, pool, `UPDATE products SET asset_type = 'mobile_app' WHERE id = (SELECT product_id FROM listings WHERE id = $1)`, id)
	check("a cheap mobile app", map[string]bool{salePagesRoot: true, under: true, mobile: true})

	// What the NDA hides is on none of them.
	exec(t, pool, `UPDATE products SET nda_mode = 'builtin', nda_hidden = '{identity,financials,tech}' WHERE id = (SELECT product_id FROM listings WHERE id = $1)`, id)
	for _, p := range []string{salePagesRoot, under, mobile} {
		page, err := seo.Render(ctx, p)
		if err != nil {
			t.Fatal(err)
		}
		for _, secret := range []string{"Saleco", "2,140", "<td>Go</td>"} {
			if strings.Contains(page.HTML, secret) {
				t.Errorf("%s shows %q, which the NDA hides", p, secret)
			}
		}
	}

	// A listing kept out of search doesn't keep a page in it.
	setSetting(t, pool, "search_hidden_listings", `["`+id.String()+`"]`)
	check("only a hidden listing", map[string]bool{salePagesRoot: false, under: false, mobile: false, "/c/finance": false})

	if bad, err := seo.Render(ctx, salePagesRoot+"/nope"); err != nil || bad.Status != 404 {
		t.Errorf("an unknown list: %v %d, want 404", err, bad.Status)
	}
}

func TestSaleRowTexts(t *testing.T) {
	bid, mrr := int64(700_00), int64(50_00)
	auction := models.ListingSummary{AskingPriceCents: 500_00, Currency: "USD", Stage: models.StagePostRevenue, Auction: &models.AuctionSummary{}}
	if got := salePriceText(auction); got != "$500 (starting bid)" {
		t.Error(got)
	}
	auction.Auction.CurrentBidCents = &bid
	if got := salePriceText(auction); got != "$700 (current bid)" {
		t.Error(got)
	}
	if got := saleRevenueText(auction); got != "See listing" {
		t.Error(got)
	}
	auction.MRRCents = &mrr
	if got := saleRevenueText(auction); got != "$50 MRR" {
		t.Error(got)
	}
	if got := saleRevenueText(models.ListingSummary{Stage: models.StagePreRevenue}); got != "None yet" {
		t.Error(got)
	}
}
