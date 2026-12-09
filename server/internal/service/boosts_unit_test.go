package service

import (
	"bytes"
	"errors"
	"image/png"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

func TestBoostRefundTable(t *testing.T) {
	base := boostMoney{PriceCents: 29_900, MediaBudgetCents: 20_000, SpendCents: 12_345, Reach: 5_000, MinReach: 8_000}
	unspent := boostMoney{PriceCents: 29_900, MediaBudgetCents: 20_000}
	unknown := boostMoney{PriceCents: 29_900, MediaBudgetCents: 20_000, SpendUnknown: true}
	for _, c := range []struct {
		name  string
		cause string
		m     boostMoney
		want  int64
	}{
		// Full, when nothing was spent.
		{"seller cancelled before running", boostCauseSellerCancelled, unspent, 29_900},
		{"rejected by staff or Meta", boostCauseRejected, unspent, 29_900},
		{"never started", boostCauseNotStarted, unspent, 29_900},
		{"listing unavailable before start", boostCauseUnavailable, unspent, 29_900},
		{"staff cancelled before start", boostCauseStaffCancelled, unspent, 29_900},
		{"comped boost refunds nothing", boostCauseRejected, boostMoney{MediaBudgetCents: 20_000}, 0},
		// Unspent media when something was, or may have been, spent.
		{"cancelled after Meta spent", boostCauseSellerCancelled, base, 7_655},
		{"cancelled after impressions", boostCauseStaffCancelled, boostMoney{PriceCents: 29_900, MediaBudgetCents: 20_000, Impressions: 3}, 20_000},
		{"cancelled before Meta's final figures", boostCauseSellerCancelled, unknown, 20_000},
		{"rejected before Meta's final figures", boostCauseRejected, unknown, 20_000},
		// Never more than was paid.
		{"comped boost: no unspent media either", boostCauseSold, boostMoney{MediaBudgetCents: 20_000}, 0},
		{"comped boost: no reach shortfall", boostCauseCompleted, boostMoney{MediaBudgetCents: 20_000, MinReach: 8_000}, 0},
		{"discounted: full refund is what was paid", boostCauseSellerCancelled, boostMoney{PriceCents: 14_950, MediaBudgetCents: 20_000}, 14_950},
		{"discounted: unspent media capped at the price", boostCauseSold, boostMoney{PriceCents: 14_950, MediaBudgetCents: 20_000, SpendCents: 1_000}, 14_950},
		{"discounted: reach shortfall capped at the price", boostCauseCompleted, boostMoney{PriceCents: 5_000, MediaBudgetCents: 20_000, MinReach: 8_000}, 5_000},
		{"revoked", boostCauseRevoked, base, 0},
		{"Meta rejected it after it ran", boostCausePlatformRejected, base, 7_655},
		// None.
		{"removed by moderation", boostCauseRemoved, base, 0},
		{"seller suspended", boostCauseSuspended, base, 0},
		{"already refunded", boostCauseRefunded, base, 0},
		{"unknown cause", "something", base, 0},
		// Unspent media.
		{"sold early", boostCauseSold, base, 20_000 - 12_345},
		{"ended early", boostCauseListingEnded, base, 7_655},
		{"staff ended early", boostCauseStaffEnded, base, 7_655},
		{"overspent: never negative", boostCauseSold, boostMoney{PriceCents: 29_900, MediaBudgetCents: 20_000, SpendCents: 20_400}, 0},
		{"nothing spent", boostCauseSold, boostMoney{PriceCents: 29_900, MediaBudgetCents: 20_000}, 20_000},
		// Reach shortfall: media x (1 - reach/min), rounded down.
		{"short of reach", boostCauseCompleted, base, 20_000 * 3_000 / 8_000}, // 7,500
		{"zero reach refunds the whole media budget", boostCauseCompleted, boostMoney{PriceCents: 29_900, MediaBudgetCents: 20_000, MinReach: 8_000}, 20_000},
		{"met reach", boostCauseCompleted, boostMoney{MediaBudgetCents: 20_000, Reach: 8_000, MinReach: 8_000}, 0},
		{"beat reach", boostCauseCompleted, boostMoney{MediaBudgetCents: 20_000, Reach: 50_000, MinReach: 8_000}, 0},
		{"no reach promise", boostCauseCompleted, boostMoney{MediaBudgetCents: 20_000, Reach: 0, MinReach: 0}, 0},
		// 42,000 x (18,000 - 7,001) / 18,000 = 25,664.33... -> 25,664
		{"rounds down to the cent", boostCauseCompleted, boostMoney{PriceCents: 59_900, MediaBudgetCents: 42_000, Reach: 7_001, MinReach: 18_000}, 25_664},
		// 1 x (3 - 1) / 3 = 0.66 -> 0
		{"rounds a fraction of a cent down", boostCauseCompleted, boostMoney{PriceCents: 100, MediaBudgetCents: 1, Reach: 1, MinReach: 3}, 0},
		{"one person short", boostCauseCompleted, boostMoney{PriceCents: 29_900, MediaBudgetCents: 20_000, Reach: 7_999, MinReach: 8_000}, 2},
	} {
		if got := boostRefundCents(c.cause, c.m); got != c.want {
			t.Errorf("%s: refund = %d, want %d", c.name, got, c.want)
		}
	}
}

func TestBoostTransitions(t *testing.T) {
	allowed := map[string][]string{
		models.BoostPendingApproval:  {models.BoostChangesRequested, models.BoostApproved, models.BoostRejected, models.BoostNeedsRefund, models.BoostCancelled},
		models.BoostChangesRequested: {models.BoostPendingApproval, models.BoostRejected, models.BoostNeedsRefund, models.BoostCancelled},
		// A launch that finds the listing under offer pauses it.
		models.BoostApproved: {models.BoostScheduled, models.BoostRunning, models.BoostPaused, models.BoostPendingApproval, models.BoostRejected, models.BoostNeedsRefund, models.BoostCancelled},
		// Past its start before the scheduler flipped it, a scheduled boost has run.
		models.BoostScheduled: {models.BoostRunning, models.BoostPaused, models.BoostCompleted, models.BoostRejected, models.BoostNeedsRefund, models.BoostCancelled},
		// Phase C: Meta can disapprove an ad that already ran, and staff retry once.
		models.BoostRunning:  {models.BoostPaused, models.BoostCompleted, models.BoostCancelled, models.BoostRejected},
		models.BoostPaused:   {models.BoostRunning, models.BoostScheduled, models.BoostCompleted, models.BoostCancelled, models.BoostRejected},
		models.BoostRejected: {models.BoostApproved},
	}
	all := []string{models.BoostPendingApproval, models.BoostChangesRequested, models.BoostApproved, models.BoostScheduled,
		models.BoostRunning, models.BoostPaused, models.BoostCompleted, models.BoostCancelled, models.BoostRejected, models.BoostNeedsRefund}
	for _, from := range all {
		for _, to := range all {
			want := false
			for _, ok := range allowed[from] {
				want = want || ok == to
			}
			if got := boostMoveAllowed(from, to); got != want {
				t.Errorf("%s -> %s: allowed = %v, want %v", from, to, got, want)
			}
		}
	}
	// A sample of moves that must never happen.
	for _, m := range [][2]string{
		{models.BoostPendingApproval, models.BoostRunning}, {models.BoostRejected, models.BoostRunning},
		{models.BoostRunning, models.BoostNeedsRefund}, {models.BoostCompleted, models.BoostRunning},
		{models.BoostCancelled, models.BoostPendingApproval}, {models.BoostNeedsRefund, models.BoostPendingApproval},
		{models.BoostRejected, models.BoostPendingApproval}, {models.BoostChangesRequested, models.BoostApproved},
	} {
		if boostMoveAllowed(m[0], m[1]) {
			t.Errorf("%s -> %s must be refused", m[0], m[1])
		}
	}
}

// TestBoostEndsAreAlwaysAllowed: a sale, an auction close, a removal or a
// dispute ends a listing's boost inside its own transaction, so ending must
// never be refused, whatever state the boost is in.
func TestBoostEndsAreAlwaysAllowed(t *testing.T) {
	now := time.Now()
	past := now.Add(-time.Hour)
	future := now.Add(time.Hour)
	for _, status := range models.BoostActiveStatuses {
		for _, start := range []*time.Time{nil, &past, &future} {
			for _, cause := range []string{boostCauseSold, boostCauseListingEnded, boostCauseRemoved, boostCauseSuspended,
				boostCauseStaffEnded, boostCauseRevoked, boostCauseCompleted} {
				b := repos.BoostRow{Status: status, StartsAt: start, External: map[string]any{}}
				if status == models.BoostPaused {
					b.PausedAt = &past
				}
				to := endBoost(&b, cause, now)
				if !boostMoveAllowed(status, to) {
					t.Errorf("%s (start %v) ending for %s goes to %s: not allowed", status, start, cause, to)
				}
			}
		}
	}
}

func boostDetail() models.ListingDetail {
	mrr := int64(214_000)
	d := models.ListingDetail{
		ID: uuid.New(), Name: "Mysteryco", Tagline: "Quiet billing tool for indie SaaS founders", Category: "finance",
		Stage: models.StagePostRevenue, AskingPriceCents: 6_400_000, Currency: "USD", LogoURL: "/api/v1/logos/x",
		Description: "Detailed secret sauce", TechStack: []string{"Elixir"}, Path: "/listings/mysteryco-12345678",
		Verifications: []models.Verification{{Kind: models.VerificationRevenue, Status: "passed"}},
	}
	d.Metrics.MRRCents = &mrr
	d.Metrics.RevenueSource = "stripe"
	return d
}

func TestBoostCopyFromTheMaskedView(t *testing.T) {
	d := boostDetail()
	c := newBoostCreative(d, 1)
	if c.Copy.Headline != "Mysteryco" || c.Copy.Description != "Verified revenue" ||
		!strings.Contains(c.Copy.PrimaryText, "Asking $64,000") || !strings.Contains(c.Copy.PrimaryText, "Verified MRR $2,140") {
		t.Fatalf("copy = %+v", c.Copy)
	}
	if strings.Join(c.Shown, ",") != "identity,financials" || c.ContentHash == "" || c.Generated != c.Copy {
		t.Fatalf("creative = %+v", c)
	}

	// Unverified revenue never reaches an ad (rule 3).
	d.Verifications = nil
	c = newBoostCreative(d, 1)
	if strings.Contains(c.Copy.PrimaryText, "MRR") || c.Copy.Description != boostFallbackDescription || c.Inputs.MRRText != "" {
		t.Fatalf("unverified revenue in copy: %+v", c.Copy)
	}

	// Verified revenue, but the newest month is one the seller typed: no
	// "Verified MRR" figure (the claim needs the connector's number).
	d = boostDetail()
	d.Metrics.RevenueSource = "self_reported"
	c = newBoostCreative(d, 1)
	if c.Inputs.MRRText != "" || strings.Contains(c.Copy.PrimaryText, "MRR") || c.Inputs.RevenueSource != "self_reported" {
		t.Fatalf("seller-typed MRR labelled verified: %+v", c.Inputs)
	}

	// Identity hidden: the generic phrase, no logo; financials hidden: no figure.
	d = boostDetail()
	d.NDASettings = models.NDASettings{Mode: "builtin", Hidden: []string{models.NDASectionIdentity, models.NDASectionFinancials}}
	d.NDASettings.MaskDetail(&d)
	c = newBoostCreative(d, 1)
	if c.Copy.Headline != "A SaaS business in Finance" || c.Inputs.ShowLogo || c.Inputs.MRRText != "" ||
		c.Copy.Description != boostFallbackDescription || len(c.Shown) != 0 {
		t.Fatalf("masked creative = %+v", c)
	}

	// Limits hold whatever the input.
	d = boostDetail()
	d.Name = strings.Repeat("Longname ", 20)
	d.Tagline = strings.Repeat("A very long tagline that goes on. ", 20)
	d.ListingType = models.ListingTypeAuction
	c = newBoostCreative(d, 1)
	if utf8.RuneCountInString(c.Copy.Headline) > models.BoostHeadlineMax || utf8.RuneCountInString(c.Copy.PrimaryText) > models.BoostPrimaryTextMax ||
		utf8.RuneCountInString(c.Copy.Description) > models.BoostDescriptionMax {
		t.Fatalf("over the limits: %+v", c.Copy)
	}
	if !strings.Contains(c.Copy.PrimaryText, "Starting bid $64,000") || !strings.HasSuffix(c.Copy.Headline, "…") {
		t.Fatalf("auction copy = %+v", c.Copy)
	}
	for _, never := range []string{"Detailed secret sauce", "Elixir"} {
		if strings.Contains(c.Copy.PrimaryText+c.Copy.Headline, never) {
			t.Fatalf("%q must never be in an ad", never)
		}
	}
}

func TestCheckAdText(t *testing.T) {
	gen := "Acme.io"
	for _, c := range []struct {
		in, want string
		ok       bool
	}{
		{"  A tidy   billing tool \u202e ", "A tidy billing tool", true},
		{"Acme.io", "Acme.io", true}, // the generated text, even though it looks like a domain
		{"Visit acme.io today", "", false},
		{"See https://example.com", "", false},
		{"www dot acme", "", false},
		{"Mail me: sam@example.com", "", false},
		{"Mail me: sam (at) example.com", "", false},
		{"Call +1 (555) 123-4567", "", false},
		{"Call 555 123 4567", "", false},
		{"Asking $64,000 with 1,200 users", "Asking $64,000 with 1,200 users", true},
		{"<b>bold</b>", "", false},
		{"", "", false},
		{strings.Repeat("x", 41), "", false},
		// Obfuscated contact details are caught.
		{"john at gmail dot com", "", false},
		{"john @ gmail . com", "", false},
		{"see example dot com", "", false},
		{"see example(dot)com", "", false},
		{"see example . com", "", false},
		{"see example\u200b.com", "", false},
		{"see ｅｘａｍｐｌｅ．ｃｏｍ", "", false},
		{"see example。com", "", false},
		{"call ５５５１２３４５６７", "", false},
		{"call 5551234", "", false},
		{"mail john＠example．com", "", false},
		// Ordinary copy is not.
		{"Built at scale", "Built at scale", true},
		{"24/7 support", "24/7 support", true},
		{"v2.0 shipped", "v2.0 shipped", true},
		{"Asking $250,000", "Asking $250,000", true},
		{"Polka dot design", "Polka dot design", true},
		{"Fast. Net promoter 70", "Fast. Net promoter 70", true},
		{"Zero\u200bwidth", "Zerowidth", true},
	} {
		got, err := checkAdText("Text", c.in, gen, models.BoostHeadlineMax)
		if c.ok && (err != nil || got != c.want) {
			t.Errorf("%q: got %q, %v; want %q", c.in, got, err, c.want)
		}
		if !c.ok {
			var ae *apierr.Error
			if err == nil || !errors.As(err, &ae) || ae.Code != "VALIDATION_FAILED" {
				t.Errorf("%q: should be refused, got %q, %v", c.in, got, err)
			}
		}
	}
}

func TestCheckAdTextClaims(t *testing.T) {
	unverified := adTextRules{generated: "gen", priceText: "$64,000", revenueAllowed: false}
	verified := adTextRules{generated: "gen", priceText: "$64,000", revenueAllowed: true}
	hidden := adTextRules{generated: "gen", priceText: "$64,000", revenueAllowed: true, hiddenName: "Mysteryco"}
	for _, c := range []struct {
		in    string
		rules adTextRules
		ok    bool
	}{
		{"Asking $64,000", unverified, true},
		{"Asking $ 64,000", unverified, true},
		{"Makes $5k a month", unverified, false},
		{"MRR growing fast", unverified, false},
		{"Profitable since day one", unverified, false},
		{"Revenue up 3x", unverified, false},
		{"Earns 2,000 dollars", unverified, false},
		{"Built at scale", unverified, true},
		{"24/7 support", unverified, true},
		{"Makes $5k a month", verified, true},
		{"MRR growing fast", verified, true},
		{"Mysteryco for sale", hidden, false},
		{"MYSTERYCO for sale", hidden, false},
		{"ＭＹＳＴＥＲＹＣＯ for sale", hidden, false},
		{"Mysterycoin for sale", hidden, true}, // a longer word
		{"A quiet billing tool", hidden, true},
		{"gen", unverified, true}, // the generated text always passes
	} {
		_, err := checkAdTextWith("Text", c.in, models.BoostPrimaryTextMax, c.rules)
		if c.ok != (err == nil) {
			t.Errorf("%q (%+v): err = %v, want ok=%v", c.in, c.rules, err, c.ok)
		}
	}
	// Staff edits aren't refused, but the admin page flags the same claims.
	cr := models.BoostCreative{Inputs: models.BoostCreativeInputs{PriceText: "$64,000"},
		Copy: models.BoostCopy{Headline: "Mysteryco", PrimaryText: "Makes $5k MRR"}, Generated: models.BoostCopy{Headline: "A SaaS business"}}
	if w := adCopyWarnings(cr, "Mysteryco"); len(w) != 2 {
		t.Fatalf("warnings = %v", w)
	}
}

func TestRenderAdCreativeFormats(t *testing.T) {
	in, _ := boostInputs(boostDetail())
	for _, f := range models.BoostFormats {
		b, err := renderAdCreative(in, nil, f)
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		img, err := png.Decode(bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		w, h, _ := adSize(f)
		if img.Bounds().Dx() != w || img.Bounds().Dy() != h {
			t.Errorf("%s: %v, want %dx%d", f, img.Bounds(), w, h)
		}
	}
	if w, h, _ := adSize(models.BoostFormatSquare); w != 1080 || h != 1080 {
		t.Error("square")
	}
	if w, h, _ := adSize(models.BoostFormatVertical); w != 1080 || h != 1920 {
		t.Error("vertical")
	}
	if w, h, _ := adSize(models.BoostFormatLandscape); w != 1200 || h != 628 {
		t.Error("landscape")
	}
	if _, err := renderAdCreative(in, nil, "banner"); err == nil {
		t.Error("an unknown format must fail")
	}
}

func TestParseAdsManagerCSV(t *testing.T) {
	days, err := ParseAdsManagerCSV("Reporting starts,Reporting ends,Reach,Impressions,Link clicks,Clicks (all),Amount spent (USD)\n" +
		"2026-03-02,2026-03-02,\"1,204\",3010,41,60,28.57\n2026-03-03,2026-03-03,980,2500,33,50,$30\n")
	if err != nil || len(days) != 2 {
		t.Fatalf("%v %v", days, err)
	}
	if d := days[0]; d.Day != "2026-03-02" || d.Reach != 1204 || d.Impressions != 3010 || d.Clicks != 41 || d.SpendCents != 2857 {
		t.Fatalf("row = %+v", d)
	}
	if days[1].SpendCents != 3000 {
		t.Fatalf("spend = %d", days[1].SpendCents)
	}
	bare, err := ParseAdsManagerCSV("2026-03-04,100,90,3,1.5")
	if err != nil || bare[0].Impressions != 100 || bare[0].Reach != 90 || bare[0].SpendCents != 150 {
		t.Fatalf("bare = %+v %v", bare, err)
	}
	for _, bad := range []string{"", "Day,Impressions\n2026-03-04,1", "2026-03-04,x,1,1,1", "2026-03-04,1,1,1,-2"} {
		if _, err := ParseAdsManagerCSV(bad); err == nil {
			t.Errorf("%q should fail", bad)
		}
	}
	for in, want := range map[string]int64{"198.4": 19840, "$1,234.56": 123456, "200": 20000, ".5": 50, "0.129": 12} {
		if got, err := decimalCents(in); err != nil || got != want {
			t.Errorf("decimalCents(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
}

func TestBoostLandingURLAndSurveyToken(t *testing.T) {
	id := uuid.MustParse("1234abcd-0000-4000-8000-000000000001")
	got := boostLandingURL("https://productexit.test", "/listings/saas-business-20000000", id)
	if got != "https://productexit.test/listings/saas-business-20000000?src=boost&utm_source=meta&utm_medium=paid_social&utm_campaign=boost-1234abcd" {
		t.Fatalf("landing = %s", got)
	}
	if ClassifySource("boost", "https://l.facebook.com/", "productexit.test") != models.ViewSourcePaid {
		t.Fatal("the landing URL's src must count as paid")
	}
	s := NewBoostService(nil, nil, &ListingService{}, nil, "https://productexit.test", []byte("secret"))
	tok := s.SurveyToken(id, "yes")
	if gotID, answer, err := s.ParseSurvey(tok); err != nil || gotID != id || answer != "yes" {
		t.Fatalf("parse = %v %s %v", gotID, answer, err)
	}
	// A token for "yes" can't be edited into "no", and another key can't sign one.
	forged := strings.Replace(tok, tok[:strings.Index(tok, ".")], s.SurveyToken(id, "no")[:strings.Index(s.SurveyToken(id, "no"), ".")], 1)
	other := NewBoostService(nil, nil, &ListingService{}, nil, "", []byte("other"))
	for _, bad := range []string{forged, other.SurveyToken(id, "yes"), "", "x.y", tok + "x"} {
		if _, _, err := s.ParseSurvey(bad); err == nil {
			t.Errorf("forged token %q accepted", bad)
		}
	}
	if !strings.HasPrefix(s.SurveyURL(id, "no"), "https://productexit.test/api/v1/boosts/survey?token=") {
		t.Fatal(s.SurveyURL(id, "no"))
	}
}

func TestBoostResumeExtendsByPausedTime(t *testing.T) {
	now := time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC)
	start, end, paused := now.AddDate(0, 0, -5), now.AddDate(0, 0, 2), now.Add(-36*time.Hour)
	b := repos.BoostRow{Status: models.BoostPaused, PauseReason: models.BoostPauseUnderOffer, StartsAt: &start, EndsAt: &end,
		PausedAt: &paused, External: map[string]any{}}
	if to := resumeBoost(&b, now); to != models.BoostRunning {
		t.Fatalf("to = %s", to)
	}
	if b.PausedSeconds != 36*3600 || !b.EndsAt.Equal(end.Add(36*time.Hour)) || b.External["desired_status"] != "active" {
		t.Fatalf("after resume: %+v", b)
	}
	// Paused before its start date: only the time after the start counts.
	start2, end2, paused2 := now.Add(-12*time.Hour), now.AddDate(0, 0, 7), now.AddDate(0, 0, -2)
	b2 := repos.BoostRow{Status: models.BoostPaused, StartsAt: &start2, EndsAt: &end2, PausedAt: &paused2, External: map[string]any{}}
	resumeBoost(&b2, now)
	if b2.PausedSeconds != 12*3600 {
		t.Fatalf("paused seconds = %d", b2.PausedSeconds)
	}
	// Resumed before the start date: back to scheduled, end unchanged.
	future, end3, paused3 := now.Add(24*time.Hour), now.AddDate(0, 0, 8), now.Add(-time.Hour)
	b3 := repos.BoostRow{Status: models.BoostPaused, StartsAt: &future, EndsAt: &end3, PausedAt: &paused3, External: map[string]any{}}
	if to := resumeBoost(&b3, now); to != models.BoostScheduled || b3.PausedSeconds != 0 || !b3.EndsAt.Equal(end3) {
		t.Fatalf("early resume: %s %+v", to, b3)
	}
}

// A "Verified MRR" figure the fresh view no longer supports (a newer month
// the seller typed) counts as the mask tightening, even with the revenue
// verification still passed.
func TestMaskTightenedWhenMRRClaimGoes(t *testing.T) {
	d := boostDetail()
	old := newBoostCreative(d, 1)
	d.Metrics.RevenueSource = "self_reported"
	fresh := newBoostCreative(d, 2)
	if old.Inputs.MRRText == "" || fresh.Inputs.MRRText != "" || !maskTightened(old, fresh, d) {
		t.Fatalf("old %q fresh %q", old.Inputs.MRRText, fresh.Inputs.MRRText)
	}
	d = boostDetail()
	d.Tagline = "A new tagline"
	if maskTightened(old, newBoostCreative(d, 2), d) {
		t.Fatal("a plain edit tightened the mask")
	}
}
