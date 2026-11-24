package service

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/dnsverify"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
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

	if _, err := studio.CheckDomain(ctx, seller, product.ID); err == nil {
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
	if _, err := studio.CheckDomain(ctx, seller, product.ID); err == nil {
		t.Fatal("old token matched")
	} else {
		wantCode(t, err, "VALIDATION_FAILED")
	}

	records[restarted.DomainChallenge.RecordHost] = []string{"v=spf1 include:_spf.example.com", restarted.DomainChallenge.RecordValue}
	verified, err := studio.CheckDomain(ctx, seller, product.ID)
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
	if _, err := studio.CheckDomain(ctx, other, otherProduct.ID); err == nil {
		t.Fatal("second product claimed the domain")
	} else {
		wantCode(t, err, "CONFLICT")
	}

	lookupErr = &net.DNSError{Err: "server misbehaving", Name: dnsverify.RecordHost(domain), IsTemporary: true}
	if _, err := studio.CheckDomain(ctx, other, otherProduct.ID); err == nil {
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
	if _, err := studio.CheckDomain(ctx, seller, product.ID); err == nil {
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
