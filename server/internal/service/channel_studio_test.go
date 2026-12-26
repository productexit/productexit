package service

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

func TestYouTubeChannelURL(t *testing.T) {
	const id = "UCabcdefghijklmnopqrstuv"
	for in, want := range map[string]string{
		"https://www.youtube.com/@My.Handle-1":           "https://www.youtube.com/@My.Handle-1",
		" http://youtube.com/@handle/ ":                  "https://www.youtube.com/@handle",
		"m.youtube.com/@handle/videos?view=0#top":        "https://www.youtube.com/@handle",
		"https://YouTube.com/channel/" + id + "/about":   "https://www.youtube.com/channel/" + id,
		"https://www.youtube.com/c/SomeName?sub=1":       "https://www.youtube.com/c/SomeName",
		"https://www.youtube.com/user/oldname/playlists": "https://www.youtube.com/user/oldname",
		"https://www.youtube.com/@%E5%90%8D%E5%89%8Dabc": "https://www.youtube.com/@名前abc",
	} {
		if got, ok := youtubeChannelURL(in); !ok || got != want {
			t.Errorf("%q = %q, %v; want %q", in, got, ok, want)
		}
	}
	for _, in := range []string{
		"", "https://www.youtube.com", "https://www.youtube.com/", "https://www.youtube.com/watch?v=abc", "https://youtu.be/@handle",
		"https://www.youtube.com/@", "https://www.youtube.com/@a", "https://www.youtube.com/channel/", "https://www.youtube.com/channel/short",
		"https://www.youtube.com/channel/" + id + "x", "https://www.youtube.com/c/..", "https://www.youtube.com/c", "https://www.youtube.com/plainname",
		"https://youtube.com.evil.test/@handle", "https://evil.test/@handle", "https://music.youtube.com/channel/" + id,
		"https://www.youtube.com@evil.test/@handle", "https://user:pw@www.youtube.com/@handle", "https://www.youtube.com:8443/@handle",
		"javascript://www.youtube.com/@handle", "ftp://youtube.com/@handle", "https://www.youtube.com/@han%2Fdle<script>", "https://www.youtube.com//@handle",
		"https://www.youtube.com/@" + strings.Repeat("a", 31), "https://www.youtube.com/@handle\u202e", "https://www.youtube.com/@%zz",
	} {
		if got, ok := youtubeChannelURL(in); ok {
			t.Errorf("%q was accepted as %q", in, got)
		}
	}
}

func channelInput() ChannelInput {
	return ChannelInput{
		Platform: "youtube", ChannelURL: "https://www.youtube.com/@channel" + uuid.NewString()[:8], Niche: "Personal finance",
		Subscribers: i64(120_000), MonthlyViews: i64(900_000), Monetized: ptrBool(true), BrandAccount: ptrBool(true), ActiveStrikes: i32(0),
		ContentNotes: "Stock footage under licence.", MonthlyRevenueCents: i64(150_000), MonthlyProfitCents: i64(120_000),
	}
}

func TestChannelInputValidation(t *testing.T) {
	if _, err := channelInput().details(); err != nil {
		t.Fatal(err)
	}
	loss := channelInput()
	loss.MonthlyProfitCents = i64(-5_000)
	if _, err := loss.details(); err != nil {
		t.Fatalf("a loss is allowed: %v", err)
	}
	for name, edit := range map[string]func(*ChannelInput){
		"platform":            func(in *ChannelInput) { in.Platform = "tiktok" },
		"url":                 func(in *ChannelInput) { in.ChannelURL = "https://example.com/@x" },
		"no niche":            func(in *ChannelInput) { in.Niche = "  " },
		"long niche":          func(in *ChannelInput) { in.Niche = strings.Repeat("é", 81) },
		"long notes":          func(in *ChannelInput) { in.ContentNotes = strings.Repeat("é", 1001) },
		"no subscribers":      func(in *ChannelInput) { in.Subscribers = nil },
		"negative views":      func(in *ChannelInput) { in.MonthlyViews = i64(-1) },
		"huge views":          func(in *ChannelInput) { in.MonthlyViews = i64(maxChannelCount + 1) },
		"no monetized":        func(in *ChannelInput) { in.Monetized = nil },
		"no brand account":    func(in *ChannelInput) { in.BrandAccount = nil },
		"four strikes":        func(in *ChannelInput) { in.ActiveStrikes = i32(4) },
		"no strikes answer":   func(in *ChannelInput) { in.ActiveStrikes = nil },
		"no revenue":          func(in *ChannelInput) { in.MonthlyRevenueCents = nil },
		"huge revenue":        func(in *ChannelInput) { in.MonthlyRevenueCents = i64(MaxPriceCents + 1) },
		"profit over revenue": func(in *ChannelInput) { in.MonthlyProfitCents = i64(150_001) },
	} {
		in := channelInput()
		edit(&in)
		if _, err := in.details(); err == nil {
			t.Errorf("%s was accepted", name)
		} else {
			wantCode(t, err, "VALIDATION_FAILED")
		}
	}
}

func TestChannelReviewPeriod(t *testing.T) {
	now := time.Date(2026, 6, 15, 9, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		from, to string
		ok       bool
	}{
		{"2026-01-01", "2026-05-31", true},
		{"2026-06-15", "2026-06-15", true},
		{"2024-06-16", "2026-06-15", true},  // 24 months
		{"2024-06-15", "2026-06-15", false}, // and a day
		{"2026-05-02", "2026-05-01", false},
		{"2026-06-01", "2026-06-17", false},
		{"2026-02-30", "2026-03-01", false},
		{"", "2026-03-01", false},
		{"01/02/2026", "2026-03-01", false},
	} {
		if _, _, err := checkReviewPeriod(c.from, c.to, now); (err == nil) != c.ok {
			t.Errorf("%s to %s: %v", c.from, c.to, err)
		}
	}
}

const revenueCSV = "Month,Revenue\n2026-01,1500\n"

func TestChannelReviewFiles(t *testing.T) {
	csv := func(name string) UploadedFile { return UploadedFile{Filename: name, Data: []byte(revenueCSV)} }
	got, err := checkReviewFiles([]UploadedFile{
		csv("../../etc/\u202ereport\"\n.csv"), {Filename: "a.exe", Data: tinyPDF(t)}, {Filename: "shot.png", Data: tinyPNG()},
		{Filename: "note", Data: []byte("plain")}, {Filename: strings.Repeat("n", 300), Data: []byte("RIFF0000WEBPVP8 ")},
	})
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []string{"text/csv", "application/pdf", "image/png", "text/plain", "image/webp"} {
		if got[i].ContentType != want {
			t.Errorf("file %d type = %s, want %s", i, got[i].ContentType, want)
		}
	}
	if got[0].Filename != "report.csv" || len(got[4].Filename) != 200 {
		t.Errorf("names = %q, %d", got[0].Filename, len(got[4].Filename))
	}
	for name, files := range map[string][]UploadedFile{
		"none":       nil,
		"six":        {csv("1"), csv("2"), csv("3"), csv("4"), csv("5"), csv("6")},
		"empty":      {{Filename: "a.csv"}},
		"too large":  {{Filename: "a.csv", Data: bytes.Repeat([]byte("a"), MaxAttachmentBytes+1)}},
		"html":       {{Filename: "a.pdf", Data: []byte("<html><script>1</script></html>")}},
		"gif":        {{Filename: "a.png", Data: []byte("GIF89a......")}},
		"zip":        {{Filename: "a.csv", Data: []byte("PK\x03\x04junk")}},
		"binary":     {{Filename: "a.csv", Data: []byte{0, 1, 2, 3}}},
		"one is bad": {csv("ok.csv"), {Filename: "bad", Data: []byte{0}}},
	} {
		if _, err := checkReviewFiles(files); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func reviewInput() ChannelReviewInput {
	now := time.Now().UTC()
	return ChannelReviewInput{PeriodFrom: now.AddDate(0, -6, 0).Format(time.DateOnly), PeriodTo: now.AddDate(0, 0, -1).Format(time.DateOnly),
		Files: []UploadedFile{{Filename: "adsense.csv", Data: []byte(revenueCSV)}}}
}

// newChannel makes a draft channel with its details saved.
func newChannel(t *testing.T, pool *pgxpool.Pool, seller uuid.UUID) (models.StudioProduct, ChannelInput) {
	t.Helper()
	setSetting(t, pool, "channel_listings_enabled", "true")
	studio, ctx := NewStudioService(pool), context.Background()
	p, err := studio.CreateProduct(ctx, seller, CreateProductInput{Name: "Money Minute", Tagline: "A channel.", Category: "education",
		BillingModel: "subscription", Stage: "post_revenue", AssetType: models.AssetSocialChannel})
	if err != nil {
		t.Fatal(err)
	}
	if p.Channel != nil || p.ChannelReview != nil || p.Stage != models.StagePreRevenue {
		t.Fatalf("new channel = %+v", p)
	}
	in := channelInput()
	if p, err = studio.SaveChannel(ctx, seller, p.ID, in); err != nil {
		t.Fatal(err)
	}
	return p, in
}

// finishChannel completes the rest of the checklist.
func finishChannel(t *testing.T, pool *pgxpool.Pool, seller, id uuid.UUID) models.StudioProduct {
	t.Helper()
	studio, ctx := NewStudioService(pool), context.Background()
	if _, err := studio.UpdateProduct(ctx, seller, id, UpdateProductInput{Description: strPtr("Weekly videos.")}); err != nil {
		t.Fatal(err)
	}
	if _, err := studio.UpdateListing(ctx, seller, id, UpdateListingInput{AskingPriceCents: i64(4_000_000), SaleReason: strPtr("Moving on."),
		SupportDays: i32(30), NonCompeteMonths: i32(12), Signing: esigned("Seller")}); err != nil {
		t.Fatal(err)
	}
	p, err := studio.ConfirmPrice(ctx, seller, id)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func channelReady(p models.StudioProduct) bool {
	return itemByKey(p.Readiness, models.ReadyChannelReview) != nil && itemByKey(p.Readiness, models.ReadyChannelReview).Done
}

func TestSaveChannel(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	studio := NewStudioService(pool)
	seller, other := newUser(t, pool, "Seller"), newUser(t, pool, "Other")
	cleanupUsers(t, pool, seller, other)
	p, in := newChannel(t, pool, seller)

	c := p.Channel
	if c == nil || c.ChannelURL != in.ChannelURL || c.Subscribers != 120_000 || !c.Monetized || *c.MonthlyProfitCents != 120_000 || p.ChannelReview != nil {
		t.Fatalf("channel = %+v", c)
	}
	if p.Stage != models.StagePostRevenue || p.SuggestedRange != nil || p.SuggestedPriceCents != 0 {
		t.Fatalf("stage %s, suggestions %v %d", p.Stage, p.SuggestedRange, p.SuggestedPriceCents)
	}
	free := in
	free.MonthlyRevenueCents, free.MonthlyProfitCents, free.Monetized = i64(0), nil, ptrBool(false)
	if p, err := studio.SaveChannel(ctx, seller, p.ID, free); err != nil || p.Stage != models.StagePreRevenue || p.Channel.MonthlyProfitCents != nil {
		t.Fatalf("no revenue: %v %+v", err, p)
	}

	_, err := studio.SaveChannel(ctx, other, p.ID, in)
	wantCode(t, err, "NOT_FOUND")
	_, err = studio.SaveChannel(ctx, seller, uuid.New(), in)
	wantCode(t, err, "NOT_FOUND")

	app, err := studio.CreateProduct(ctx, seller, CreateProductInput{Name: "App", Category: "developer_tools", BillingModel: "subscription", Stage: "building"})
	if err != nil {
		t.Fatal(err)
	}
	if app.Channel != nil || app.ChannelReview != nil {
		t.Fatalf("an app has a channel: %+v", app)
	}
	_, err = studio.SaveChannel(ctx, seller, app.ID, in)
	wantCode(t, err, "CONFLICT")
	_, err = studio.SendChannelReview(ctx, seller, app.ID, reviewInput())
	wantCode(t, err, "CONFLICT")
	_, err = studio.WithdrawChannelReview(ctx, seller, app.ID)
	wantCode(t, err, "CONFLICT")

	// Text is filtered only when it changes.
	bad := listedTerm(t)
	dirty := in
	dirty.ContentNotes = bad
	_, err = studio.SaveChannel(ctx, seller, p.ID, dirty)
	wantCode(t, err, CodeObjectionableContent)
	exec(t, pool, `UPDATE channel_details SET content_notes = $2 WHERE product_id = $1`, p.ID, bad)
	if _, err := studio.SaveChannel(ctx, seller, p.ID, dirty); err != nil {
		t.Fatalf("unchanged text blocked an edit: %v", err)
	}
	dirty.Niche = bad
	_, err = studio.SaveChannel(ctx, seller, p.ID, dirty)
	wantCode(t, err, CodeObjectionableContent)
}

// A channel can't reach anything that would give it verified figures or a domain.
func TestChannelRefusesSoftwareEndpoints(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	studio := NewStudioService(pool)
	seller, other := newUser(t, pool, "Seller"), newUser(t, pool, "Other")
	cleanupUsers(t, pool, seller, other)
	p, _ := newChannel(t, pool, seller)
	kind := models.NoDomainOther
	rev := NewRevenueService(pool, mapSettings{}, plainSealer{}, nil, RevenueOptions{StateKey: "k"})
	traffic := NewTrafficService(pool, nil, nil, nil)

	for name, call := range map[string]func(uuid.UUID) error{
		"stats": func(u uuid.UUID) error {
			_, err := studio.UpdateStats(ctx, u, p.ID, UpdateStatsInput{MRRCents: i64(1)})
			return err
		},
		"domain":    func(u uuid.UUID) error { _, err := studio.StartDomainCheck(ctx, u, p.ID, "example.com"); return err },
		"no domain": func(u uuid.UUID) error { _, err := studio.SetNoDomain(ctx, u, p.ID, &kind); return err },
		"paddle":    func(u uuid.UUID) error { return rev.ConnectAPIKey(ctx, u, p.ID, "paddle", "key") },
		"stripe":    func(u uuid.UUID) error { _, err := rev.StripeAuthorizeURL(ctx, u, p.ID); return err },
		"stripe callback": func(u uuid.UUID) error {
			_, err := rev.StripeCallback(ctx, "code", rev.signState(p.ID, u, time.Now()))
			return err
		},
		"plausible": func(u uuid.UUID) error { return traffic.ConnectPlausible(ctx, u, p.ID, "key", "example.com") },
	} {
		t.Run(name, func(t *testing.T) {
			wantCode(t, call(seller), "CONFLICT")
			wantCode(t, call(other), "NOT_FOUND")
		})
	}
}

func TestChannelReviewLifecycle(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	studio, admin := NewStudioService(pool), NewAdminService(pool)
	seller, other := newUser(t, pool, "Seller"), newUser(t, pool, "Other")
	cleanupUsers(t, pool, seller, other)
	adminID, support := newStaff(t, pool, models.RoleAdmin), newStaff(t, pool, models.RoleSupport)
	p, in := newChannel(t, pool, seller)
	must := func(p models.StudioProduct, err error) models.StudioProduct {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	decide := func(id uuid.UUID, decision, reason string) models.AdminChannelReview {
		t.Helper()
		r, err := admin.DecideChannelReview(ctx, adminID, id, decision, reason)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}

	_, err := studio.SendChannelReview(ctx, other, p.ID, reviewInput())
	wantCode(t, err, "NOT_FOUND")
	_, err = studio.WithdrawChannelReview(ctx, other, p.ID)
	wantCode(t, err, "NOT_FOUND")
	_, err = studio.WithdrawChannelReview(ctx, seller, p.ID)
	wantCode(t, err, "CONFLICT")
	exec(t, pool, `UPDATE users SET email_verified_at = NULL WHERE id = $1`, seller)
	_, err = studio.SendChannelReview(ctx, seller, p.ID, reviewInput())
	wantCode(t, err, "EMAIL_NOT_VERIFIED")
	exec(t, pool, `UPDATE users SET email_verified_at = now() WHERE id = $1`, seller)

	p = must(studio.SendChannelReview(ctx, seller, p.ID, reviewInput()))
	r := p.ChannelReview
	if r == nil || r.Status != models.ChannelReviewPending || r.MonthlyRevenueCents != 150_000 || r.PeriodFrom != reviewInput().PeriodFrom ||
		len(r.Files) != 1 || r.Files[0].FileName != "adsense.csv" || r.Files[0].ContentType != "text/csv" || r.Files[0].SizeBytes != len(revenueCSV) {
		t.Fatalf("review = %+v", r)
	}
	_, err = studio.SendChannelReview(ctx, seller, p.ID, reviewInput())
	wantCode(t, err, "CONFLICT")
	if channelReady(p) {
		t.Fatal("a pending review completed the checklist")
	}

	// Staff: admins only, with the seller and other claims to the channel.
	for _, u := range []uuid.UUID{support, seller} {
		_, err = admin.ChannelReviews(ctx, u, "")
		wantCode(t, err, "FORBIDDEN")
		_, err = admin.DecideChannelReview(ctx, u, r.ID, "approve", "")
		wantCode(t, err, "FORBIDDEN")
		_, err = admin.ChannelReviewFile(ctx, u, r.ID, r.Files[0].ID)
		wantCode(t, err, "FORBIDDEN")
	}
	_, err = admin.ChannelReviews(ctx, adminID, "withdrawn")
	wantCode(t, err, "VALIDATION_FAILED")
	twin, twinIn := newChannel(t, pool, other)
	twinIn.ChannelURL = strings.Replace(in.ChannelURL, "@channel", "@CHANNEL", 1)
	must(studio.SaveChannel(ctx, other, twin.ID, twinIn))
	find := func(status string) *models.AdminChannelReview {
		t.Helper()
		list, err := admin.ChannelReviews(ctx, adminID, status)
		if err != nil {
			t.Fatal(err)
		}
		for i := range list {
			if list[i].ID == r.ID {
				return &list[i]
			}
		}
		return nil
	}
	a := find("")
	if a == nil || a.SellerID != seller || a.SellerName != "Seller" || !strings.Contains(a.SellerEmail, "@") || a.ChannelURL != in.ChannelURL ||
		a.Currency != "USD" || a.ProductID != p.ID || a.OtherProducts != 1 || len(a.Files) != 1 {
		t.Fatalf("admin review = %+v", a)
	}
	f, err := admin.ChannelReviewFile(ctx, adminID, r.ID, r.Files[0].ID)
	if err != nil || string(f.Data) != revenueCSV {
		t.Fatalf("file = %q, %v", f.Data, err)
	}
	_, err = admin.ChannelReviewFile(ctx, adminID, uuid.New(), r.Files[0].ID)
	wantCode(t, err, "NOT_FOUND")

	// Decisions.
	_, err = admin.DecideChannelReview(ctx, adminID, r.ID, "decline", "  ")
	wantCode(t, err, "VALIDATION_FAILED")
	_, err = admin.DecideChannelReview(ctx, adminID, r.ID, "maybe", "")
	wantCode(t, err, "VALIDATION_FAILED")
	_, err = admin.DecideChannelReview(ctx, adminID, uuid.New(), "approve", "")
	wantCode(t, err, "NOT_FOUND")
	if d := decide(r.ID, "decline", "One month only."); d.Status != models.ChannelReviewDeclined || d.Reason != "One month only." || d.DecidedAt == nil {
		t.Fatalf("declined = %+v", d)
	}
	_, err = admin.DecideChannelReview(ctx, adminID, r.ID, "approve", "")
	wantCode(t, err, "CONFLICT")
	if find("declined") == nil || find("") != nil {
		t.Fatal("the declined review is in the wrong list")
	}
	if p = must(studio.Product(ctx, seller, p.ID)); p.ChannelReview.Reason != "One month only." || channelReady(p) {
		t.Fatalf("after decline = %+v", p.ChannelReview)
	}
	if n := outboxCount(t, pool, seller, "channel_review_declined"); n != 1 {
		t.Fatalf("declined emails = %d", n)
	}
	p = must(studio.SendChannelReview(ctx, seller, p.ID, reviewInput()))
	decide(p.ChannelReview.ID, "approve", "ignored")
	if p = must(studio.Product(ctx, seller, p.ID)); !channelReady(p) || p.ChannelReview.Status != models.ChannelReviewApproved || p.ChannelReview.Reason != "" || p.RevenueVerified {
		t.Fatalf("after approval = %+v", p.ChannelReview)
	}
	var link string
	if err := pool.QueryRow(ctx, `SELECT link FROM notifications WHERE user_id = $1 AND kind = 'channel_review_approved'`, seller).Scan(&link); err != nil || link != "/studio/listings/"+p.ID.String() {
		t.Fatalf("notification link = %q, %v", link, err)
	}
	for action, want := range map[string]int{"channel_review.approved": 1, "channel_review.declined": 1, "channel_review.file_downloaded": 1} {
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM audit_log WHERE actor_id = $1 AND action = $2`, adminID, action).Scan(&n); err != nil || n != want {
			t.Errorf("%s audits = %d, %v", action, n, err)
		}
	}
	var verified int
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM product_verifications WHERE product_id = $1`, p.ID).Scan(&verified); err != nil || verified != 0 {
		t.Fatalf("an approval wrote %d verifications, %v", verified, err)
	}

	// Other edits keep the approval; the link and the revenue end it.
	in.Subscribers = i64(130_000)
	if p = must(studio.SaveChannel(ctx, seller, p.ID, in)); !channelReady(p) {
		t.Fatal("an unrelated edit ended the review")
	}
	in.MonthlyRevenueCents = i64(200_000)
	if p = must(studio.SaveChannel(ctx, seller, p.ID, in)); channelReady(p) || p.ChannelReview.Status != models.ChannelReviewSuperseded {
		t.Fatalf("after a revenue change = %+v", p.ChannelReview)
	}
	in.MonthlyRevenueCents = i64(150_000)
	if p = must(studio.SaveChannel(ctx, seller, p.ID, in)); channelReady(p) {
		t.Fatal("a superseded approval came back")
	}
	pending := must(studio.SendChannelReview(ctx, seller, p.ID, reviewInput())).ChannelReview.ID
	in.ChannelURL += "x"
	if p = must(studio.SaveChannel(ctx, seller, p.ID, in)); p.ChannelReview.ID != pending || p.ChannelReview.Status != models.ChannelReviewWithdrawn {
		t.Fatalf("after a link change = %+v", p.ChannelReview)
	}
	_, err = admin.DecideChannelReview(ctx, adminID, pending, "approve", "")
	wantCode(t, err, "CONFLICT")
	p = must(studio.SendChannelReview(ctx, seller, p.ID, reviewInput()))
	if p = must(studio.WithdrawChannelReview(ctx, seller, p.ID)); p.ChannelReview.Status != models.ChannelReviewWithdrawn {
		t.Fatalf("after withdrawing = %+v", p.ChannelReview)
	}

	// The figure is in the listing's currency, so changing that ends an approval too.
	p = must(studio.SendChannelReview(ctx, seller, p.ID, reviewInput()))
	decide(p.ChannelReview.ID, "approve", "")
	if p = must(studio.UpdateListing(ctx, seller, p.ID, UpdateListingInput{Currency: strPtr("USD")})); !channelReady(p) {
		t.Fatal("saving the same currency ended the review")
	}
	if p = must(studio.UpdateListing(ctx, seller, p.ID, UpdateListingInput{Currency: strPtr("EUR")})); channelReady(p) || p.ChannelReview.Status != models.ChannelReviewSuperseded {
		t.Fatalf("after a currency change = %+v", p.ChannelReview)
	}

	// Nothing to review without revenue.
	in.MonthlyRevenueCents, in.MonthlyProfitCents = i64(0), nil
	must(studio.SaveChannel(ctx, seller, p.ID, in))
	_, err = studio.SendChannelReview(ctx, seller, p.ID, reviewInput())
	wantCode(t, err, "CONFLICT")
}

func TestPublishChannel(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	studio, admin := NewStudioService(pool), NewAdminService(pool)
	seller := newUser(t, pool, "Seller")
	cleanupUsers(t, pool, seller)
	adminID := newStaff(t, pool, models.RoleAdmin)
	setSetting(t, pool, "listing_review_mode", `"off"`)
	p, in := newChannel(t, pool, seller)
	finishChannel(t, pool, seller, p.ID)

	_, err := studio.Publish(ctx, seller, p.ID)
	wantCode(t, err, "CONFLICT") // no revenue review
	p, err = studio.SendChannelReview(ctx, seller, p.ID, reviewInput())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := admin.DecideChannelReview(ctx, adminID, p.ChannelReview.ID, "approve", ""); err != nil {
		t.Fatal(err)
	}
	exec(t, pool, `UPDATE channel_revenue_reviews SET decided_at = now() - interval '91 days' WHERE id = $1`, p.ChannelReview.ID)
	_, err = studio.Publish(ctx, seller, p.ID)
	wantCode(t, err, "CONFLICT") // too old
	exec(t, pool, `UPDATE channel_revenue_reviews SET decided_at = now() - interval '89 days' WHERE id = $1`, p.ChannelReview.ID)

	setSetting(t, pool, "channel_listings_enabled", "false")
	_, err = studio.Publish(ctx, seller, p.ID)
	wantCode(t, err, "CONFLICT")
	if !strings.Contains(err.Error(), "Social channels") {
		t.Fatalf("switched off: %v", err)
	}
	setSetting(t, pool, "channel_listings_enabled", "true")
	if p, err = studio.Publish(ctx, seller, p.ID); err != nil || p.Listing.Status != models.ListingPublished {
		t.Fatalf("publish: %v", err)
	}

	// While live, what buyers rely on is locked and the rest isn't.
	for _, status := range []string{models.ListingPublished, models.ListingPendingReview} {
		exec(t, pool, `UPDATE listings SET status = $2 WHERE id = $1`, p.Listing.ID, status)
		for name, edit := range map[string]func(*ChannelInput){
			"url":       func(in *ChannelInput) { in.ChannelURL += "x" },
			"revenue":   func(in *ChannelInput) { in.MonthlyRevenueCents = i64(150_001) },
			"zero":      func(in *ChannelInput) { in.MonthlyRevenueCents, in.MonthlyProfitCents = i64(0), nil },
			"monetized": func(in *ChannelInput) { in.Monetized = ptrBool(false) },
			"brand":     func(in *ChannelInput) { in.BrandAccount = ptrBool(false) },
		} {
			locked := in
			edit(&locked)
			if _, err := studio.SaveChannel(ctx, seller, p.ID, locked); err == nil {
				t.Errorf("%s changed while %s", name, status)
			} else {
				wantCode(t, err, "CONFLICT")
			}
		}
		in.Subscribers, in.ActiveStrikes = i64(*in.Subscribers+1), i32(1)
		if p, err = studio.SaveChannel(ctx, seller, p.ID, in); err != nil || p.Channel.Subscribers != *in.Subscribers || p.Stage != models.StagePostRevenue || !channelReady(p) {
			t.Fatalf("edit while %s: %v", status, err)
		}
	}
	exec(t, pool, `UPDATE listings SET status = 'published' WHERE id = $1`, p.Listing.ID)

	// A newer approval refreshes the date buyers see.
	if p, err = studio.SendChannelReview(ctx, seller, p.ID, reviewInput()); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.DecideChannelReview(ctx, adminID, p.ChannelReview.ID, "approve", ""); err != nil {
		t.Fatal(err)
	}
	endEarlyAccess(t, pool, p.Listing.ID)
	d, err := NewListingService(pool).Detail(ctx, p.Listing.ID, nil)
	if err != nil || d.Channel == nil || d.Channel.RevenueReviewedAt == nil || time.Since(*d.Channel.RevenueReviewedAt) > time.Hour {
		t.Fatalf("public channel = %+v, %v", d.Channel, err)
	}

	exec(t, pool, `UPDATE listings SET status = 'under_offer' WHERE id = $1`, p.Listing.ID)
	_, err = studio.SaveChannel(ctx, seller, p.ID, in)
	wantCode(t, err, "CONFLICT")
	_, err = studio.SendChannelReview(ctx, seller, p.ID, reviewInput())
	wantCode(t, err, "CONFLICT")
	exec(t, pool, `UPDATE listings SET status = 'published' WHERE id = $1`, p.Listing.ID)

	// Declining newer exports ends the earlier approval too.
	if p, err = studio.SendChannelReview(ctx, seller, p.ID, reviewInput()); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.DecideChannelReview(ctx, adminID, p.ChannelReview.ID, "decline", "The export doesn't match."); err != nil {
		t.Fatal(err)
	}
	if d, err = NewListingService(pool).Detail(ctx, p.Listing.ID, nil); err != nil || d.Channel == nil || d.Channel.RevenueReviewedAt != nil {
		t.Fatalf("after a declined refresh = %+v, %v", d.Channel, err)
	}

	// Staff can't approve a waiting channel while channels are off.
	exec(t, pool, `UPDATE listings SET status = 'pending_review', submitted_at = now() WHERE id = $1`, p.Listing.ID)
	setSetting(t, pool, "channel_listings_enabled", "false")
	wantCode(t, admin.ApproveListing(ctx, adminID, p.Listing.ID), "CONFLICT")
	setSetting(t, pool, "channel_listings_enabled", "true")
	if err := admin.ApproveListing(ctx, adminID, p.Listing.ID); err != nil {
		t.Fatal(err)
	}
}

// The exports are the seller's private data: a sale never passes them on.
func TestChannelReviewStaysWithTheSeller(t *testing.T) {
	acc, _ := newTestAccount(t)
	pool, ctx := acc.pool, context.Background()
	studio, admin := NewStudioService(pool), NewAdminService(pool)
	seller, buyer := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
	cleanupUsers(t, pool, seller, buyer)
	adminID := newStaff(t, pool, models.RoleAdmin)
	p, _ := newChannel(t, pool, seller)
	finishChannel(t, pool, seller, p.ID)
	send := func() uuid.UUID {
		t.Helper()
		p, err := studio.SendChannelReview(ctx, seller, p.ID, reviewInput())
		if err != nil {
			t.Fatal(err)
		}
		return p.ChannelReview.ID
	}
	approved := send()
	if _, err := admin.DecideChannelReview(ctx, adminID, approved, "approve", ""); err != nil {
		t.Fatal(err)
	}
	p, err := studio.Publish(ctx, seller, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	waiting := send()

	var offerID uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO offers (listing_id, buyer_id, amount_cents, currency, status)
		VALUES ($1, $2, 4000000, 'USD', 'accepted') RETURNING id`, p.Listing.ID, buyer).Scan(&offerID); err != nil {
		t.Fatal(err)
	}
	dealID, err := repos.CreateDeal(ctx, pool, repos.NewDeal{ListingID: p.Listing.ID, OfferID: &offerID, BuyerID: buyer, SellerID: seller,
		AmountCents: 4_000_000, AskingPriceCents: 4_000_000, Currency: "USD", FeeBps: 500, InspectionDays: 14}, nil)
	if err != nil {
		t.Fatal(err)
	}
	d, err := repos.GetDeal(ctx, pool, dealID)
	if err != nil {
		t.Fatal(err)
	}
	if err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if err := repos.TransferProductOwnership(ctx, tx, d); err != nil {
			return err
		}
		return repos.SetListingStatus(ctx, tx, p.Listing.ID, models.ListingSold)
	}); err != nil {
		t.Fatal(err)
	}

	bought, err := studio.Product(ctx, buyer, p.ID)
	if err != nil || bought.Channel == nil || bought.ChannelReview != nil {
		t.Fatalf("the buyer's product: review %+v, %v", bought.ChannelReview, err)
	}
	archived, err := studio.ArchiveProduct(ctx, seller, p.ID)
	if err != nil || archived.Channel == nil || archived.ChannelReview != nil || archived.SuggestedPriceCents != 0 {
		t.Fatalf("the archive: review %+v, %v", archived.ChannelReview, err)
	}
	_, err = studio.WithdrawChannelReview(ctx, buyer, p.ID)
	wantCode(t, err, "CONFLICT")
	_, err = studio.SendChannelReview(ctx, buyer, p.ID, reviewInput())
	wantSoldProduct(t, err)
	_, err = admin.DecideChannelReview(ctx, adminID, waiting, "approve", "") // withdrawn by the sale
	wantCode(t, err, "CONFLICT")
	if r, err := repos.AdminChannelReview(ctx, pool, approved); err != nil || r.SellerID != seller {
		t.Fatalf("staff see the seller as %v, %v", r.SellerID, err)
	}

	// Export: the details for both, the reviews and files for the seller only.
	for _, c := range []struct {
		user           uuid.UUID
		details, files int
	}{{seller, 1, 2}, {buyer, 1, 0}} {
		if docs := exportDocs(t, pool, c.user, "channels.json"); len(docs) != c.details {
			t.Errorf("channels = %v", docs)
		}
		docs := exportDocs(t, pool, c.user, "channel_reviews.json")
		if len(docs) != c.files {
			t.Errorf("reviews = %v, want %d", docs, c.files)
		}
		for _, doc := range docs {
			wantNoKeys(t, "channel review", doc, "decided_by")
		}
		if files, err := repos.ChannelFilesForExport(ctx, pool, c.user); err != nil || len(files) != c.files {
			t.Errorf("files = %d, %v, want %d", len(files), err, c.files)
		}
	}
	zipped, err := acc.buildZIP(ctx, seller)
	if err != nil || !bytes.Contains(zipped, []byte("-adsense.csv")) {
		t.Errorf("the seller's ZIP lacks the export: %v", err)
	}

	// Anonymising the buyer leaves the seller's files; the seller's own removes them.
	count := func() (n int) {
		t.Helper()
		if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM channel_revenue_files f JOIN channel_revenue_reviews r ON r.id = f.review_id
			WHERE r.product_id = $1`, p.ID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if err := repos.ClearPersonalRecords(ctx, pool, buyer); err != nil || count() != 2 {
		t.Fatalf("after the buyer left: %d files, %v", count(), err)
	}
	if err := repos.ClearPersonalRecords(ctx, pool, seller); err != nil || count() != 0 {
		t.Fatalf("after the seller left: %d files, %v", count(), err)
	}
	if _, err := repos.AdminChannelReview(ctx, pool, approved); err != nil {
		t.Fatalf("the decision's record is gone: %v", err)
	}
}

func TestClearPersonalRecordsWithdrawsWaitingChannelReview(t *testing.T) {
	pool := newTestPool(t)
	seller := newUser(t, pool, "Seller")
	cleanupUsers(t, pool, seller)
	p, _ := newChannel(t, pool, seller)
	ctx := context.Background()
	if _, err := NewStudioService(pool).SendChannelReview(ctx, seller, p.ID, reviewInput()); err != nil {
		t.Fatal(err)
	}
	if err := repos.ClearPersonalRecords(ctx, pool, seller); err != nil {
		t.Fatal(err)
	}
	if r, err := repos.LatestChannelReview(ctx, pool, p.ID, seller); err != nil || r.Status != models.ChannelReviewWithdrawn || len(r.Files) != 0 {
		t.Fatalf("review = %+v, %v", r, err)
	}
}

func TestAdminChannelListingsSetting(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	svc := NewAdminService(pool)
	adminID, support := newStaff(t, pool, models.RoleAdmin), newStaff(t, pool, models.RoleSupport)
	setSetting(t, pool, "channel_listings_enabled", "false")
	_, err := svc.ChannelListings(ctx, support)
	wantCode(t, err, "FORBIDDEN")
	_, err = svc.SetChannelListings(ctx, support, true)
	wantCode(t, err, "FORBIDDEN")
	if got, err := svc.ChannelListings(ctx, adminID); err != nil || got.Enabled {
		t.Fatalf("before = %+v, %v", got, err)
	}
	if got, err := svc.SetChannelListings(ctx, adminID, true); err != nil || !got.Enabled {
		t.Fatalf("set = %+v, %v", got, err)
	}
	if got, err := svc.ChannelListings(ctx, adminID); err != nil || !got.Enabled {
		t.Fatalf("after = %+v, %v", got, err)
	}
	var from, to string
	if err := pool.QueryRow(ctx, `SELECT data->>'from', data->>'to' FROM audit_log WHERE actor_id = $1 AND action = 'settings.channel_listings_changed'`, adminID).
		Scan(&from, &to); err != nil || from != "false" || to != "true" {
		t.Fatalf("audit = %s to %s, %v", from, to, err)
	}
}

func TestChannelRefusesGitHub(t *testing.T) {
	inst, repo, ghUser := githubTestIDs()
	svc, _ := testGitHubService(t, &fakeGitHub{installID: inst, repoID: repo, owner: "seller-co", login: "seller-gh", userID: ghUser}, "whsec")
	pool, ctx := svc.pool, context.Background()
	seller := newUser(t, pool, "Seller")
	cleanupUsers(t, pool, seller)
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM github_installations WHERE id = $1`, inst) })
	exec(t, pool, `INSERT INTO github_installations (id, user_id, account_login, account_type) VALUES ($1, $2, 'seller-co', 'User')`, inst, seller)
	p, _ := newChannel(t, pool, seller)
	_, err := svc.InstallURL(ctx, seller, p.ID)
	wantCode(t, err, "CONFLICT")
	_, err = svc.LinkRepo(ctx, seller, p.ID, inst, repo)
	wantCode(t, err, "CONFLICT")
}
