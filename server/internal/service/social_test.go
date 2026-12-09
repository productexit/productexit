package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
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
	if _, shown := socialFingerprint(d); len(shown) != 0 {
		t.Fatalf("shown = %v", shown)
	}
}

func TestSocialFingerprint(t *testing.T) {
	d := socialDetail()
	h1, shown := socialFingerprint(d)
	if !slices.Equal(shown, []string{models.NDASectionIdentity, models.NDASectionFinancials}) {
		t.Fatalf("shown = %v", shown)
	}
	d.Description = "changed" // not in the post
	if h2, _ := socialFingerprint(d); h2 != h1 {
		t.Fatal("a field the post doesn't use changed the hash")
	}
	d.Tagline = "changed"
	if h3, _ := socialFingerprint(d); h3 == h1 {
		t.Fatal("the tagline must change the hash")
	}
	d.Metrics.MRRCents = nil
	if _, shown := socialFingerprint(d); !slices.Equal(shown, []string{models.NDASectionIdentity}) {
		t.Fatalf("no MRR on the card, so no financials: %v", shown)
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
}

func (f *fakeNetwork) publish(_ context.Context, p socialPost) (string, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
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
	h.svc = NewSocialService(pool, nil, nil, NewListingService(pool), nil, "https://productexit.test")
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
			all := text + "\n" + p.Link + "\n" + p.ImageURL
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
			wantShown = append(wantShown, models.NDASectionFinancials)
		}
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
	var fbCaption, xText string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/42/photos"):
			_ = r.ParseForm()
			fbCaption = r.Form.Get("caption")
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
	if p.ImageURL != "https://productexit.test/api/v1/og/listings/"+d.ID.String()+".png" {
		t.Fatalf("image = %s", p.ImageURL)
	}
	id, url, err := svc.network(models.SocialFacebookPage).publish(context.Background(), p)
	if err != nil || id != "42_1" || url == "" || !strings.Contains(fbCaption, "Mysteryco") {
		t.Fatalf("facebook: %s %s %v %q", id, url, err, fbCaption)
	}
	id, _, err = svc.network(models.SocialX).publish(context.Background(), p)
	if err != nil || id != "5" || xWeight(xText) > xTextLimit || !strings.HasSuffix(xText, "?src=social_post") {
		t.Fatalf("x: %s %v %q", id, err, xText)
	}
}
