package service

import (
	"context"
	"net"
	"net/url"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/dnsverify"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/siteinfo"
)

func TestDomainTXTCheck(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	studio := NewStudioService(pool)
	records := map[string][]string{}
	var lookupErr error
	studio.lookupTXT = func(_ context.Context, name string) ([]string, error) {
		if lookupErr != nil {
			return nil, lookupErr
		}
		recs, ok := records[name]
		if !ok {
			return nil, &net.DNSError{Err: "no such host", Name: name, IsNotFound: true}
		}
		return recs, nil
	}

	var seller, other uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO users (email, password_hash, display_name, email_verified_at) VALUES ($1, 'x', 'Seller', now()) RETURNING id`,
		"domain-"+uuid.NewString()+"@example.com").Scan(&seller); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO users (email, password_hash, display_name, email_verified_at) VALUES ($1, 'x', 'Other', now()) RETURNING id`,
		"domain-other-"+uuid.NewString()+"@example.com").Scan(&other); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx := context.Background()
		ids := []uuid.UUID{seller, other}
		_, _ = pool.Exec(ctx, `DELETE FROM listings WHERE product_id IN (SELECT id FROM products WHERE owner_id = ANY($1))`, ids)
		_, _ = pool.Exec(ctx, `DELETE FROM products WHERE owner_id = ANY($1)`, ids)
		_, _ = pool.Exec(ctx, `DELETE FROM users WHERE id = ANY($1)`, ids)
	})

	product, err := studio.CreateProduct(ctx, seller, CreateProductInput{
		Name: "Domain test", Category: "developer_tools", BillingModel: "subscription", Stage: "building",
	})
	if err != nil {
		t.Fatal(err)
	}
	domain := uuid.NewString()[:8] + ".example"

	if _, err := studio.CheckDomain(ctx, seller, product.ID, dnsverify.MethodDNS); err == nil {
		t.Fatal("check before start should fail")
	} else {
		wantCode(t, err, "VALIDATION_FAILED")
	}
	if _, err := studio.StartDomainCheck(ctx, other, product.ID, domain); err == nil {
		t.Fatal("other owner")
	} else {
		wantCode(t, err, "NOT_FOUND")
	}
	if _, err := studio.StartDomainCheck(ctx, seller, product.ID, "localhost"); err == nil {
		t.Fatal("localhost accepted")
	} else {
		wantCode(t, err, "VALIDATION_FAILED")
	}

	started, err := studio.StartDomainCheck(ctx, seller, product.ID, "HTTPS://"+domain+"/docs")
	if err != nil {
		t.Fatal(err)
	}
	ch := started.DomainChallenge
	if ch == nil || ch.Domain != domain || ch.RecordHost != dnsverify.RecordHost(domain) || ch.RecordType != "TXT" {
		t.Fatalf("challenge = %+v", ch)
	}
	if domainReady(started) {
		t.Fatal("domain marked done before DNS matched")
	}

	first := ch.RecordValue
	restarted, err := studio.StartDomainCheck(ctx, seller, product.ID, domain)
	if err != nil {
		t.Fatal(err)
	}
	if restarted.DomainChallenge == nil || restarted.DomainChallenge.RecordValue == first {
		t.Fatal("restart should replace the token")
	}
	records[ch.RecordHost] = []string{first}
	if _, err := studio.CheckDomain(ctx, seller, product.ID, dnsverify.MethodDNS); err == nil {
		t.Fatal("old token matched")
	} else {
		wantCode(t, err, "VALIDATION_FAILED")
	}

	records[restarted.DomainChallenge.RecordHost] = []string{"v=spf1 include:_spf.example.com", restarted.DomainChallenge.RecordValue}
	verified, err := studio.CheckDomain(ctx, seller, product.ID, dnsverify.MethodDNS)
	if err != nil {
		t.Fatal(err)
	}
	if verified.DomainChallenge != nil {
		t.Fatal("challenge should be cleared")
	}
	if !domainReady(verified) {
		t.Fatal("domain not verified")
	}
	var ref string
	for _, src := range verified.Sources {
		if src.Kind == "domain" {
			ref = src.ExternalRef
		}
	}
	if ref != domain {
		t.Fatalf("source = %q", ref)
	}

	otherProduct, err := studio.CreateProduct(ctx, other, CreateProductInput{
		Name: "Other", Category: "developer_tools", BillingModel: "subscription", Stage: "building",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := studio.StartDomainCheck(ctx, other, otherProduct.ID, domain); err != nil {
		t.Fatal(err)
	}
	row, err := repos.DomainChallenge(ctx, pool, otherProduct.ID)
	if err != nil {
		t.Fatal(err)
	}
	records[dnsverify.RecordHost(domain)] = []string{dnsverify.RecordValue(row.Token)}
	if _, err := studio.CheckDomain(ctx, other, otherProduct.ID, dnsverify.MethodDNS); err == nil {
		t.Fatal("second product claimed the domain")
	} else {
		wantCode(t, err, "CONFLICT")
	}

	lookupErr = &net.DNSError{Err: "server misbehaving", Name: dnsverify.RecordHost(domain), IsTemporary: true}
	if _, err := studio.CheckDomain(ctx, other, otherProduct.ID, dnsverify.MethodDNS); err == nil {
		t.Fatal("lookup error ignored")
	} else {
		wantCode(t, err, "BAD_GATEWAY")
	}

	if _, err := pool.Exec(ctx, `
		INSERT INTO listings (product_id, status, asking_price_cents, published_at)
		VALUES ($1, 'published', 100000, now())`, product.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := studio.StartDomainCheck(ctx, seller, product.ID, "other.example"); err == nil {
		t.Fatal("listed product accepted a new check")
	} else {
		wantCode(t, err, "CONFLICT")
	}
}

func TestDomainMetaTagCheck(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	studio := NewStudioService(pool)
	studio.lookupTXT = func(context.Context, string) ([]string, error) {
		t.Fatal("the meta tag check looked up DNS")
		return nil, nil
	}
	var page siteinfo.Page
	var fetchErr error
	var fetched string
	studio.fetchPage = func(_ context.Context, u *url.URL) (siteinfo.Page, error) {
		fetched = u.String()
		return page, fetchErr
	}
	var seller uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO users (email, password_hash, display_name, email_verified_at) VALUES ($1, 'x', 'Seller', now()) RETURNING id`,
		"meta-"+uuid.NewString()+"@example.com").Scan(&seller); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = pool.Exec(ctx, `DELETE FROM products WHERE owner_id = $1`, seller)
		_, _ = pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, seller)
	})
	product, err := studio.CreateProduct(ctx, seller, CreateProductInput{
		Name: "Meta", Category: "developer_tools", BillingModel: "subscription", Stage: "building",
	})
	if err != nil {
		t.Fatal(err)
	}
	domain := uuid.NewString()[:8] + ".example"
	started, err := studio.StartDomainCheck(ctx, seller, product.ID, domain)
	if err != nil {
		t.Fatal(err)
	}
	tag := started.DomainChallenge.MetaTag
	refused := func(name string, method dnsverify.Method) {
		t.Helper()
		if _, err := studio.CheckDomain(ctx, seller, product.ID, method); err == nil {
			t.Fatalf("%s passed", name)
		} else {
			wantCode(t, err, "VALIDATION_FAILED")
		}
	}
	refused("unknown method", "carrier_pigeon")
	fetchErr = siteinfo.ErrBlocked
	refused("blocked address", dnsverify.MethodMeta)
	fetchErr = nil
	page = siteinfo.Page{URL: dnsverify.HomePage("elsewhere.example"), HTML: "<head>" + tag + "</head>"}
	refused("off-site redirect", dnsverify.MethodMeta)
	page = siteinfo.Page{URL: dnsverify.HomePage(domain), HTML: "<head></head><body>" + tag + "</body>"}
	refused("tag in the body", dnsverify.MethodMeta)

	page.HTML = "<head>" + tag + "</head>"
	page.URL = dnsverify.HomePage("www." + domain)
	verified, err := studio.CheckDomain(ctx, seller, product.ID, dnsverify.MethodMeta)
	if err != nil {
		t.Fatal(err)
	}
	if fetched != "https://"+domain+"/" {
		t.Fatalf("fetched %s", fetched)
	}
	if verified.DomainChallenge != nil || !domainReady(verified) {
		t.Fatal("domain not verified")
	}
	var detail string
	if err := pool.QueryRow(ctx, `SELECT detail FROM product_verifications WHERE product_id = $1 AND kind = 'domain'`, product.ID).Scan(&detail); err != nil {
		t.Fatal(err)
	}
	if detail != domain+" · Meta tag" {
		t.Fatalf("detail = %q", detail)
	}
}

func TestDomainCheckExpires(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	studio := NewStudioService(pool)
	studio.lookupTXT = func(context.Context, string) ([]string, error) {
		t.Fatal("lookup should not run for an expired check")
		return nil, nil
	}
	var seller uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO users (email, password_hash, display_name, email_verified_at) VALUES ($1, 'x', 'Seller', now()) RETURNING id`,
		"expire-"+uuid.NewString()+"@example.com").Scan(&seller); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = pool.Exec(ctx, `DELETE FROM listings WHERE product_id IN (SELECT id FROM products WHERE owner_id = $1)`, seller)
		_, _ = pool.Exec(ctx, `DELETE FROM products WHERE owner_id = $1`, seller)
		_, _ = pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, seller)
	})
	product, err := studio.CreateProduct(ctx, seller, CreateProductInput{
		Name: "Expiry", Category: "developer_tools", BillingModel: "subscription", Stage: "building",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := studio.StartDomainCheck(ctx, seller, product.ID, "expire.example"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE domain_challenges SET expires_at = $2 WHERE product_id = $1`, product.ID, time.Now().Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, err := studio.CheckDomain(ctx, seller, product.ID, dnsverify.MethodDNS); err == nil {
		t.Fatal("expired check passed")
	} else {
		wantCode(t, err, "VALIDATION_FAILED")
	}
}

func domainReady(p models.StudioProduct) bool {
	for _, item := range p.Readiness {
		if item.Key == models.ReadyDomain {
			return item.Done
		}
	}
	return false
}

func TestNoDomainProduct(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	studio := NewStudioService(pool)
	token := "zz" + uuid.NewString()[:10]
	insertListings(t, pool, token, []testListing{
		{name: "Ext", category: "developer_tools", billing: "subscription", stage: "pre_revenue", status: "published", stack: []string{"Go"}, priceCents: 500_000, daysAgo: 1},
		{name: "Web", category: "developer_tools", billing: "subscription", stage: "pre_revenue", status: "published", stack: []string{"Go"}, priceCents: 500_000, daysAgo: 2},
	})
	var ext, web, owner uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT id, owner_id FROM products WHERE name = $1`, "Ext "+token).Scan(&ext, &owner); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM products WHERE name = $1`, "Web "+token).Scan(&web); err != nil {
		t.Fatal(err)
	}
	// Bring both back to drafts so the Studio edit lock allows changes.
	if _, err := pool.Exec(ctx, `UPDATE listings SET status = 'draft' WHERE product_id = ANY($1)`, []uuid.UUID{ext, web}); err != nil {
		t.Fatal(err)
	}
	other := uuid.New()
	if _, err := studio.SetNoDomain(ctx, other, ext, ptr("mobile_app")); err == nil {
		t.Fatal("non-owner set the flag")
	}
	if _, err := studio.SetNoDomain(ctx, owner, ext, ptr("bogus")); err == nil {
		t.Fatal("bogus kind accepted")
	} else {
		wantCode(t, err, "VALIDATION_FAILED")
	}
	p, err := studio.SetNoDomain(ctx, owner, ext, ptr(models.NoDomainBrowserExtension))
	if err != nil {
		t.Fatal(err)
	}
	if p.NoDomainKind == nil || *p.NoDomainKind != models.NoDomainBrowserExtension {
		t.Fatalf("kind = %v", p.NoDomainKind)
	}
	for _, item := range p.Readiness {
		if item.Key == models.ReadyDomain && !item.Optional {
			t.Fatal("domain step still required")
		}
	}
	// The two routes are exclusive.
	if _, err := studio.StartDomainCheck(ctx, owner, ext, "ext-"+token+".example"); err == nil {
		t.Fatal("domain check started on a no-domain product")
	} else {
		wantCode(t, err, "CONFLICT")
	}
	// A verified domain can't be hidden behind the flag.
	if err := repos.MarkDomainVerified(ctx, pool, web, token+"-web.example", "x"); err != nil {
		t.Fatal(err)
	}
	if _, err := studio.SetNoDomain(ctx, owner, web, ptr(models.NoDomainOther)); err == nil {
		t.Fatal("flag set over a verified domain")
	} else {
		wantCode(t, err, "CONFLICT")
	}

	// Public output: badge on the flagged listing only.
	if _, err := pool.Exec(ctx, `UPDATE listings SET status = 'published' WHERE product_id = ANY($1)`, []uuid.UUID{ext, web}); err != nil {
		t.Fatal(err)
	}
	var extListing, webListing uuid.UUID
	_ = pool.QueryRow(ctx, `SELECT id FROM listings WHERE product_id = $1`, ext).Scan(&extListing)
	_ = pool.QueryRow(ctx, `SELECT id FROM listings WHERE product_id = $1`, web).Scan(&webListing)
	endEarlyAccess(t, pool, extListing)
	endEarlyAccess(t, pool, webListing)
	page, err := NewListingService(pool).Search(ctx, repos.ListingFilter{Query: token}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range page.Listings {
		want := l.ID == extListing
		if l.DomainUnverified != want {
			t.Fatalf("%s: domainUnverified = %v", l.Name, l.DomainUnverified)
		}
	}
	d, err := NewListingService(pool).Detail(ctx, extListing, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !d.DomainUnverified {
		t.Fatal("detail has no badge")
	}

	// A live listing can't change the flag; as a draft, clearing makes the step required again.
	if _, err := studio.SetNoDomain(ctx, owner, ext, nil); err == nil {
		t.Fatal("flag changed on a live listing")
	}
	if _, err := pool.Exec(ctx, `UPDATE listings SET status = 'draft' WHERE id = $1`, extListing); err != nil {
		t.Fatal(err)
	}
	p, err = studio.SetNoDomain(ctx, owner, ext, nil)
	if err != nil {
		t.Fatal(err)
	}
	if p.NoDomainKind != nil {
		t.Fatal("not cleared")
	}
	if domainReady(p) {
		t.Fatal("domain unexpectedly done")
	}
}
