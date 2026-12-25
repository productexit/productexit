package service

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/productexit/productexit/server/internal/valuation"
)

func readWeb(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile("../../../clients/web/" + path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// The app replaces the server's text when it starts, so both must say the same.
func TestPageCopyMatchesTheApp(t *testing.T) {
	app := readWeb(t, "src/lib/page-copy.ts")
	want := []string{"'" + aboutIntro + "'", "'" + aboutChecksIntro + "'", "'" + valuationMethod + "'", "'" + valuationExample + "'", "'" + valuationCaveat + "'"}
	for _, s := range append([]copySection{aboutLimits}, aboutSections...) {
		want = append(want, "heading: '"+s.heading+"', body: '"+s.body+"'")
	}
	facts := append(append(append([]copyFact{}, aboutChecks...), valuationFactors...), soldReading...)
	for _, f := range facts {
		want = append(want, "label: '"+f.label+"', text: '"+f.text+"'")
	}
	for _, w := range want {
		if !strings.Contains(app, w) {
			t.Errorf("page-copy.ts lacks %s", w)
		}
	}
	if got := strings.Count(app, "label: '"); got != len(facts) {
		t.Errorf("page-copy.ts has %d facts, the server %d", got, len(facts))
	}
	accounts := readWeb(t, "src/lib/social-accounts.ts")
	for _, url := range socialAccounts {
		if !strings.Contains(accounts, "url: '"+url+"'") {
			t.Errorf("social-accounts.ts lacks %s", url)
		}
	}
	if got := strings.Count(accounts, "url: '"); got != len(socialAccounts) {
		t.Errorf("social-accounts.ts has %d accounts, the server %d", got, len(socialAccounts))
	}
	if !strings.Contains(readWeb(t, "src/lib/positioning.ts"), "COMPANY_LEGAL_NAME = '"+companyLegalName+"'") {
		t.Error("positioning.ts names another company")
	}
}

// The example and the thresholds in the copy are what the calculator does.
func TestValuationCopyMatchesTheModel(t *testing.T) {
	c := valuation.DefaultCoefficients()
	res := valuation.ModelV1(c, valuation.Inputs{MRRCents: 5_000_00, TTMRevenueCents: 60_000_00, GrowthBps: 3000, MonthlyChurnBps: 300,
		ProfitMarginBps: 5000, AgeMonths: 24, OwnerHours: 15, TopCustomerBps: 1500})
	if res.BaseMultiple != 3 || res.MultipleRevenue != 3.58 || res.MidCents != 214_800_00 || res.LowCents != 171_840_00 || res.HighCents != 268_500_00 {
		t.Errorf("the worked example is now %+v", res)
	}
	if c.ChurnLowBps != 200 || c.ChurnMidBps != 500 || c.MarginHighBps != 4000 || c.MarginLowBps != 1000 || c.AgeOldMonths != 36 ||
		c.AgeYoungMonths != 12 || c.HoursLow != 10 || c.HoursHigh != 40 || c.ConcMidBps != 2000 {
		t.Error("valuationFactors quotes thresholds the model no longer uses")
	}
}

func TestSEOPageText(t *testing.T) {
	pool := newTestPool(t)
	seo := newSEO(t, pool)
	setSetting(t, pool, "success_fee_bps", `350`)
	for path, wants := range map[string][]string{
		"/about": {"<title>About Product Exit", "run by Lextures LLC", "normally 3.5% of the sale price", `"@type":"Organization"`,
			"https://x.com/Product_Exit", `rel="canonical" href="https://productexit.test/about"`},
		"/pricing":   {"<th>Watchlist</th>", "<h2>Get Pro</h2>", "normally 3.5% of the sale price"},
		"/valuation": {"3.58 times", "<li>Churn: "},
		"/sold":      {"How to read these figures", "<li>Medians: "},
		"/":          {`"@type":"WebSite"`, `"@type":"Organization"`, `<a href="/about">`},
	} {
		page, err := seo.Render(context.Background(), path)
		if err != nil || page.Status != 200 || strings.Contains(page.HTML, "noindex") {
			t.Fatalf("%s: %v %d", path, err, page.Status)
		}
		for _, want := range wants {
			if !strings.Contains(page.HTML, want) {
				t.Errorf("%s lacks %q in\n%s", path, want, page.HTML)
			}
		}
	}
	static, err := seo.Sitemap(context.Background(), "static")
	if err != nil || !strings.Contains(static, "<loc>https://productexit.test/about</loc>") {
		t.Errorf("the static sitemap lacks /about: %v", err)
	}
}
