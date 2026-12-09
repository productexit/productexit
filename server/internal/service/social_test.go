package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

func socialDetail() models.ListingDetail {
	mrr := int64(214_000)
	id := uuid.MustParse("3f2a1b4c-0000-4000-8000-000000000001")
	return models.ListingDetail{
		ID: id, Path: models.ListingPath(id, "Mysteryco", false), Status: models.ListingPublished,
		Name: "Mysteryco", Tagline: "Quiet billing tool", Category: "finance", Stage: models.StagePostRevenue,
		ListingType: models.ListingTypeFixed, AskingPriceCents: 6_400_000, Currency: "USD", LogoURL: "/api/v1/logos/x",
		Description: "Detailed secret sauce", SaleReason: "Moving on", TechStack: []string{"Elixir"},
		Metrics:       models.ListingMetrics{MRRCents: &mrr},
		Verifications: []models.Verification{{Kind: models.VerificationRevenue, Status: "passed"}, {Kind: models.VerificationDomain, Status: "pending"}},
		NDASettings:   models.NDASettings{Mode: models.NDANone, Hidden: []string{}},
	}
}

func TestSocialText(t *testing.T) {
	d := socialDetail()
	link := "https://productexit.test" + d.Path + "?src=social_post"
	text := socialText(d, link, 0)
	for _, want := range []string{"For sale on Product Exit: Mysteryco", "Quiet billing tool", "Finance · Asking $64,000", "Revenue verified", link} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in\n%s", want, text)
		}
	}
	for _, never := range []string{"Detailed secret sauce", "Moving on", "Elixir", "Domain verified", "2,140", "MRR"} {
		if strings.Contains(text, never) {
			t.Errorf("%q must not be posted:\n%s", never, text)
		}
	}
	d.ListingType = models.ListingTypeAuction
	if !strings.Contains(socialText(d, link, 0), "Starting bid $64,000") {
		t.Error("an auction shows its starting bid")
	}
}

func TestSocialTextFitsX(t *testing.T) {
	d := socialDetail()
	d.Tagline = strings.Repeat("A very long tagline that goes on and on ", 20)
	link := "https://productexit.test" + d.Path + "?src=social_post"
	text := socialText(d, link, xTextLimit)
	if w := xWeight(text); w > xTextLimit {
		t.Fatalf("weight %d > %d:\n%s", w, xTextLimit, text)
	}
	if !strings.HasSuffix(text, link) || !strings.Contains(text, "…") || !strings.Contains(text, "Mysteryco") {
		t.Fatalf("the link must stay whole and the tagline be cut:\n%s", text)
	}
	// A short text is left alone.
	short := socialDetail()
	if got := socialText(short, link, xTextLimit); got != socialText(short, link, 0) || strings.Contains(got, "…") {
		t.Fatalf("short text changed:\n%s", got)
	}
	// Even a name that is too long alone is cut, never the link.
	d.Name = strings.Repeat("Name", 100)
	text = socialText(d, link, xTextLimit)
	if xWeight(text) > xTextLimit || !strings.HasSuffix(text, link) {
		t.Fatalf("long name: %d\n%s", xWeight(text), text)
	}
	// Wide characters count twice.
	d = socialDetail()
	d.Tagline = strings.Repeat("請", 200)
	if text := socialText(d, link, xTextLimit); xWeight(text) > xTextLimit {
		t.Fatalf("CJK weight %d", xWeight(text))
	}
}

func TestXWeight(t *testing.T) {
	for s, want := range map[string]int{
		"hello":                     5,
		"https://example.com/a?b=c": 23,
		"see example.com now":       4 + 23 + 4,
		"日本":                        4,
		"a\nb":                      3,
	} {
		if got := xWeight(s); got != want {
			t.Errorf("xWeight(%q) = %d, want %d", s, got, want)
		}
	}
}

func TestSocialTextHidesIdentity(t *testing.T) {
	d := socialDetail()
	d.NDASettings = models.NDASettings{Mode: models.NDABuiltin, Hidden: []string{models.NDASectionIdentity, models.NDASectionFinancials}}
	d.NDASettings.MaskDetail(&d)
	d.Path = models.ListingPath(d.ID, "Mysteryco", true)
	text := socialText(d, "https://productexit.test"+d.Path+"?src=social_post", xTextLimit)
	if strings.Contains(text, "Mysteryco") || strings.Contains(strings.ToLower(text), "mysteryco") {
		t.Fatalf("name leaked:\n%s", text)
	}
	if !strings.Contains(text, "A SaaS business in Finance") || !strings.Contains(text, "/saas-business-") {
		t.Fatalf("expected the generic phrase and slug:\n%s", text)
	}
	if _, shown := socialFingerprint(d); !slices.Equal(shown, []string{repos.SocialShownRevenue}) {
		t.Fatalf("shown = %v", shown)
	}
}

func TestSocialFingerprint(t *testing.T) {
	d := socialDetail()
	d.Metrics.RevenueSource = "stripe"
	h1, shown := socialFingerprint(d)
	if !slices.Equal(shown, []string{models.NDASectionIdentity, models.NDASectionFinancials, repos.SocialShownRevenue}) {
		t.Fatalf("shown = %v", shown)
	}
	d.Description = "changed" // not in the post
	if h2, _ := socialFingerprint(d); h2 != h1 {
		t.Fatal("a field the post doesn't use changed the hash")
	}
	d.Tagline = "changed"
	h3, _ := socialFingerprint(d)
	if h3 == h1 {
		t.Fatal("the tagline must change the hash")
	}
	// A self-reported newest month: no MRR on the card, so no financials,
	// but the badge still claims verified revenue.
	d.Metrics.RevenueSource = "self_reported"
	h4, shown := socialFingerprint(d)
	if h4 == h3 || !slices.Equal(shown, []string{models.NDASectionIdentity, repos.SocialShownRevenue}) {
		t.Fatalf("self-reported MRR: shown = %v", shown)
	}
	// No verification: no claim at all, and the hash changes.
	d.Verifications = nil
	if h5, shown := socialFingerprint(d); h5 == h4 || !slices.Equal(shown, []string{models.NDASectionIdentity}) {
		t.Fatalf("unverified: shown = %v", shown)
	}
}

// Social cards follow the ad rule: MRR only when revenue may be claimed and
// the newest month came from a connector.
func TestSocialCardMRR(t *testing.T) {
	d := socialDetail()
	for _, tc := range []struct {
		name   string
		change func(*models.ListingDetail)
		want   bool
	}{
		{"connector and verified", func(d *models.ListingDetail) { d.Metrics.RevenueSource = "paddle" }, true},
		{"self-reported", func(d *models.ListingDetail) { d.Metrics.RevenueSource = "self_reported" }, false},
		{"no source", func(*models.ListingDetail) {}, false},
		{"not verified", func(d *models.ListingDetail) {
			d.Metrics.RevenueSource = "stripe"
			d.Verifications = []models.Verification{{Kind: models.VerificationRevenue, Status: "failed"}}
		}, false},
		{"financials masked", func(d *models.ListingDetail) {
			d.Metrics.RevenueSource = "stripe"
			d.NDASettings = models.NDASettings{Mode: models.NDABuiltin, Hidden: []string{models.NDASectionFinancials}}
		}, false},
	} {
		c := d
		tc.change(&c)
		card := socialCardDetail(c)
		if got := card.Metrics.MRRCents != nil; got != tc.want {
			t.Errorf("%s: MRR on the card = %v, want %v", tc.name, got, tc.want)
		}
		if c.Metrics.MRRCents == nil {
			t.Errorf("%s: the caller's detail was changed", tc.name)
		}
	}
}

func TestSocialBackoff(t *testing.T) {
	want := []time.Duration{time.Minute, 5 * time.Minute, 30 * time.Minute, time.Hour, time.Hour}
	for i, w := range want {
		if got := socialBackoff(i + 1); got != w {
			t.Errorf("attempt %d: %v, want %v", i+1, got, w)
		}
	}
}

// fakeNetwork records what the poster sends.
type fakeNetwork struct {
	mu      sync.Mutex
	limit   int
	posts   []socialPost
	texts   []string
	deleted []string
	n       int
	failing error
	gone    bool
	// onPublish runs inside the publish call, before it answers.
	onPublish func()
}

func (f *fakeNetwork) publish(_ context.Context, p socialPost) (string, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.onPublish != nil {
		f.onPublish()
	}
	if f.failing != nil {
		return "", "", f.failing
	}
	f.n++
	id := fmt.Sprintf("ext-%s-%d", uuid.NewString()[:8], f.n)
	f.posts = append(f.posts, p)
	f.texts = append(f.texts, socialText(p.Detail, p.Link, f.limit))
	return id, "https://social.test/" + id, nil
}

func (f *fakeNetwork) remove(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failing != nil {
		return f.failing
	}
	f.deleted = append(f.deleted, id)
	if f.gone {
		return errSocialGone
	}
	return nil
}

type socialHarness struct {
	pool *pgxpool.Pool
	svc  *SocialService
	fb   *fakeNetwork
	x    *fakeNetwork
}

func newSocialHarness(t *testing.T, pool *pgxpool.Pool, plans []string) *socialHarness {
	t.Helper()
	h := &socialHarness{pool: pool, fb: &fakeNetwork{}, x: &fakeNetwork{limit: xTextLimit}}
	h.svc = NewSocialService(pool, nil, nil, NewListingService(pool), newSEO(t, pool), "https://productexit.test")
	h.svc.override = map[string]socialNetwork{models.SocialFacebookPage: h.fb, models.SocialX: h.x}
	h.svc.config = &models.SocialAutopost{Enabled: true, Networks: models.SocialNetworks, Plans: plans}
	return h
}

// cleanupSocial deletes the posts of listings; register it after the listings
// are created so it runs before they are deleted.
func cleanupSocial(t *testing.T, pool *pgxpool.Pool, listings ...uuid.UUID) {
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM social_posts WHERE listing_id = ANY($1)`, listings)
	})
}

type socialRow struct {
	status, ext, hash, lastErr, reason string
	attempts                           int
	deleteRequested                    bool
	shown                              []string
}

func socialRows(t *testing.T, pool *pgxpool.Pool, listing uuid.UUID) map[string]socialRow {
	t.Helper()
	rows, err := pool.Query(context.Background(), `SELECT network, status, COALESCE(external_id, ''), COALESCE(content_hash, ''),
		COALESCE(last_error, ''), COALESCE(delete_reason, ''), attempts, delete_requested_at IS NOT NULL, shown_sections FROM social_posts WHERE listing_id = $1`, listing)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]socialRow{}
	for rows.Next() {
		var n string
		var r socialRow
		if err := rows.Scan(&n, &r.status, &r.ext, &r.hash, &r.lastErr, &r.reason, &r.attempts, &r.deleteRequested, &r.shown); err != nil {
			t.Fatal(err)
		}
		out[n] = r
	}
	return out
}

func (h *socialHarness) tick(t *testing.T, ids ...uuid.UUID) {
	t.Helper()
	if err := h.svc.tick(context.Background(), ids); err != nil {
		t.Fatal(err)
	}
}

// Every post is built from the anonymous masked view: for each NDA section,
// nothing it hides reaches the text, the link or the post's input.
func TestSocialRespectsNDAMask(t *testing.T) {
	pool := newTestPool(t)
	h := newSocialHarness(t, pool, []string{})
	id, fullName := seoListing(t, pool, "Mysteryco", "published")
	cleanupSocial(t, pool, id)
	exec(t, pool, `UPDATE products SET tagline = 'Quiet billing tool', description = 'Detailed secret sauce', tech_stack = '{Elixir}'
		WHERE id = (SELECT product_id FROM listings WHERE id = $1)`, id)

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
		exec(t, pool, `DELETE FROM social_posts WHERE listing_id = $1`, id)
		exec(t, pool, `UPDATE products SET nda_mode = $2, nda_hidden = $3 WHERE id = (SELECT product_id FROM listings WHERE id = $1)`, id, mode, hidden)
		h.fb.posts, h.fb.texts, h.x.posts, h.x.texts = nil, nil, nil, nil
		h.tick(t, id)
		if len(h.fb.texts) != 1 || len(h.x.texts) != 1 {
			t.Fatalf("hidden=%v: posts fb=%d x=%d", hidden, len(h.fb.texts), len(h.x.texts))
		}
		hides := func(s string) bool { return mode != "none" && hasSection(hidden, s) }
		for i, text := range []string{h.fb.texts[0], h.x.texts[0]} {
			p := []socialPost{h.fb.posts[0], h.x.posts[0]}[i]
			all := text + "\n" + p.Link
			if hides(models.NDASectionIdentity) {
				if strings.Contains(strings.ToLower(all), "mysteryco") || strings.Contains(all, models.Slugify(fullName)) {
					t.Errorf("hidden=%v: the real name leaked:\n%s", hidden, all)
				}
				if !strings.Contains(text, "A SaaS business in Finance") || !strings.Contains(p.Link, "/saas-business-") {
					t.Errorf("hidden=%v: expected the generic phrase and slug:\n%s", hidden, all)
				}
				if p.Detail.LogoURL != "" || p.Detail.Name != models.ConfidentialName {
					t.Errorf("hidden=%v: the post's input is not masked", hidden)
				}
			} else if !strings.Contains(text, "Mysteryco") {
				t.Errorf("hidden=%v: the name should show:\n%s", hidden, text)
			}
			if !strings.Contains(p.Link, "?src=social_post") || !strings.HasPrefix(p.Link, "https://productexit.test/listings/") {
				t.Errorf("link = %s", p.Link)
			}
			for _, never := range []string{"Detailed secret sauce", "Elixir", "2,140", "MRR"} {
				if strings.Contains(all, never) {
					t.Errorf("hidden=%v: %q must never be posted:\n%s", hidden, never, all)
				}
			}
			if hides(models.NDASectionFinancials) && (p.Detail.Metrics.MRRCents != nil || len(p.Detail.MRRHistory) > 0) {
				t.Errorf("hidden=%v: financials reached the post's input", hidden)
			}
			if hides(models.NDASectionDescription) && p.Detail.Description != "" {
				t.Errorf("hidden=%v: description reached the post's input", hidden)
			}
			if hides(models.NDASectionTech) && len(p.Detail.TechStack) > 0 {
				t.Errorf("hidden=%v: tech reached the post's input", hidden)
			}
			if hides(models.NDASectionTraction) && (len(p.Detail.Traction) > 0 || p.Detail.Traffic != nil) {
				t.Errorf("hidden=%v: traction reached the post's input", hidden)
			}
			if hides(models.NDASectionMedia) && (len(p.Detail.Images) > 0 || p.Detail.Video != nil) {
				t.Errorf("hidden=%v: media reached the post's input", hidden)
			}
		}
		rows := socialRows(t, pool, id)
		wantShown := []string{}
		if !hides(models.NDASectionIdentity) {
			wantShown = append(wantShown, models.NDASectionIdentity)
		}
		if !hides(models.NDASectionFinancials) {
			wantShown = append(wantShown, models.NDASectionFinancials) // a connector's verified MRR
		}
		wantShown = append(wantShown, repos.SocialShownRevenue)
		if r := rows[models.SocialX]; r.status != models.SocialPosted || r.hash == "" || !slices.Equal(r.shown, wantShown) {
			t.Errorf("hidden=%v: row = %+v, want shown %v", hidden, r, wantShown)
		}
	}
}

func TestSocialEligibility(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	token := "zz" + strings.ReplaceAll(uuid.NewString(), "-", "")[:10]
	insertListings(t, pool, token, []testListing{
		{name: "Fresh", category: "finance", billing: "subscription", stage: "post_revenue", status: "published", stack: []string{"Go"}, priceCents: 100_000, daysAgo: 1},
		{name: "Old", category: "finance", billing: "subscription", stage: "post_revenue", status: "published", stack: []string{"Go"}, priceCents: 100_000, daysAgo: 5},
		{name: "OptedOut", category: "finance", billing: "subscription", stage: "post_revenue", status: "published", stack: []string{"Go"}, priceCents: 100_000, daysAgo: 1},
		{name: "Early", category: "finance", billing: "subscription", stage: "post_revenue", status: "published", stack: []string{"Go"}, priceCents: 100_000, daysAgo: 0},
		{name: "Draft", category: "finance", billing: "subscription", stage: "post_revenue", status: "draft", stack: []string{"Go"}, priceCents: 100_000, daysAgo: 0},
		{name: "Offer", category: "finance", billing: "subscription", stage: "post_revenue", status: "under_offer", stack: []string{"Go"}, priceCents: 100_000, daysAgo: 1},
	})
	ids := map[string]uuid.UUID{}
	rows, err := pool.Query(ctx, `SELECT split_part(p.name, ' ', 1), l.id FROM listings l JOIN products p ON p.id = l.product_id WHERE p.name LIKE '%' || $1`, token)
	if err != nil {
		t.Fatal(err)
	}
	var all []uuid.UUID
	for rows.Next() {
		var n string
		var id uuid.UUID
		if err := rows.Scan(&n, &id); err != nil {
			t.Fatal(err)
		}
		ids[n] = id
		all = append(all, id)
	}
	rows.Close()
	cleanupSocial(t, pool, all...)
	exec(t, pool, `UPDATE listings SET social_autopost_opt_out = true WHERE id = $1`, ids["OptedOut"])
	exec(t, pool, `UPDATE listings SET public_at = now() + interval '1 day' WHERE id = $1`, ids["Early"])

	// Paid plans only: basic listings wait.
	h := newSocialHarness(t, pool, []string{models.PlanPlus, models.PlanPremium})
	h.tick(t, all...)
	if len(socialRows(t, pool, ids["Fresh"])) != 0 {
		t.Fatal("a basic listing was queued under a paid-plans setting")
	}
	// Every plan.
	h.svc.config.Plans = []string{}
	h.tick(t, all...)
	for name, id := range ids {
		rows := socialRows(t, pool, id)
		want := 0
		if name == "Fresh" {
			want = 2
		}
		if len(rows) != want {
			t.Errorf("%s: %d rows, want %d", name, len(rows), want)
		}
	}
	if len(h.fb.texts) != 1 || len(h.x.texts) != 1 {
		t.Fatalf("posted fb=%d x=%d", len(h.fb.texts), len(h.x.texts))
	}
	// Once per listing per network.
	h.tick(t, all...)
	if len(h.fb.texts) != 1 || len(h.x.texts) != 1 {
		t.Fatal("posted twice")
	}
	// Disabled: nothing new is queued, but deletions still run.
	h.svc.config.Enabled = false
	exec(t, pool, `UPDATE listings SET public_at = now() - interval '1 hour' WHERE id = $1`, ids["Early"])
	h.tick(t, all...)
	if len(socialRows(t, pool, ids["Early"])) != 0 {
		t.Fatal("queued while disabled")
	}
	exec(t, pool, `UPDATE social_posts SET delete_requested_at = now() WHERE listing_id = $1`, ids["Fresh"])
	h.tick(t, all...)
	if r := socialRows(t, pool, ids["Fresh"]); r[models.SocialX].status != models.SocialDeleted || len(h.x.deleted) != 1 {
		t.Fatalf("deletion while disabled: %+v", r)
	}
	// A network without credentials is skipped.
	h.svc.config.Enabled = true
	delete(h.svc.override, models.SocialX)
	h.tick(t, all...)
	if r := socialRows(t, pool, ids["Early"]); len(r) != 1 || r[models.SocialFacebookPage].status != models.SocialPosted {
		t.Fatalf("unconfigured network: %+v", r)
	}
}

func TestSocialRetriesThenFails(t *testing.T) {
	pool := newTestPool(t)
	h := newSocialHarness(t, pool, []string{})
	h.svc.config.Networks = []string{models.SocialX}
	id, _ := seoListing(t, pool, "Flaky", "published")
	cleanupSocial(t, pool, id)
	h.x.failing = errors.New("x status 503: try later")
	h.tick(t, id)
	r := socialRows(t, pool, id)[models.SocialX]
	if r.status != models.SocialPending || r.attempts != 1 || !strings.Contains(r.lastErr, "503") {
		t.Fatalf("after one failure: %+v", r)
	}
	var wait time.Duration
	if err := pool.QueryRow(context.Background(), `SELECT next_attempt_at - now() FROM social_posts WHERE listing_id = $1`, id).Scan(&wait); err != nil {
		t.Fatal(err)
	}
	if wait < 50*time.Second || wait > time.Minute+5*time.Second {
		t.Fatalf("first retry in %v, want about a minute", wait)
	}
	for range socialMaxAttempts - 1 {
		exec(t, pool, `UPDATE social_posts SET next_attempt_at = now() WHERE listing_id = $1`, id)
		h.tick(t, id)
	}
	if r := socialRows(t, pool, id)[models.SocialX]; r.status != models.SocialFailed || r.attempts != socialMaxAttempts {
		t.Fatalf("after %d failures: %+v", socialMaxAttempts, r)
	}

	// Staff retry it: pending again, and it posts.
	admin := newUser(t, pool, "Social admin")
	exec(t, pool, `UPDATE users SET platform_role = 'admin' WHERE id = $1`, admin)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM audit_log WHERE actor_id = $1`, admin)
		_, _ = pool.Exec(context.Background(), `DELETE FROM users WHERE id = $1`, admin)
	})
	var postID uuid.UUID
	if err := pool.QueryRow(context.Background(), `SELECT id FROM social_posts WHERE listing_id = $1`, id).Scan(&postID); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := h.svc.Delete(ctx, admin, uuid.New()); err == nil {
		t.Fatal("unknown post")
	}
	if err := h.svc.Retry(ctx, admin, postID); err != nil {
		t.Fatal(err)
	}
	if err := h.svc.Retry(ctx, admin, postID); err == nil {
		t.Fatal("retrying a pending post should be refused")
	}
	h.x.failing = nil
	h.tick(t, id)
	if r := socialRows(t, pool, id)[models.SocialX]; r.status != models.SocialPosted || r.attempts != 0 {
		t.Fatalf("after retry: %+v", r)
	}
	// Staff delete it: the poster takes it down.
	if err := h.svc.Delete(ctx, admin, postID); err != nil {
		t.Fatal(err)
	}
	if err := h.svc.Delete(ctx, admin, postID); err == nil {
		t.Fatal("deleting twice should be refused")
	}
	h.tick(t, id)
	if r := socialRows(t, pool, id)[models.SocialX]; r.status != models.SocialDeleted {
		t.Fatalf("after staff delete: %+v", r)
	}
	var audits int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_log WHERE actor_id = $1 AND action IN ('social.retry', 'social.delete')`, admin).Scan(&audits); err != nil || audits != 2 {
		t.Fatalf("audit rows = %d, %v", audits, err)
	}
	view, err := h.svc.AdminView(ctx, models.SocialDeleted)
	if err != nil || !slices.ContainsFunc(view.Posts, func(p models.AdminSocialPost) bool { return p.ID == postID }) {
		t.Fatalf("admin view: %v", err)
	}
	if _, err := h.svc.AdminView(ctx, "nonsense"); err == nil {
		t.Fatal("unknown status filter")
	}
}

// Removal, opting out and a tightened mask take posts down; plain edits,
// going under offer and a deleted product do what they should.
func TestSocialTakedowns(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	h := newSocialHarness(t, pool, []string{})
	removed, _ := seoListing(t, pool, "Removed", "published")
	masked, _ := seoListing(t, pool, "Masked", "published")
	optout, _ := seoListing(t, pool, "Optout", "published")
	offer, _ := seoListing(t, pool, "Offered", "published")
	ids := []uuid.UUID{removed, masked, optout, offer}
	cleanupSocial(t, pool, ids...)
	h.tick(t, ids...)
	for _, id := range ids {
		if r := socialRows(t, pool, id); r[models.SocialX].status != models.SocialPosted || r[models.SocialFacebookPage].status != models.SocialPosted {
			t.Fatalf("not posted: %+v", r)
		}
	}

	// Moderation removes a listing: its posts come down.
	admin := newUser(t, pool, "Moderator")
	exec(t, pool, `UPDATE users SET platform_role = 'admin' WHERE id = $1`, admin)
	cleanupUsers(t, pool, admin) // runs after the cleanup below
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM audit_log WHERE actor_id = $1`, admin)
		_, _ = pool.Exec(context.Background(), `UPDATE listings SET removed_by = NULL WHERE removed_by = $1`, admin)
	})
	if err := NewAdminService(pool).RemoveListing(ctx, admin, removed, RemoveListingInput{Reason: "Spam"}); err != nil {
		t.Fatal(err)
	}
	// Opting out on a live listing takes its posts down too.
	var optoutProduct, optoutOwner uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT p.id, p.owner_id FROM listings l JOIN products p ON p.id = l.product_id WHERE l.id = $1`, optout).
		Scan(&optoutProduct, &optoutOwner); err != nil {
		t.Fatal(err)
	}
	yes := true
	p, err := NewStudioService(pool).UpdateListing(ctx, optoutOwner, optoutProduct, UpdateListingInput{SocialAutopostOptOut: &yes})
	if err != nil {
		t.Fatal(err)
	}
	if p.Listing == nil || !p.Listing.SocialAutopostOptOut {
		t.Fatal("the Studio listing should report the opt-out")
	}
	// A plain edit keeps the post; under offer keeps it.
	exec(t, pool, `UPDATE products SET tagline = 'Edited', updated_at = now() WHERE id = (SELECT product_id FROM listings WHERE id = $1)`, masked)
	exec(t, pool, `UPDATE listings SET status = 'under_offer', updated_at = now() WHERE id = $1`, offer)
	h.tick(t, ids...)
	if r := socialRows(t, pool, masked)[models.SocialX]; r.status != models.SocialPosted || r.deleteRequested {
		t.Fatalf("a plain edit took the post down: %+v", r)
	}
	if r := socialRows(t, pool, offer)[models.SocialX]; r.status != models.SocialPosted || r.deleteRequested {
		t.Fatalf("under offer took the post down: %+v", r)
	}
	for _, id := range []uuid.UUID{removed, optout} {
		for n, r := range socialRows(t, pool, id) {
			if r.status != models.SocialDeleted {
				t.Errorf("%s: %+v", n, r)
			}
		}
	}

	// Hiding the identity the post showed takes it down.
	exec(t, pool, `UPDATE products SET nda_mode = 'builtin', nda_hidden = '{identity}', updated_at = now()
		WHERE id = (SELECT product_id FROM listings WHERE id = $1)`, masked)
	deletedBefore := len(h.x.deleted)
	h.tick(t, ids...)
	if r := socialRows(t, pool, masked)[models.SocialX]; r.status != models.SocialDeleted || !strings.Contains(r.reason, "identity") {
		t.Fatalf("tightened mask: %+v", r)
	}
	if len(h.x.deleted) != deletedBefore+1 {
		t.Fatal("the network was not asked to delete")
	}

	// A product deleted outright keeps its live posts (listing_id NULL) until they come down.
	var offerProduct uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT product_id FROM listings WHERE id = $1`, offer).Scan(&offerProduct); err != nil {
		t.Fatal(err)
	}
	var postIDs []uuid.UUID
	rows, err := pool.Query(ctx, `SELECT id FROM social_posts WHERE listing_id = $1`, offer)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var pid uuid.UUID
		_ = rows.Scan(&pid)
		postIDs = append(postIDs, pid)
	}
	rows.Close()
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM social_posts WHERE id = ANY($1)`, postIDs) })
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := repos.DeleteProduct(ctx, tx, offerProduct); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	var pending int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM social_posts WHERE id = ANY($1) AND listing_id IS NULL AND status = 'posted'
		AND delete_requested_at IS NOT NULL`, postIDs).Scan(&pending); err != nil || pending != 2 {
		t.Fatalf("detached posts awaiting deletion = %d, %v", pending, err)
	}
}

// The real networks are built only from complete credentials, and post
// through their clients.
func TestSocialNetworksFromSettings(t *testing.T) {
	var fbCaption, fbImage, xText string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/42/photos"):
			if err := r.ParseMultipartForm(1 << 20); err == nil {
				fbCaption = r.MultipartForm.Value["caption"][0]
				if fh := r.MultipartForm.File["source"]; len(fh) == 1 {
					f, _ := fh[0].Open()
					b, _ := io.ReadAll(f)
					fbImage = string(b)
				}
			}
			_, _ = w.Write([]byte(`{"id":"1","post_id":"42_1"}`))
		case r.URL.Path == "/2/media/upload":
			_, _ = w.Write([]byte(`{"data":{"id":"9"}}`))
		case r.URL.Path == "/2/tweets":
			var body struct {
				Text string `json:"text"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			xText = body.Text
			_, _ = w.Write([]byte(`{"data":{"id":"5"}}`))
		default:
			http.Error(w, "unexpected", http.StatusTeapot)
		}
	}))
	defer srv.Close()

	settings := mapSettings{"META_PAGE_ID": "42", "X_API_KEY": "k", "X_API_SECRET": "s", "X_ACCESS_TOKEN": "t"}
	svc := NewSocialService(nil, nil, settings, nil, nil, "https://productexit.test").WithNetworkBases(srv.URL, srv.URL)
	if svc.network(models.SocialFacebookPage) != nil || svc.network(models.SocialX) != nil {
		t.Fatal("a network with missing credentials must be skipped")
	}
	settings["META_PAGE_ACCESS_TOKEN"], settings["X_ACCESS_SECRET"] = "page-token", "as"
	d := socialDetail()
	p := svc.postFor(d)
	p.Image = func(context.Context) ([]byte, error) { return []byte("png"), nil }
	id, url, err := svc.network(models.SocialFacebookPage).publish(context.Background(), p)
	if err != nil || id != "42_1" || url == "" || !strings.Contains(fbCaption, "Mysteryco") || fbImage != "png" {
		t.Fatalf("facebook: %s %s %v %q (image %q: the card must be uploaded, not fetched from the public OG URL)", id, url, err, fbCaption, fbImage)
	}
	id, _, err = svc.network(models.SocialX).publish(context.Background(), p)
	if err != nil || id != "5" || xWeight(xText) > xTextLimit || !strings.HasSuffix(xText, "?src=social_post") {
		t.Fatalf("x: %s %v %q", id, err, xText)
	}
}

func TestSocialPublishErrorClassification(t *testing.T) {
	cause := errors.New("boom")
	for status, inDoubt := range map[int]bool{0: true, 400: false, 403: false, 429: false, 500: false, 502: true, 503: false, 504: true} {
		if got := errors.Is(socialPublishError(status, cause), errSocialInDoubt); got != inDoubt {
			t.Errorf("status %d: in doubt = %v, want %v", status, got, inDoubt)
		}
	}
}

func socialPostID(t *testing.T, pool *pgxpool.Pool, listing uuid.UUID, network string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := pool.QueryRow(context.Background(), `SELECT id FROM social_posts WHERE listing_id = $1 AND network = $2`, listing, network).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// No row lock is held while the network is called: a removal during the
// call goes through at once, and the post it raced with is taken down.
func TestSocialNoLockAcrossNetworkCall(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	h := newSocialHarness(t, pool, []string{})
	h.svc.config.Networks = []string{models.SocialX}
	id, _ := seoListing(t, pool, "Racing", "published")
	cleanupSocial(t, pool, id)
	var raceErr error
	h.x.onPublish = func() {
		h.x.onPublish = nil
		raceErr = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, `SET LOCAL lock_timeout = '2s'`); err != nil {
				return err
			}
			return repos.RequestSocialDeletion(ctx, tx, id, "listing removed")
		})
	}
	h.tick(t, id)
	if raceErr != nil {
		t.Fatalf("a removal during the publish call was blocked: %v", raceErr)
	}
	// The post is recorded with its deletion requested, and the same tick
	// takes it down.
	r := socialRows(t, pool, id)[models.SocialX]
	if len(h.x.texts) != 1 || r.status != models.SocialDeleted || r.ext == "" || r.reason != "listing removed" ||
		len(h.x.deleted) != 1 || h.x.deleted[0] != r.ext {
		t.Fatalf("a post cancelled mid-call must be recorded and taken down: %+v (deleted %v)", r, h.x.deleted)
	}
}

// Posting is at most once: a call without a clear answer, or an attempt
// whose result was never saved, is flagged for staff and never reposted.
func TestSocialInDoubtIsNeverReposted(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	h := newSocialHarness(t, pool, []string{})
	h.svc.config.Networks = []string{models.SocialX}
	unclear, _ := seoListing(t, pool, "Unclear", "published")
	lost, _ := seoListing(t, pool, "Lostsave", "published")
	cleanupSocial(t, pool, unclear, lost)

	// The network timed out: in doubt at once.
	h.x.failing = fmt.Errorf("%w: x: context deadline exceeded", errSocialInDoubt)
	h.tick(t, unclear)
	h.x.failing = nil
	r := socialRows(t, pool, unclear)[models.SocialX]
	if r.status != models.SocialFailed || !strings.Contains(r.lastErr, "may have been published") {
		t.Fatalf("unclear answer: %+v", r)
	}
	exec(t, pool, `UPDATE social_posts SET next_attempt_at = now() - interval '1 minute' WHERE listing_id = $1`, unclear)
	h.tick(t, unclear)
	if len(h.x.texts) != 0 {
		t.Fatal("an in-doubt post was published again")
	}

	// A panic inside the call (the network may have answered already).
	panicky, _ := seoListing(t, pool, "Panicky", "published")
	cleanupSocial(t, pool, panicky)
	h.x.onPublish = func() { panic("client bug") }
	h.tick(t, panicky)
	h.x.onPublish = nil
	if r := socialRows(t, pool, panicky)[models.SocialX]; r.status != models.SocialFailed || !strings.Contains(r.lastErr, "may have been published") {
		t.Fatalf("panic mid-call: %+v", r)
	}

	// A worker started an attempt and its lease ran out before it saved.
	h.tick(t, lost)
	postID := socialPostID(t, pool, lost, models.SocialX)
	exec(t, pool, `UPDATE social_posts SET status = 'pending', external_id = NULL, url = NULL, publish_attempt_id = gen_random_uuid(),
		publish_started_at = now() - interval '10 minutes', lease_until = now() - interval '1 minute' WHERE id = $1`, postID)
	h.x.texts = nil
	h.tick(t, lost)
	if r := socialRows(t, pool, lost)[models.SocialX]; r.status != models.SocialFailed || len(h.x.texts) != 0 {
		t.Fatalf("a lost save must be flagged, not reposted: %+v (posts %d)", r, len(h.x.texts))
	}

	// Staff see both, and only their Retry posts again.
	view, err := h.svc.AdminView(ctx, models.SocialFailed)
	if err != nil {
		t.Fatal(err)
	}
	flagged := 0
	for _, p := range view.Posts {
		if p.ListingID != nil && (*p.ListingID == unclear || *p.ListingID == lost) && p.InDoubtAt != nil {
			flagged++
		}
	}
	if flagged != 2 {
		t.Fatalf("in-doubt rows shown to staff = %d, want 2", flagged)
	}
	admin := newUser(t, pool, "Social doubt admin")
	exec(t, pool, `UPDATE users SET platform_role = 'admin' WHERE id = $1`, admin)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM audit_log WHERE actor_id = $1`, admin)
		_, _ = pool.Exec(context.Background(), `DELETE FROM users WHERE id = $1`, admin)
	})
	if err := h.svc.Retry(ctx, admin, postID); err != nil {
		t.Fatal(err)
	}
	h.tick(t, lost)
	var inDoubt bool
	if err := pool.QueryRow(ctx, `SELECT in_doubt_at IS NOT NULL FROM social_posts WHERE id = $1`, postID).Scan(&inDoubt); err != nil {
		t.Fatal(err)
	}
	if r := socialRows(t, pool, lost)[models.SocialX]; r.status != models.SocialPosted || inDoubt || len(h.x.texts) != 1 {
		t.Fatalf("after staff retry: %+v in doubt %v", r, inDoubt)
	}
}

// One listing whose comparison fails (or panics) is backed off; the posts
// behind it are still compared and taken down.
func TestSocialMaskCheckSurvivesABadListing(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	h := newSocialHarness(t, pool, []string{})
	h.svc.config.Networks = []string{models.SocialX}
	bad, _ := seoListing(t, pool, "Brokenrow", "published")
	good, _ := seoListing(t, pool, "Goodrow", "published")
	cleanupSocial(t, pool, bad, good)
	h.tick(t, bad, good)

	// Both changed; the bad one is compared first.
	exec(t, pool, `UPDATE products SET nda_mode = 'builtin', nda_hidden = '{identity}', updated_at = now() + interval '1 second'
		WHERE id IN (SELECT product_id FROM listings WHERE id = ANY($1))`, []uuid.UUID{bad, good})
	exec(t, pool, `UPDATE social_posts SET checked_at = NULL WHERE listing_id = $1`, bad)
	exec(t, pool, `UPDATE social_posts SET checked_at = posted_at - interval '1 second' WHERE listing_id = $1`, good)
	h.svc.detail = func(ctx context.Context, id uuid.UUID) (models.ListingDetail, error) {
		if id == bad {
			panic("corrupt listing")
		}
		return h.svc.listings.Detail(ctx, id, nil)
	}
	h.tick(t, bad, good)
	if r := socialRows(t, pool, good)[models.SocialX]; r.status != models.SocialDeleted {
		t.Fatalf("the post behind a bad one was not taken down: %+v", r)
	}
	var wait time.Duration
	var lastErr string
	if err := pool.QueryRow(ctx, `SELECT next_attempt_at - now(), COALESCE(last_error, '') FROM social_posts WHERE listing_id = $1`, bad).
		Scan(&wait, &lastErr); err != nil {
		t.Fatal(err)
	}
	if wait <= 0 || !strings.Contains(lastErr, "corrupt listing") {
		t.Fatalf("the bad post must back off: wait %v, error %q", wait, lastErr)
	}
	// Once it works again (and is due), it is compared and taken down too.
	h.svc.detail = nil
	exec(t, pool, `UPDATE social_posts SET next_attempt_at = now() WHERE listing_id = $1`, bad)
	h.tick(t, bad, good)
	if r := socialRows(t, pool, bad)[models.SocialX]; r.status != models.SocialDeleted {
		t.Fatalf("after recovery: %+v", r)
	}
}

// A post that claimed verified revenue comes down when the verification is
// withdrawn, even though that doesn't touch the listing's updated_at.
func TestSocialRevenueClaimWithdrawn(t *testing.T) {
	pool := newTestPool(t)
	h := newSocialHarness(t, pool, []string{})
	h.svc.config.Networks = []string{models.SocialX}
	id, _ := seoListing(t, pool, "Claimco", "published")
	cleanupSocial(t, pool, id)
	h.tick(t, id)
	if r := socialRows(t, pool, id)[models.SocialX]; r.status != models.SocialPosted || !slices.Contains(r.shown, repos.SocialShownRevenue) {
		t.Fatalf("posted: %+v", r)
	}
	exec(t, pool, `UPDATE product_verifications SET status = 'failed'
		WHERE kind = 'revenue' AND product_id = (SELECT product_id FROM listings WHERE id = $1)`, id)
	h.tick(t, id)
	if r := socialRows(t, pool, id)[models.SocialX]; r.status != models.SocialDeleted || !strings.Contains(r.reason, "no longer verified") {
		t.Fatalf("withdrawn verification: %+v", r)
	}
}

// The post's card never shows a self-reported MRR; the public link-preview
// card is unchanged.
func TestSocialCardOmitsSelfReportedMRR(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	seo := newSEO(t, pool)
	id, _ := seoListing(t, pool, "Selfreport", "published")
	exec(t, pool, `UPDATE product_metrics SET source = 'self_reported'
		WHERE product_id = (SELECT product_id FROM listings WHERE id = $1)`, id)
	d, err := NewListingService(pool).Detail(ctx, id, nil)
	if err != nil {
		t.Fatal(err)
	}
	if d.Metrics.MRRCents == nil || d.Metrics.RevenueSource != "self_reported" {
		t.Fatalf("fixture: %+v", d.Metrics)
	}
	card, err := seo.SocialCard(ctx, d)
	if err != nil {
		t.Fatal(err)
	}
	noMRR := d
	noMRR.Metrics.MRRCents = nil
	want, err := renderOG(noMRR, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(card, want) {
		t.Fatal("the social card must be drawn without the self-reported MRR")
	}
	public, err := seo.OGImage(ctx, id.String()+".png")
	if err != nil {
		t.Fatal(err)
	}
	withMRR, _ := renderOG(d, nil)
	if !bytes.Equal(public, withMRR) || bytes.Equal(public, card) {
		t.Fatal("the public card keeps its figures, and the two are cached apart")
	}
	// Cached reads return each variant, not the other's.
	if again, _ := seo.SocialCard(ctx, d); !bytes.Equal(again, card) {
		t.Fatal("cached social card")
	}
	if again, _ := seo.OGImage(ctx, id.String()+".png"); !bytes.Equal(again, public) {
		t.Fatal("cached public card")
	}
}

// TestSocialPostingForStudio checks when the Studio offers the opt-out: only
// for networks that are switched on, configured and allowed for the plan, plus
// any network the listing still has a live post on.
func TestSocialPostingForStudio(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	token := "zz" + strings.ReplaceAll(uuid.NewString(), "-", "")[:10]
	insertListings(t, pool, token, []testListing{
		{name: "Live", category: "finance", billing: "subscription", stage: "post_revenue", status: "published", stack: []string{"Go"}, priceCents: 100_000, daysAgo: 1},
	})
	var id uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT l.id FROM listings l JOIN products p ON p.id = l.product_id WHERE p.name LIKE '%' || $1`, token).Scan(&id); err != nil {
		t.Fatal(err)
	}
	cleanupSocial(t, pool, id)
	live := models.StudioListing{ID: id, Status: models.ListingPublished, Plan: models.PlanBasic}
	draft := models.StudioListing{ID: id, Status: models.ListingDraft, Plan: models.PlanBasic}

	h := newSocialHarness(t, pool, []string{models.PlanPlus, models.PlanPremium})
	posting := func(l models.StudioListing) *models.SocialPosting {
		t.Helper()
		p, err := h.svc.Posting(ctx, l)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	networks := func(p *models.SocialPosting) string {
		if p == nil {
			return "nil"
		}
		return strings.Join(p.Networks, ",")
	}

	// Paid plans only: a live basic listing won't be posted, so no opt-out.
	if got := networks(posting(live)); got != "nil" {
		t.Fatalf("basic listing under a paid-plans setting: got %s, want nil", got)
	}
	// A draft hasn't chosen its plan yet: it sees the networks and which plans qualify.
	if p := posting(draft); networks(p) != "facebook_page,x" || strings.Join(p.Plans, ",") != "plus,premium" {
		t.Fatalf("draft: got %+v", p)
	}
	// Every plan.
	h.svc.config.Plans = []string{}
	if got := networks(posting(live)); got != "facebook_page,x" {
		t.Fatalf("every plan: got %s", got)
	}
	// Only the configured network is named.
	h.svc.override = map[string]socialNetwork{models.SocialFacebookPage: h.fb}
	if got := networks(posting(live)); got != "facebook_page" {
		t.Fatalf("only Facebook configured: got %s", got)
	}
	// Enabled but switched to a network that isn't configured.
	h.svc.config.Networks = []string{models.SocialX}
	if got := networks(posting(live)); got != "nil" {
		t.Fatalf("enabled network not configured: got %s", got)
	}
	// No keys at all.
	h.svc.config.Networks = models.SocialNetworks
	h.svc.override = map[string]socialNetwork{}
	if got := networks(posting(live)); got != "nil" {
		t.Fatalf("no network configured: got %s", got)
	}
	// Posting off, but a post is still up on X: the opt-out stays so it can come down.
	h.svc.config.Enabled = false
	exec(t, pool, `INSERT INTO social_posts (listing_id, network, status, external_id, posted_at) VALUES ($1, 'x', 'posted', '123', now())`, id)
	if got := networks(posting(live)); got != "x" {
		t.Fatalf("live post with posting off: got %s", got)
	}
	// Once its take-down is requested, nothing is left to opt out of.
	exec(t, pool, `UPDATE social_posts SET delete_requested_at = now() WHERE listing_id = $1`, id)
	if got := networks(posting(live)); got != "nil" {
		t.Fatalf("post being taken down: got %s", got)
	}
}
