package service

import (
	"context"
	"regexp"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/migrations"
)

const legalMigration = "056_legal_drafts_and_fees.sql"

func legalMigrationSQL(t *testing.T) string {
	t.Helper()
	raw, err := migrations.FS.ReadFile(legalMigration)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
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
// and the counsel drafts use none, so their text can't change after publishing.
func TestLegalMigrationPlaceholders(t *testing.T) {
	sql := legalMigrationSQL(t)
	bodies := regexp.MustCompile(`(?s)\$md\$(.*?)\$md\$`).FindAllStringSubmatch(sql, -1)
	if len(bodies) != 4 {
		t.Fatalf("expected the fees page and three drafts, got %d bodies", len(bodies))
	}
	token := regexp.MustCompile(`\{\{([^}]*)\}\}`)
	used := map[string]bool{}
	for _, m := range token.FindAllStringSubmatch(bodies[0][1], -1) {
		used[m[1]] = true
		if legalPlaceholders[m[1]] == nil {
			t.Errorf("the fees page uses an unknown placeholder %q", m[1])
		}
	}
	for name := range legalPlaceholders {
		if !used[name] {
			t.Errorf("the fees page doesn't use %q", name)
		}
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
