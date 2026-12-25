package service

import (
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/migrations"
)

const (
	legalMigration = "056_legal_drafts_and_fees.sql"
	// feesMigration holds the newest fees text, loaded as a draft (listing boosts).
	feesMigration = "087_fees_boosts.sql"
)

var (
	markdownBodyRE = regexp.MustCompile(`(?s)\$md\$(.*?)\$md\$`)
	placeholderRE  = regexp.MustCompile(`\{\{([^}]*)\}\}`)
)

func legalMigrationSQL(t *testing.T) string {
	t.Helper()
	return migrationSQL(t, legalMigration)
}

func migrationSQL(t *testing.T, name string) string {
	t.Helper()
	raw, err := migrations.FS.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func placeholdersIn(body string) map[string]bool {
	used := map[string]bool{}
	for _, m := range placeholderRE.FindAllStringSubmatch(body, -1) {
		used[m[1]] = true
	}
	return used
}

func TestFormatPrice(t *testing.T) {
	for _, c := range []struct {
		amount   int64
		currency string
		want     string
	}{
		{4900, "usd", "USD 49"},
		{950, "eur", "EUR 9.50"},
		{5, "gbp", "GBP 0.05"},
		{123456789, "usd", "USD 1,234,567.89"},
		{25_000_000, "usd", "USD 250,000"},
		{500, "jpy", "JPY 500"},
		{1500, "kwd", "KWD 1.500"},
		{1005, "bhd", "BHD 1.005"},
	} {
		if got := formatPrice(c.amount, c.currency); got != c.want {
			t.Errorf("formatPrice(%d, %q) = %q, want %q", c.amount, c.currency, got, c.want)
		}
	}
}

func TestBpsPercent(t *testing.T) {
	for bps, want := range map[int]string{0: "0%", 5: "0.05%", 350: "3.5%", 500: "5%", 725: "7.25%", 2000: "20%"} {
		if got := bpsPercent(bps); got != want {
			t.Errorf("bpsPercent(%d) = %q, want %q", bps, got, want)
		}
	}
}

func TestEscapeMarkdown(t *testing.T) {
	got := escapeMarkdown("Pro [click](http://x) **now**\n# {{success_fee_percent}}")
	want := `Pro \[click\](http://x) \*\*now\*\* \# \{\{success\_fee\_percent\}\}`
	if got != want {
		t.Fatalf("got %q", got)
	}
}

// Every placeholder the shipped documents use must be one the service fills,
// the newest fees text uses all of them (every paid product is on the page),
// and the counsel drafts use none, so their text can't change after publishing.
func TestLegalMigrationPlaceholders(t *testing.T) {
	bodies := markdownBodyRE.FindAllStringSubmatch(legalMigrationSQL(t), -1)
	if len(bodies) != 4 {
		t.Fatalf("expected the fees page and three drafts, got %d bodies", len(bodies))
	}
	shipped := placeholdersIn(bodies[0][1])
	for name := range shipped {
		if legalPlaceholders[name] == nil {
			t.Errorf("the 056 fees page uses an unknown placeholder %q", name)
		}
	}
	latest := markdownBodyRE.FindAllStringSubmatch(migrationSQL(t, feesMigration), -1)
	if len(latest) != 1 {
		t.Fatalf("%s: expected one fees body, got %d", feesMigration, len(latest))
	}
	used := placeholdersIn(latest[0][1])
	for name := range used {
		if legalPlaceholders[name] == nil {
			t.Errorf("the fees page uses an unknown placeholder %q", name)
		}
	}
	for name := range legalPlaceholders {
		if !used[name] {
			t.Errorf("the newest fees page (%s) doesn't use %q", feesMigration, name)
		}
	}
	for name := range shipped {
		if !used[name] {
			t.Errorf("the newest fees page dropped %q", name)
		}
	}
	if found := legalBlanks(latest[0][1]); len(found) > 0 {
		t.Errorf("the fees draft has counsel blanks, so it can't be published: %v", found)
	}
	if days := strconv.Itoa(int(teamInviteTTL / (24 * time.Hour))); !strings.Contains(latest[0][1], "expires after "+days+" days") {
		t.Errorf("the fees page must give the team invitation lifetime (%s days)", days)
	}
	for _, draft := range bodies[1:] {
		if strings.Contains(draft[1], "{{") {
			t.Error("a counsel draft uses a live placeholder")
		}
		if !strings.Contains(draft[1], "DRAFT FOR LEGAL REVIEW") || !strings.Contains(draft[1], "[COMPANY LEGAL NAME]") {
			t.Error("a counsel draft must say it is a draft and leave the company name open")
		}
	}
}

// legalDraftsMigration holds the complete drafts of the Terms, Privacy Policy
// and Acceptable Use Policy (L-1).
const legalDraftsMigration = "076_legal_full_drafts.sql"

// legalDraftBlanks are the facts the repo doesn't hold. They are the only
// blanks the 076 drafts may leave; everything else is finished text.
var legalDraftBlanks = map[string]bool{
	"[COMPANY LEGAL NAME]":                 true,
	"[ENTITY TYPE AND PLACE OF FORMATION]": true,
	"[REGISTERED ADDRESS]":                 true,
	"[GOVERNING LAW]":                      true,
	"[ARBITRATION VENUE]":                  true,
	"[EU AND UK REPRESENTATIVE]":           true,
	"[DATABASE HOSTING PROVIDER]":          true,
}

func TestLegalDraftsMigration(t *testing.T) {
	raw, err := migrations.FS.ReadFile(legalDraftsMigration)
	if err != nil {
		t.Fatal(err)
	}
	bodies := regexp.MustCompile(`(?s)\('([a-z_]+)', \$md\$(.*?)\$md\$`).FindAllStringSubmatch(string(raw), -1)
	kinds := []string{}
	for _, b := range bodies {
		kinds = append(kinds, b[1])
		body := b[2]
		if !models.Valid(b[1], models.LegalKinds) {
			t.Errorf("unknown kind %q", b[1])
		}
		// The draft note keeps it from being published as is.
		if err := legalPublishCheck(body); err == nil || !slices.Contains(err.Missing, "the DRAFT FOR LEGAL REVIEW note") {
			t.Errorf("%s: the draft note must block publishing: %v", b[1], err)
		}
		// Without the note, only the unknown facts are left.
		withoutNote := regexp.MustCompile(`(?m)^> \*\*DRAFT.*$`).ReplaceAllString(body, "")
		if err := legalPublishCheck(withoutNote); err != nil {
			for _, m := range err.Missing {
				if !legalDraftBlanks[m] {
					t.Errorf("%s: unexpected blank or placeholder %s", b[1], m)
				}
			}
		}
		// With the facts filled in too, it would publish.
		filled := withoutNote
		for blank := range legalDraftBlanks {
			filled = strings.ReplaceAll(filled, blank, "Filled")
		}
		if err := legalPublishCheck(filled); err != nil {
			t.Errorf("%s: filled draft refused: %v", b[1], err)
		}
		if b[1] == "privacy" && strings.Contains(body, "\"ref\"") {
			t.Error("the privacy draft must not describe a ref cookie (L-7 removed it)")
		}
	}
	if strings.Join(kinds, ",") != "terms,privacy,acceptable_use" {
		t.Fatalf("drafts = %v", kinds)
	}
	// The terms quote the live fee settings rather than a number.
	if !strings.Contains(bodies[0][2], "{{success_fee_percent}}") || !strings.Contains(bodies[0][2], "{{escrow_fee_payer}}") {
		t.Error("the terms must use the fee placeholders")
	}
	for _, provider := range []string{"Stripe", "Escrow.com", "Checkr", "GitHub", "Paddle", "Lemon Squeezy", "Plausible",
		"Cloudflare", "Turnstile", "R2", "Sentry", "Resend", "Have I Been Pwned", "[DATABASE HOSTING PROVIDER]"} {
		if !strings.Contains(bodies[1][2], provider) {
			t.Errorf("the privacy draft doesn't name %s", provider)
		}
	}
}

// TestDodoLegalDraftsMigration checks that migration 094's replacements each
// match the 076 drafts, so every list of revenue providers names Dodo Payments.
func TestDodoLegalDraftsMigration(t *testing.T) {
	drafts, err := migrations.FS.ReadFile(legalDraftsMigration)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := migrations.FS.ReadFile("094_dodo_payments_source.sql")
	if err != nil {
		t.Fatal(err)
	}
	pairs := regexp.MustCompile(`'([^']*Lemon Squeezy[^']*)',\s*'([^']*Dodo Payments[^']*)'\)`).FindAllStringSubmatch(string(raw), -1)
	if len(pairs) != 5 {
		t.Fatalf("found %d replacements, want 5", len(pairs))
	}
	body := string(drafts)
	for _, p := range pairs {
		if n := strings.Count(body, p[1]); n != 1 {
			t.Errorf("%q appears %d times in the 076 drafts, want 1", p[1], n)
		}
		body = strings.Replace(body, p[1], p[2], 1)
	}
	for _, b := range regexp.MustCompile(`(?s)\('([a-z_]+)', \$md\$(.*?)\$md\$`).FindAllStringSubmatch(body, -1) {
		if b[1] != "acceptable_use" && strings.Contains(b[2], "Lemon Squeezy") && !strings.Contains(b[2], "Dodo Payments") {
			t.Errorf("%s draft names Lemon Squeezy but not Dodo Payments", b[1])
		}
		if b[1] == "privacy" && strings.Count(b[2], "Dodo Payments") != 2 {
			t.Errorf("privacy draft names Dodo Payments %d times, want 2", strings.Count(b[2], "Dodo Payments"))
		}
	}
}

// TestLegalCompleteTextMigration checks migration 095, the first complete
// Terms, Privacy Policy and Acceptable Use text (098, 100 and 103 build on it): nothing but the draft note may stop
// an admin from publishing it, and it describes the product as it runs.
func TestLegalCompleteTextMigration(t *testing.T) {
	raw, err := migrations.FS.ReadFile("095_legal_complete_text.sql")
	if err != nil {
		t.Fatal(err)
	}
	bodies := map[string]string{}
	for _, b := range regexp.MustCompile(`(?s)\('([a-z_]+)', \$md\$(.*?)\$md\$`).FindAllStringSubmatch(string(raw), -1) {
		bodies[b[1]] = b[2]
	}
	if len(bodies) != 3 {
		t.Fatalf("got %d documents, want 3", len(bodies))
	}
	for _, kind := range []string{models.LegalTerms, models.LegalPrivacy, models.LegalAcceptableUse} {
		body := bodies[kind]
		if err := legalPublishCheck(body); err == nil || len(err.Missing) != 1 || err.Missing[0] != "the DRAFT FOR LEGAL REVIEW note" {
			t.Errorf("%s: only the draft note may block publishing: %v", kind, err)
		}
		withoutNote := regexp.MustCompile(`(?m)^> \*\*DRAFT.*$`).ReplaceAllString(body, "")
		if err := legalPublishCheck(withoutNote); err != nil {
			t.Errorf("%s: refused without the note: %v", kind, err)
		}
		if !strings.Contains(body, "Lextures LLC") {
			t.Errorf("%s: doesn't name the company", kind)
		}
	}
	for _, name := range []string{"DigitalOcean", "Turnstile", "Resend", "Stripe", "Escrow.com", "Checkr", "GitHub", "Paddle",
		"Lemon Squeezy", "Dodo Payments", "Plausible", "Meta", "Have I Been Pwned"} {
		if !strings.Contains(bodies[models.LegalPrivacy], name) {
			t.Errorf("the privacy policy doesn't name %s", name)
		}
	}
	for _, name := range []string{"{{success_fee_percent}}", "{{escrow_fee_payer}}"} {
		if !strings.Contains(bodies[models.LegalTerms], name) {
			t.Errorf("the terms don't use %s", name)
		}
	}
}

// TestPrivacyIPhoneAppMigration checks migration 098 (100 builds on it):
// 095's text with the iPhone app added, and only the draft note in the way of
// publishing it.
func TestPrivacyIPhoneAppMigration(t *testing.T) {
	privacy := func(file string) string {
		raw, err := migrations.FS.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		b := regexp.MustCompile(`(?s)\('privacy', \$md\$(.*?)\$md\$`).FindStringSubmatch(string(raw))
		if b == nil {
			t.Fatalf("%s has no privacy policy", file)
		}
		return b[1]
	}
	old, body := privacy("095_legal_complete_text.sql"), privacy("098_privacy_iphone_app.sql")
	if err := legalPublishCheck(body); err == nil || len(err.Missing) != 1 || err.Missing[0] != "the DRAFT FOR LEGAL REVIEW note" {
		t.Errorf("only the draft note may block publishing: %v", err)
	}
	changed := 0
	for _, line := range strings.Split(old, "\n") {
		if !strings.Contains(body, line) {
			changed++
		}
	}
	if changed != 0 {
		// 1.7 only gains words at its end, so its line still has to be found up to there.
		if changed != 1 || !strings.Contains(body, "reviews and reports, and the members you block.") {
			t.Errorf("%d lines of 095 are missing", changed)
		}
	}
	for _, want := range []string{"device token", "Apple's Push Notification service", "| Members you block |", "Keychain"} {
		if !strings.Contains(body, want) {
			t.Errorf("the privacy policy doesn't say %q", want)
		}
	}
}

// TestPrivacyAndroidAppMigration checks migration 103, the newest Privacy
// Policy: the text of 100 with the Android app added, and only the draft note
// in the way of publishing it.
func TestPrivacyAndroidAppMigration(t *testing.T) {
	privacy := func(file string) []string {
		b := regexp.MustCompile(`(?s)\('privacy', \$md\$(.*?)\$md\$`).FindStringSubmatch(migrationSQL(t, file))
		if b == nil {
			t.Fatalf("%s has no privacy policy", file)
		}
		return strings.Split(b[1], "\n")
	}
	old, now := privacy("100_channel_legal_drafts.sql"), privacy("103_privacy_android_app.sql")
	if err := legalPublishCheck(strings.Join(now, "\n")); err == nil || len(err.Missing) != 1 || err.Missing[0] != "the DRAFT FOR LEGAL REVIEW note" {
		t.Errorf("only the draft note may block publishing: %v", err)
	}
	var added []string
	kept := slices.DeleteFunc(slices.Clone(now), func(line string) bool {
		isNew := !slices.Contains(old, line)
		if isNew {
			added = append(added, line)
		}
		return isNew
	})
	if !slices.Equal(kept, old) {
		t.Error("a line of 100 changed or went away")
	}
	if !slices.EqualFunc(added, []string{"- Android app: ", "- **Google.** "}, strings.HasPrefix) {
		t.Errorf("added lines = %q", added)
	}
}

// TestChannelLegalDraftsMigration checks migration 100, the newest Terms and
// Acceptable Use Policy, and a Privacy Policy that 103 builds on: the text of 095 and 098 with only
// the lines below changed or added, and only the draft note in the way of
// publishing it.
func TestChannelLegalDraftsMigration(t *testing.T) {
	bodies := func(file string) map[string]string {
		out := map[string]string{}
		for _, b := range regexp.MustCompile(`(?s)\('([a-z_]+)', \$md\$(.*?)\$md\$`).FindAllStringSubmatch(migrationSQL(t, file), -1) {
			out[b[1]] = b[2]
		}
		return out
	}
	complete, privacy, now := bodies("095_legal_complete_text.sql"), bodies("098_privacy_iphone_app.sql"), bodies("100_channel_legal_drafts.sql")
	if len(now) != 3 {
		t.Fatalf("got %d documents, want 3", len(now))
	}
	// missing returns the lines of a that b doesn't have, blank ones aside.
	missing := func(a, b string) []string {
		have := map[string]bool{"": true}
		for _, line := range strings.Split(b, "\n") {
			have[line] = true
		}
		var out []string
		for _, line := range strings.Split(a, "\n") {
			if !have[line] {
				out = append(out, line)
			}
		}
		return out
	}
	for _, c := range []struct {
		kind, old      string
		removed, added []string // how each line that went away or appeared starts
	}{
		{models.LegalTerms, complete[models.LegalTerms], []string{"1.1 ", "5.2 "}, []string{"1.1 ", "4.7 ", "5.2 ", "5.5 "}},
		{models.LegalAcceptableUse, complete[models.LegalAcceptableUse], []string{"1.7 "}, []string{"1.7 ", "1.8 ", "1.9 ", "1.10 "}},
		{models.LegalPrivacy, privacy[models.LegalPrivacy],
			[]string{"**1.4 ", "- **Our staff** ", "| Identity, background and funds checks", "**Account deletion.**"},
			[]string{"**1.4 ", "- **Our staff** ", "| Identity, background and funds checks", "| Social media channel details", "| Channel revenue exports", "**Account deletion.**"}},
	} {
		body := now[c.kind]
		if err := legalPublishCheck(body); err == nil || len(err.Missing) != 1 || err.Missing[0] != "the DRAFT FOR LEGAL REVIEW note" {
			t.Errorf("%s: only the draft note may block publishing: %v", c.kind, err)
		}
		for name, diff := range map[string]struct{ got, want []string }{
			"removed": {missing(c.old, body), c.removed}, "added": {missing(body, c.old), c.added},
		} {
			if !slices.EqualFunc(diff.got, diff.want, strings.HasPrefix) {
				t.Errorf("%s: %s lines = %q, want %q", c.kind, name, diff.got, diff.want)
			}
		}
	}
	// Channels are described as optional: the setting is off when this ships.
	if !strings.Contains(now[models.LegalTerms], "Where we offer channel listings") {
		t.Error("the terms promise channel listings")
	}
}

// addCatalog inserts catalog rows and removes them afterwards. priceID is empty
// for an entry that was never synced to Stripe.
func addCatalog(t *testing.T, pool *pgxpool.Pool, key, name, kind, currency, interval, priceID, metadata string, cents int64, active bool) {
	t.Helper()
	exec(t, pool, `INSERT INTO billing_products (key, name, kind, amount_cents, currency, interval, active, stripe_price_id, metadata)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9::jsonb)`, key, name, kind, cents, currency, interval, active, priceID, metadata)
	t.Cleanup(func() {
		if _, err := pool.Exec(context.Background(), `DELETE FROM billing_products WHERE key = $1`, key); err != nil {
			t.Errorf("cleanup: %v", err)
		}
	})
}

func TestFeesPageFollowsSettingsAndCatalog(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	svc := NewLegalService(pool)
	id := strings.ReplaceAll(uuid.NewString(), "-", "")[:12]
	key := func(s string) string { return "t" + id + "_" + s }
	listing := `{"subject": "listing"}`
	user := `{"subject": "user", "grants": "buyer_pro"}`

	addCatalog(t, pool, key("plus"), "Plus "+id, "one_time", "eur", "", "price_1", listing, 4950, true)
	addCatalog(t, pool, key("premium"), "Premium unsynced "+id, "one_time", "usd", "", "", listing, 77_700, true)
	addCatalog(t, pool, key("boost"), "Boost *"+id+"*", "one_time", "jpy", "", "price_2",
		`{"subject": "listing", "duration_days": 11, "grants": "featured"}`, 5000, true)
	addCatalog(t, pool, key("boost_off"), "Retired boost "+id, "one_time", "usd", "", "price_3",
		`{"subject": "listing", "duration_days": 3, "grants": "featured"}`, 100, false)
	addCatalog(t, pool, key("pro_m"), "Member monthly "+id, "subscription", "usd", "month", "price_4", user, 1900, true)
	addCatalog(t, pool, key("pro_y"), "Member yearly "+id, "subscription", "gbp", "year", "price_5", user, 19_000, true)
	addCatalog(t, pool, key("pro_x"), "Member unsynced "+id, "subscription", "usd", "month", "", user, 100, true)
	addCatalog(t, pool, key("report"), "Report "+id, "one_time", "usd", "", "price_6",
		`{"subject": "listing", "grants": "valuation_report"}`, 12_345, true)
	addCatalog(t, pool, key("extra"), "Extra thing "+id, "one_time", "usd", "", "price_7", `{"subject": "user"}`, 4200, true)

	setSetting(t, pool, "success_fee_bps", "650")
	setSetting(t, pool, "listing_plans", `{"plus": {"productKey": "`+key("plus")+`"},
		"premium": {"productKey": "`+key("premium")+`", "feeBps": 225, "homepageDays": 9}}`)
	setSetting(t, pool, "early_access_hours", "36")
	setSetting(t, pool, "free_saved_search_limit", "4")
	setSetting(t, pool, "free_watchlist_limit", "31")
	setSetting(t, pool, "billing_grace_days", "5")
	setSetting(t, pool, "referral_reward_bps", "1750")
	setSetting(t, pool, "referral_hold_days", "21")
	setSetting(t, pool, "referral_w9_threshold_cents", "70000")
	setSetting(t, pool, "managed_sale_min_cents", "30000000")
	setSetting(t, pool, "seller_note_fee_billing", "false")
	setSetting(t, pool, "broker_fee_invoicing", "false")
	setSetting(t, pool, "billing_automatic_tax", "false")

	page := func() string {
		t.Helper()
		doc, err := svc.Get(ctx, "fees", 0)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(strings.ReplaceAll(doc.Body, `\{\{`, ""), "{{") {
			t.Fatalf("unfilled placeholder:\n%s", doc.Body)
		}
		if n := strings.Count(doc.Body, "## Tax"); n != 1 {
			t.Fatalf("tax sections = %d", n)
		}
		return doc.Body
	}
	has := func(body string, want ...string) {
		t.Helper()
		for _, w := range want {
			if !strings.Contains(body, w) {
				t.Errorf("missing %q in:\n%s", w, body)
			}
		}
	}
	lacks := func(body string, unwanted ...string) {
		t.Helper()
		for _, w := range unwanted {
			if strings.Contains(body, w) {
				t.Errorf("must not contain %q", w)
			}
		}
	}

	body := page()
	has(body,
		"6.5% of the sale price",
		"- **Price:** EUR 49.50, paid once per listing.\n- **Success fee on a sale:** 6.5%.",
		// Premium is configured but can't be bought, so it has no price.
		"### Premium plan\n\n- **Price:** Not on sale at the moment.\n- **Success fee on a sale:** 2.25%.",
		"homepage featured area for 9 days",
		`- **Boost \*`+id+`\*:** JPY 5,000 for 11 days.`,
		"- **Member monthly "+id+":** USD 19, per month.",
		"- **Member yearly "+id+":** GBP 190, per year.",
		"- **Report "+id+":** USD 123.45, paid once.",
		"## Other items on sale", "- **Extra thing "+id+":** USD 42, paid once.",
		"36 hours before they are public",
		"free plan allows 4)", "free plan allows 31 listings",
		"stays on for 5 days",
		"you earn 17.5% of the success fee", "held for 21 days", "would exceed USD 700,",
		"USD 300,000 or more",
		"not invoicing it automatically",
		taxStatementOff,
	)
	lacks(body, "USD 777", "Premium unsynced", "Retired boost", "Member unsynced", "marked as already paid")
	if m, y := strings.Index(body, "Member monthly "+id), strings.Index(body, "Member yearly "+id); m > y {
		t.Error("monthly should come before yearly")
	}

	// The page follows later changes without a new version.
	setSetting(t, pool, "early_access_hours", "0")
	setSetting(t, pool, "billing_grace_days", "0")
	setSetting(t, pool, "referral_reward_bps", "0")
	setSetting(t, pool, "seller_note_fee_billing", "true")
	setSetting(t, pool, "broker_fee_invoicing", "true")
	setSetting(t, pool, "billing_automatic_tax", "true")
	setSetting(t, pool, "listing_plans", `{}`)
	exec(t, pool, `UPDATE billing_products SET stripe_price_id = '' WHERE key = $1`, key("report"))
	body = page()
	has(body, noPlansText, "Early access to new listings is not switched on", "If a renewal payment fails, Pro ends.",
		noRewardsText, "due within 14 days", "marked as already paid", taxStatementOn)
	lacks(body, "Report "+id, "you earn", "EUR 49.50, paid once per listing")

	// Admins preview the same rendering and keep the placeholders in the source.
	all, err := svc.All(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var checked bool
	for _, d := range all {
		if d.Kind == models.LegalFees && strings.Contains(d.Body, "{{listing_plans}}") {
			checked = true
			has(d.RenderedBody, noPlansText, "6.5% of the sale price")
		}
	}
	if !checked {
		t.Fatal("the admin list has no fees version with placeholders")
	}
}

func TestLegalMigrationLoadsDraftsOnly(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	svc := NewLegalService(pool)
	all, err := svc.All(ctx)
	if err != nil {
		t.Fatal(err)
	}
	drafts := map[string]bool{}
	for _, d := range all {
		if d.Draft && strings.Contains(d.Body, "DRAFT FOR LEGAL REVIEW") {
			drafts[d.Kind] = true
			if d.RequiresReacceptance {
				t.Errorf("%s draft must not ask for re-acceptance by itself", d.Kind)
			}
		}
	}
	for _, kind := range []string{models.LegalTerms, models.LegalPrivacy, models.LegalAcceptableUse} {
		if !drafts[kind] {
			t.Errorf("no %s draft", kind)
		}
		cur, err := svc.Get(ctx, models.LegalSlug(kind), 0)
		if err != nil || strings.Contains(cur.Body, "DRAFT FOR LEGAL REVIEW") || cur.Upcoming != nil {
			t.Errorf("%s: a draft must not be public: %v", kind, err)
		}
	}
}

// The migration is replayed inside a rolled-back transaction over fees pages an
// admin might already have.
func TestLegalMigrationVersionNumbers(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	script := legalMigrationSQL(t)
	admin := newUser(t, pool, "Legal admin")
	cleanupUsers(t, pool, admin)

	type row struct {
		version   int
		published bool
		ours      bool
	}
	run := func(name string, setup []string, want []row) {
		t.Run(name, func(t *testing.T) {
			tx, err := pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback(ctx) }()
			must := func(q string, args ...any) {
				t.Helper()
				if _, err := tx.Exec(ctx, q, args...); err != nil {
					t.Fatalf("%s: %v", q, err)
				}
			}
			// Start from the two versions shipped before this migration.
			must(`ALTER TABLE legal_documents DISABLE TRIGGER legal_documents_immutable`)
			must(`DELETE FROM legal_acceptances WHERE document_id IN (SELECT id FROM legal_documents WHERE kind = 'fees')`)
			must(`DELETE FROM legal_documents WHERE kind = 'fees'`)
			must(`ALTER TABLE legal_documents ENABLE TRIGGER legal_documents_immutable`)
			must(`INSERT INTO legal_documents (kind, version, body_markdown, effective_at, published_at)
				VALUES ('fees', 1, 'old', now(), now()), ('fees', 2, 'old', now(), now())`)
			for _, q := range setup {
				must(strings.ReplaceAll(q, "ADMIN", "'"+admin.String()+"'"))
			}
			if _, err := tx.Conn().PgConn().Exec(ctx, script).ReadAll(); err != nil {
				t.Fatal(err)
			}
			rows, err := tx.Query(ctx, `SELECT version, published_at IS NOT NULL, body_markdown LIKE '%{{listing_plans}}%'
				FROM legal_documents WHERE kind = 'fees' AND version > 2 ORDER BY version`)
			if err != nil {
				t.Fatal(err)
			}
			got, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (row, error) {
				var x row
				err := r.Scan(&x.version, &x.published, &x.ours)
				return x, err
			})
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != len(want) {
				t.Fatalf("got %+v, want %+v", got, want)
			}
			for i := range want {
				if got[i] != want[i] {
					t.Fatalf("got %+v, want %+v", got, want)
				}
			}
		})
	}

	run("shipped pages only", nil, []row{{3, true, true}})
	run("open draft moves above the new version", []string{
		`INSERT INTO legal_documents (kind, version, body_markdown, effective_at, created_by) VALUES ('fees', 3, 'draft', now(), ADMIN)`,
	}, []row{{3, true, true}, {4, false, false}})
	run("admin page is left in force", []string{
		`INSERT INTO legal_documents (kind, version, body_markdown, effective_at, published_at, created_by) VALUES ('fees', 3, 'theirs', now(), now(), ADMIN)`,
	}, []row{{3, true, false}, {4, false, true}})
	run("admin page and draft are left alone", []string{
		`INSERT INTO legal_documents (kind, version, body_markdown, effective_at, published_at, created_by) VALUES ('fees', 3, 'theirs', now(), now(), ADMIN)`,
		`INSERT INTO legal_documents (kind, version, body_markdown, effective_at, created_by) VALUES ('fees', 4, 'draft', now(), ADMIN)`,
	}, []row{{3, true, false}, {4, false, false}})
}

func catalogEntry(key, name, kind, interval, metadata string, cents int64) models.BillingProduct {
	p := models.BillingProduct{Key: key, Name: name, Kind: kind, Interval: interval, AmountCents: cents, Currency: "usd", Active: true}
	if err := json.Unmarshal([]byte(metadata), &p.Metadata); err != nil {
		panic(err)
	}
	return p
}

func TestTeamSeatsText(t *testing.T) {
	month := catalogEntry("pro_m", "Pro monthly", "subscription", "month", `{"subject": "user", "grants": "buyer_pro"}`, 1900)
	year := catalogEntry("pro_y", "Pro yearly", "subscription", "year", `{"subject": "user", "grants": "buyer_pro"}`, 19_000)
	bigYear := catalogEntry("pro_t", "Pro team", "subscription", "year", `{"subject": "user", "grants": "buyer_pro", "seats": 3}`, 49_000)
	seat := catalogEntry("buyer_pro_seat", "Extra seat", "subscription", "month", `{"subject": "user"}`, 1500)
	pack := catalogEntry("seat_pack", "Seat pack", "one_time", "", `{"subject": "user", "grants": "buyer_pro_seat", "seats": 5, "duration_days": 30}`, 9900)

	for _, c := range []struct {
		name       string
		pro, seats []models.BillingProduct
		want       string
	}{
		{"no pro", nil, []models.BillingProduct{seat}, noTeamSeatsText},
		{"pro, no seats", []models.BillingProduct{year, month}, nil,
			"- **Included with Pro:** 1 seat, counting the subscriber's own.\n- **Extra seats:** Not on sale at the moment."},
		{"plans differ", []models.BillingProduct{bigYear, month}, nil,
			"- **Included with Pro:** 1 seat with Pro monthly, 3 seats with Pro team, counting the subscriber's own.\n- **Extra seats:** Not on sale at the moment."},
		{"seats on sale", []models.BillingProduct{month}, []models.BillingProduct{pack, seat},
			"- **Included with Pro:** 1 seat, counting the subscriber's own.\n" +
				"- **Seat pack:** USD 99, paid once, for 30 days, for 5 extra seats.\n" +
				"- **Extra seat:** USD 15, per month, for 1 extra seat."},
	} {
		if got := teamSeatsText(c.pro, c.seats); got != c.want {
			t.Errorf("%s:\ngot  %q\nwant %q", c.name, got, c.want)
		}
	}
	// Found by the right they grant, under the key or metadata.grants, never as "other items".
	if !isSeatOffer(seat) || !isSeatOffer(pack) || isSeatOffer(month) {
		t.Error("isSeatOffer")
	}
	if seatCount(pack) != 5 || seatCount(seat) != 1 {
		t.Error("seatCount")
	}
}

// The team seats section follows the catalog: no seat entry, an unsynced one
// (can't be bought, so not on sale) and a synced active one.
func TestFeesPageTeamSeats(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	svc := NewLegalService(pool)
	id := strings.ReplaceAll(uuid.NewString(), "-", "")[:12]
	key := func(s string) string { return "t" + id + "_" + s }
	body := markdownBodyRE.FindAllStringSubmatch(migrationSQL(t, feesMigration), -1)[0][1]

	// Other sellable seat entries in the shared database would change the "none" line.
	var others int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM billing_products WHERE active AND stripe_price_id <> ''
		AND (key = 'buyer_pro_seat' OR metadata->>'grants' = 'buyer_pro_seat')`).Scan(&others); err != nil {
		t.Fatal(err)
	}
	render := func() string {
		t.Helper()
		out, err := svc.render(ctx, body)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(strings.ReplaceAll(out, `\{\{`, ""), "{{") {
			t.Fatalf("unfilled placeholder:\n%s", out)
		}
		return out
	}
	section := func(page string) string {
		t.Helper()
		start := strings.Index(page, "## Team seats")
		end := strings.Index(page, "About team seats:")
		if start < 0 || end < start {
			t.Fatalf("no team seats section:\n%s", page)
		}
		return page[start:end]
	}

	addCatalog(t, pool, key("pro"), "Member monthly "+id, "subscription", "usd", "month", "price_1",
		`{"subject": "user", "grants": "buyer_pro", "seats": 2}`, 1900, true)
	if s := section(render()); !strings.Contains(s, "- **Included with Pro:** 2 seats") ||
		(others == 0 && !strings.Contains(s, "- **Extra seats:** "+notOnSaleText)) {
		t.Errorf("no seat entry:\n%s", s)
	}

	addCatalog(t, pool, key("seat"), "Extra seat "+id, "subscription", "usd", "month", "",
		`{"subject": "user", "grants": "buyer_pro_seat", "seats": 3}`, 1500, true)
	if s := section(render()); strings.Contains(s, "Extra seat "+id) || (others == 0 && !strings.Contains(s, notOnSaleText)) {
		t.Errorf("an unsynced seat entry is not on sale:\n%s", s)
	}

	exec(t, pool, `UPDATE billing_products SET stripe_price_id = 'price_2' WHERE key = $1`, key("seat"))
	page := render()
	if s := section(page); !strings.Contains(s, "- **Extra seat "+id+":** USD 15, per month, for 3 extra seats.") ||
		strings.Contains(s, "**Extra seats:** "+notOnSaleText) {
		t.Errorf("a synced seat entry is on sale:\n%s", s)
	}
	if strings.Contains(page, "## Other items on sale") && strings.Contains(page[strings.Index(page, "## Other items on sale"):], "Extra seat "+id) {
		t.Error("a seat add-on must not also be listed under other items")
	}

	exec(t, pool, `UPDATE billing_products SET active = false WHERE key = $1`, key("seat"))
	if s := section(render()); strings.Contains(s, "Extra seat "+id) {
		t.Errorf("an inactive seat entry is not on sale:\n%s", s)
	}
}

// The newest fees migration loads the draft beside whatever is published, replaces a draft an
// earlier migration loaded, and leaves an admin's own draft alone.
func TestFeesTeamSeatsMigration(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	script := migrationSQL(t, feesMigration)
	admin := newUser(t, pool, "Fees admin")
	cleanupUsers(t, pool, admin)

	type draft struct {
		version int
		ours    bool
	}
	run := func(name, setup string, want func(maxPublished int) draft) {
		t.Run(name, func(t *testing.T) {
			tx, err := pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback(ctx) }()
			if _, err := tx.Exec(ctx, `DELETE FROM legal_documents WHERE kind = 'fees' AND published_at IS NULL`); err != nil {
				t.Fatal(err)
			}
			var maxPublished int
			if err := tx.QueryRow(ctx, `SELECT COALESCE(max(version), 0) FROM legal_documents WHERE kind = 'fees'`).Scan(&maxPublished); err != nil {
				t.Fatal(err)
			}
			if setup != "" {
				if _, err := tx.Exec(ctx, setup, maxPublished+1, admin); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := tx.Conn().PgConn().Exec(ctx, script).ReadAll(); err != nil {
				t.Fatal(err)
			}
			var got draft
			var n int
			if err := tx.QueryRow(ctx, `SELECT count(*), max(version), bool_and(body_markdown LIKE '%{{team_seats}}%')
				FROM legal_documents WHERE kind = 'fees' AND published_at IS NULL`).Scan(&n, &got.version, &got.ours); err != nil {
				t.Fatal(err)
			}
			if n != 1 || got != want(maxPublished) {
				t.Fatalf("drafts = %d, got %+v, want %+v", n, got, want(maxPublished))
			}
			var published int
			if err := tx.QueryRow(ctx, `SELECT COALESCE(max(version), 0) FROM legal_documents WHERE kind = 'fees' AND published_at IS NOT NULL`).Scan(&published); err != nil {
				t.Fatal(err)
			}
			if published > maxPublished {
				t.Fatal("the migration must not publish anything")
			}
		})
	}
	run("no draft", "", func(m int) draft { return draft{m + 1, true} })
	run("migration draft is replaced",
		`INSERT INTO legal_documents (kind, version, body_markdown, effective_at) SELECT 'fees', $1, 'older text', now() WHERE $2::uuid IS NOT NULL`,
		func(m int) draft { return draft{m + 1, true} })
	run("admin draft is kept",
		`INSERT INTO legal_documents (kind, version, body_markdown, effective_at, created_by) VALUES ('fees', $1, 'theirs', now(), $2)`,
		func(m int) draft { return draft{m + 1, false} })
}
