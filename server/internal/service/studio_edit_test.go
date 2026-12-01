package service

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"testing"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

// logoPNG is a valid 1x1 PNG encoded by the same encoder the upload path uses,
// so stripping metadata leaves it byte-identical.
var logoPNG = func() []byte {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		panic(err)
	}
	return buf.Bytes()
}()

func TestEditLiveListing(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	studio := NewStudioService(pool).WithLogoDir(t.TempDir())

	var seller, other uuid.UUID
	for i, dst := range []*uuid.UUID{&seller, &other} {
		if err := pool.QueryRow(ctx, `INSERT INTO users (email, password_hash, display_name, email_verified_at) VALUES ($1, 'x', 'Seller', now()) RETURNING id`,
			"edit-"+uuid.NewString()+"@example.com").Scan(dst); err != nil {
			t.Fatal(i, err)
		}
	}
	t.Cleanup(func() {
		ctx := context.Background()
		ids := []uuid.UUID{seller, other}
		_, _ = pool.Exec(ctx, `DELETE FROM listings WHERE product_id IN (SELECT id FROM products WHERE owner_id = ANY($1))`, ids)
		_, _ = pool.Exec(ctx, `DELETE FROM products WHERE owner_id = ANY($1)`, ids)
		_, _ = pool.Exec(ctx, `DELETE FROM users WHERE id = ANY($1)`, ids)
	})

	p, err := studio.CreateProduct(ctx, seller, CreateProductInput{
		Name: "Editable", Tagline: "Before", Description: "Old copy", Category: "developer_tools",
		BillingModel: "subscription", Stage: "post_revenue",
	})
	if err != nil {
		t.Fatal(err)
	}
	var listingID uuid.UUID
	if err := pool.QueryRow(ctx, `
		INSERT INTO listings (product_id, status, asking_price_cents, sale_reason, published_at)
		VALUES ($1, 'published', 500000, 'Moving on', now()) RETURNING id`, p.ID).Scan(&listingID); err != nil {
		t.Fatal(err)
	}

	// Text can change while published.
	name, desc, cat, stack, site := "Renamed", "New copy", "finance", []string{"Go", "Postgres"}, "https://example.com"
	got, err := studio.UpdateProduct(ctx, seller, p.ID, UpdateProductInput{
		Name: &name, Description: &desc, Category: &cat, TechStack: &stack, WebsiteURL: &site,
	})
	if err != nil {
		t.Fatalf("edit live: %v", err)
	}
	if got.Name != name || got.Category != cat || len(got.TechStack) != 2 || got.WebsiteURL == nil || *got.WebsiteURL != site {
		t.Fatalf("product = %+v", got)
	}
	if !got.ContentEditable {
		t.Fatal("published listing should be editable")
	}

	// But not the stage, nor blanking required copy.
	stage := "pre_revenue"
	if _, err := studio.UpdateProduct(ctx, seller, p.ID, UpdateProductInput{Stage: &stage}); err == nil {
		t.Fatal("stage changed while live")
	} else {
		wantCode(t, err, "CONFLICT")
	}
	empty := ""
	if _, err := studio.UpdateProduct(ctx, seller, p.ID, UpdateProductInput{Description: &empty}); err == nil {
		t.Fatal("blank description accepted on live listing")
	}

	// Sale reason and inclusions change; price and terms do not.
	reason, incl := "New reason", []string{"Source code", "Domain"}
	got, err = studio.UpdateListing(ctx, seller, p.ID, UpdateListingInput{SaleReason: &reason, Inclusions: &incl})
	if err != nil {
		t.Fatalf("live copy: %v", err)
	}
	if got.Listing.SaleReason != reason || len(got.Listing.Inclusions) != 2 || got.Listing.Status != models.ListingPublished {
		t.Fatalf("listing = %+v", got.Listing)
	}
	price := int64(100)
	if _, err := studio.UpdateListing(ctx, seller, p.ID, UpdateListingInput{AskingPriceCents: &price}); err == nil {
		t.Fatal("price changed while live")
	} else {
		wantCode(t, err, "CONFLICT")
	}

	// Stats fill the boxes buyers see.
	mrr, trailing, cust, churn, nrr, costs := int64(890000), int64(6946619), 640, 540, 11800, int64(44500)
	got, err = studio.UpdateStats(ctx, seller, p.ID, UpdateStatsInput{
		MRRCents: &mrr, TrailingRevenueCents: &trailing, PayingCustomers: &cust, ChurnBps: &churn, NRRBps: &nrr,
		MonthlyCostsCents: &costs, StartedOn: "2024-01-15",
		Traction: []models.TractionSignal{{Label: "Waitlist", Value: 120}, {Label: "", Value: 0}},
	})
	if err != nil {
		t.Fatalf("stats: %v", err)
	}
	d, _, err := repos.GetPublicListing(ctx, pool, listingID)
	if err != nil {
		t.Fatal(err)
	}
	m := d.Metrics
	if m.MRRCents == nil || *m.MRRCents != mrr || m.TrailingRevenueCents == nil || *m.TrailingRevenueCents != trailing ||
		m.PayingCustomers == nil || *m.PayingCustomers != cust || m.ChurnBps == nil || *m.ChurnBps != churn ||
		m.NRRBps == nil || *m.NRRBps != nrr || m.MonthlyCostsCents == nil || *m.MonthlyCostsCents != costs {
		t.Fatalf("metrics = %+v", m)
	}
	if len(d.Traction) != 1 || d.Traction[0].Label != "Waitlist" || d.AgeMonths < 1 {
		t.Fatalf("traction = %v age = %d", d.Traction, d.AgeMonths)
	}
	if got.Stats.StartedOn != "2024-01-15" {
		t.Fatalf("startedOn = %q", got.Stats.StartedOn)
	}

	// Clearing everything hides the boxes again.
	got, err = studio.UpdateStats(ctx, seller, p.ID, UpdateStatsInput{})
	if err != nil {
		t.Fatal(err)
	}
	if got.Stats.MRRCents != nil || len(got.Stats.Traction) != 0 || got.Stats.StartedOn != "2024-01-15" {
		t.Fatalf("cleared stats = %+v", got.Stats)
	}
	for _, bad := range []UpdateStatsInput{
		{ChurnBps: i32(10001)}, {MRRCents: i64(-1)}, {StartedOn: "2999-01-01"}, {StartedOn: "yesterday"},
		{Traction: []models.TractionSignal{{Label: "A", Value: 1}, {Label: "a", Value: 2}}},
	} {
		if _, err := studio.UpdateStats(ctx, seller, p.ID, bad); err == nil {
			t.Fatalf("accepted %+v", bad)
		}
	}

	// Logo: stored, served by URL, and removable.
	got, err = studio.SaveLogo(ctx, seller, p.ID, logoPNG)
	if err != nil || got.LogoURL == "" {
		t.Fatalf("logo: %v %q", err, got.LogoURL)
	}
	body, ct, err := studio.OpenLogo(ctx, p.ID)
	if err != nil || ct != "image/png" || !bytes.Equal(body, logoPNG) {
		t.Fatalf("open logo: %v %q %d bytes", err, ct, len(body))
	}
	if d, _, _ = repos.GetPublicListing(ctx, pool, listingID); d.LogoURL != got.LogoURL {
		t.Fatalf("public logo %q != %q", d.LogoURL, got.LogoURL)
	}
	if _, err := studio.SaveLogo(ctx, seller, p.ID, []byte("GIF89a....")); err == nil {
		t.Fatal("gif accepted")
	}
	if got, err = studio.RemoveLogo(ctx, seller, p.ID); err != nil || got.LogoURL != "" {
		t.Fatalf("remove: %v %q", err, got.LogoURL)
	}
	if _, _, err := studio.OpenLogo(ctx, p.ID); err == nil {
		t.Fatal("logo still served")
	}

	// Gallery: add, reorder, serve, publish to the listing page, delete.
	got, err = studio.AddImage(ctx, seller, p.ID, logoPNG)
	if err != nil || len(got.Images) != 1 {
		t.Fatalf("add image: %v %+v", err, got.Images)
	}
	if got, err = studio.AddImage(ctx, seller, p.ID, logoPNG); err != nil || len(got.Images) != 2 {
		t.Fatalf("add second image: %v", err)
	}
	first, second := got.Images[0].ID, got.Images[1].ID
	if got, err = studio.ReorderImages(ctx, seller, p.ID, []uuid.UUID{second, first}); err != nil || got.Images[0].ID != second {
		t.Fatalf("reorder: %v %+v", err, got.Images)
	}
	if _, err := studio.ReorderImages(ctx, seller, p.ID, []uuid.UUID{first}); err == nil {
		t.Fatal("partial order accepted")
	}
	if _, err := studio.AddImage(ctx, seller, p.ID, []byte("GIF89a....")); err == nil {
		t.Fatal("gif added to gallery")
	}
	imgBody, ct, err := studio.OpenImage(ctx, first)
	if err != nil || ct != "image/png" || !bytes.Equal(imgBody, logoPNG) {
		t.Fatalf("open image: %v %q %d bytes", err, ct, len(imgBody))
	}
	if d, _, _ = repos.GetPublicListing(ctx, pool, listingID); len(d.Images) != 2 || d.Images[0].ID != second {
		t.Fatalf("public gallery = %+v", d.Images)
	}
	if got, err = studio.DeleteImage(ctx, seller, p.ID, first); err != nil || len(got.Images) != 1 {
		t.Fatalf("delete image: %v", err)
	}
	if _, _, err := studio.OpenImage(ctx, first); err == nil {
		t.Fatal("deleted image still served")
	}
	if _, err := studio.DeleteImage(ctx, other, p.ID, second); err == nil {
		t.Fatal("other seller deleted image")
	}

	// Featured video.
	got, err = studio.SetVideo(ctx, seller, p.ID, "https://youtu.be/dQw4w9WgXcQ")
	if err != nil || got.Video == nil || got.Video.Provider != "youtube" {
		t.Fatalf("set video: %v %+v", err, got.Video)
	}
	if d, _, _ = repos.GetPublicListing(ctx, pool, listingID); d.Video == nil || d.Video.EmbedURL == "" {
		t.Fatalf("public video = %+v", d.Video)
	}
	if _, err := studio.SetVideo(ctx, seller, p.ID, "https://evil.example/x.mp4"); err == nil {
		t.Fatal("unknown video host accepted")
	}
	if got, err = studio.SetVideo(ctx, seller, p.ID, ""); err != nil || got.Video != nil {
		t.Fatalf("clear video: %v %+v", err, got.Video)
	}
	// Socials and labeled links.
	got, err = studio.SetLinks(ctx, seller, p.ID, map[string]string{"github": "github.com/acme", "x": ""}, []models.LabeledLink{{Label: "Docs", URL: "https://docs.example.com"}})
	if err != nil || len(got.Socials) != 1 || got.Socials[0].URL != "https://github.com/acme" || len(got.Links) != 1 {
		t.Fatalf("set links: %v %+v %+v", err, got.Socials, got.Links)
	}
	if d, _, _ = repos.GetPublicListing(ctx, pool, listingID); len(d.Socials) != 1 || len(d.Links) != 1 {
		t.Fatalf("public links = %+v %+v", d.Socials, d.Links)
	}
	if _, err := studio.SetLinks(ctx, seller, p.ID, map[string]string{"github": "https://evil.example/acme"}, nil); err == nil {
		t.Fatal("wrong-host social accepted")
	}
	if _, err := studio.SetLinks(ctx, other, p.ID, nil, nil); err == nil {
		t.Fatal("other seller set links")
	}
	if got, err = studio.SetLinks(ctx, seller, p.ID, nil, nil); err != nil || len(got.Socials) != 0 || len(got.Links) != 0 {
		t.Fatalf("clear links: %v", err)
	}
	if _, err := studio.DeleteImage(ctx, seller, p.ID, second); err != nil {
		t.Fatal(err)
	}
	if _, _, err := studio.OpenImage(ctx, second); err == nil {
		t.Fatal("image files left")
	}

	// Other sellers can't touch it.
	if _, err := studio.UpdateStats(ctx, other, p.ID, UpdateStatsInput{}); err == nil {
		t.Fatal("other seller edited stats")
	} else {
		wantCode(t, err, "NOT_FOUND")
	}
	if _, err := studio.SaveLogo(ctx, other, p.ID, logoPNG); err == nil {
		t.Fatal("other seller set logo")
	}

	// Frozen once a deal is in progress.
	if _, err := pool.Exec(ctx, `UPDATE listings SET status = 'under_offer' WHERE id = $1`, listingID); err != nil {
		t.Fatal(err)
	}
	if _, err := studio.UpdateProduct(ctx, seller, p.ID, UpdateProductInput{Name: &name}); err == nil {
		t.Fatal("edited while under offer")
	} else {
		wantCode(t, err, "CONFLICT")
	}
	if prod, err := studio.Product(ctx, seller, p.ID); err != nil || prod.ContentEditable {
		t.Fatalf("under offer editable = %v err = %v", prod.ContentEditable, err)
	}
}

func i32(v int) *int     { return &v }
func i64(v int64) *int64 { return &v }
