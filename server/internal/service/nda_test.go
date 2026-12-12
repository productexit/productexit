package service

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/mailer"
	"github.com/productexit/productexit/server/internal/mailer/mailertest"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

func TestCleanNDASettings(t *testing.T) {
	mode, hidden, err := cleanNDASettings("builtin", []string{"tech", "identity", "tech"})
	if err != nil || mode != "builtin" || strings.Join(hidden, ",") != "identity,tech" {
		t.Fatalf("got %q %v %v, want sections de-duplicated in display order", mode, hidden, err)
	}
	if _, _, err := cleanNDASettings("builtin", nil); err == nil {
		t.Fatal("an NDA that hides nothing was accepted")
	}
	if _, _, err := cleanNDASettings("builtin", []string{"secrets"}); err == nil {
		t.Fatal("unknown section accepted")
	}
	if _, _, err := cleanNDASettings("sometimes", []string{"identity"}); err == nil {
		t.Fatal("unknown mode accepted")
	}
	if _, hidden, err := cleanNDASettings("none", nil); err != nil || len(hidden) != 0 {
		t.Fatalf("turning the NDA off: %v %v", hidden, err)
	}
}

func TestBuiltinNDAText(t *testing.T) {
	blank := BuiltinNDAText(NDAParties{Discloser: "Priya", ListingID: "L1", ListingURL: "https://x/listings/L1"})
	if !strings.Contains(blank, ndaRecipientPlaceholder) || !strings.Contains(blank, ndaDatePlaceholder) {
		t.Fatal("unsigned NDA should show placeholders")
	}
	signed := BuiltinNDAText(NDAParties{Discloser: "Priya", Recipient: "Alex Rivera", ListingID: "L1", ListingURL: "u", Date: "May 1, 2026"})
	if strings.Contains(signed, "{{") || !strings.Contains(signed, "Name: Alex Rivera") || !strings.Contains(signed, "Disclosing Party: Priya") {
		t.Fatalf("signed NDA not filled in:\n%s", signed)
	}
}

func TestNDAFlow(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	smtp := mailertest.Start(t)
	m := mailer.New(mapSettings{"SMTP_HOST": smtp.Host, "SMTP_PORT": smtp.Port, "EMAIL_FROM": "no-reply@example.com"})
	studio := NewStudioService(pool)
	listings := NewListingService(pool)
	ndas := NewNDAService(pool, nil).WithOrigin("https://productexit.test")
	notes := NewNotificationService(pool, nil, m, "https://productexit.test", "test-secret")

	seller, buyer, stranger := newUser(t, pool, "Priya Seller"), newUser(t, pool, "Alex Buyer"), newUser(t, pool, "Sam Stranger")
	cleanupUsers(t, pool, seller, buyer, stranger)

	token := "Ndatest" + strings.ReplaceAll(uuid.NewString()[:8], "-", "")
	var productID, listingID uuid.UUID
	if err := pool.QueryRow(ctx, `
		INSERT INTO products (owner_id, name, tagline, description, category, billing_model, stage, started_on, tech_stack)
		VALUES ($1, $2, 'A product.', 'The secret description', 'developer_tools', 'subscription', 'post_revenue', '2024-01-01', $3)
		RETURNING id`, seller, token, []string{token + "Lang"}).Scan(&productID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO listings (product_id, status, asking_price_cents, published_at)
		VALUES ($1, 'published', 1000000, now()) RETURNING id`, productID).Scan(&listingID); err != nil {
		t.Fatal(err)
	}

	// Not gated yet: the listing reads normally and there's nothing to sign.
	d, err := listings.Detail(ctx, listingID, nil)
	if err != nil || d.Name != token || d.NDA != nil {
		t.Fatalf("ungated listing = %q %+v %v", d.Name, d.NDA, err)
	}
	if err := ndas.Sign(ctx, listingID, buyer, esigned("Alex Buyer")); err == nil {
		t.Fatal("signed an NDA the listing doesn't have")
	}

	// A custom NDA needs its document; the built-in one doesn't.
	if _, err := studio.SetNDA(ctx, seller, productID, models.NDACustom, []string{"identity"}); err == nil {
		t.Fatal("custom NDA chosen before uploading one")
	}
	if _, err := studio.SetNDA(ctx, stranger, productID, models.NDABuiltin, []string{"identity"}); err == nil {
		t.Fatal("a stranger changed the NDA")
	}
	p, err := studio.SetNDA(ctx, seller, productID, models.NDABuiltin, []string{"tech", "identity", "description"})
	if err != nil {
		t.Fatal(err)
	}
	if p.NDA.Mode != models.NDABuiltin || strings.Join(p.NDA.Hidden, ",") != "identity,description,tech" {
		t.Fatalf("studio NDA = %+v", p.NDA)
	}

	// Visitors see the masked listing; so does search.
	d, err = listings.Detail(ctx, listingID, nil)
	if err != nil {
		t.Fatal(err)
	}
	if d.Name != models.ConfidentialName || d.Description != "" || len(d.TechStack) != 0 || d.NDA == nil || d.NDA.Unlocked {
		t.Fatalf("anonymous view leaks: name=%q desc=%q stack=%v nda=%+v", d.Name, d.Description, d.TechStack, d.NDA)
	}
	for _, q := range []string{token, token + "Lang"} {
		page, err := listings.Search(ctx, repos.ListingFilter{Query: q}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if page.Total != 0 {
			t.Fatalf("search for hidden %q found the listing", q)
		}
	}
	page, err := listings.Search(ctx, repos.ListingFilter{Query: "A product.", Limit: 100}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range page.Listings {
		if l.ID == listingID && (l.Name != models.ConfidentialName || !l.NDARequired || len(l.TechStack) != 0) {
			t.Fatalf("card leaks: %+v", l)
		}
	}

	// The seller always sees everything.
	if d, err = listings.Detail(ctx, listingID, &seller); err != nil || d.Name != token || !d.NDA.Unlocked {
		t.Fatalf("seller view = %q %+v %v", d.Name, d.NDA, err)
	}

	// Signing.
	if _, err := ndas.Agreement(ctx, listingID); err != nil {
		t.Fatal(err)
	}
	if err := ndas.Sign(ctx, listingID, seller, shownNDA(t, ndas, listingID, esigned("Priya Seller"))); err == nil {
		t.Fatal("seller signed their own NDA")
	}
	if err := ndas.Sign(ctx, listingID, buyer, shownNDA(t, ndas, listingID, esigned(" "))); err == nil {
		t.Fatal("blank signature accepted")
	}
	if err := ndas.Sign(ctx, listingID, buyer, shownNDA(t, ndas, listingID, esigned("Alex  J.  Rivera"))); err != nil {
		t.Fatal(err)
	}
	if err := ndas.Sign(ctx, listingID, buyer, shownNDA(t, ndas, listingID, esigned("Alex J. Rivera"))); err == nil {
		t.Fatal("signed twice")
	} else {
		wantCode(t, err, "CONFLICT")
	}
	d, _ = listings.Detail(ctx, listingID, &buyer)
	if d.NDA.Status != models.NDAStatusPending || d.NDA.Unlocked || d.Name != models.ConfidentialName {
		t.Fatalf("pending signer view = %q %+v", d.Name, d.NDA)
	}
	if name, _ := repos.ListingNameFor(ctx, pool, listingID, buyer); name != models.ConfidentialName {
		t.Fatalf("buyer's lists show %q before approval", name)
	}

	// Emails: the buyer's copy (without the hidden name) and the seller's notice.
	flush := func(users ...uuid.UUID) {
		t.Helper()
		if _, err := notes.sendDueTo(ctx, users); err != nil {
			t.Fatal(err)
		}
	}
	flush(buyer, seller, stranger)
	msgs := smtp.Messages()
	if len(msgs) != 2 {
		t.Fatalf("sent %d emails, want 2", len(msgs))
	}
	if !strings.Contains(msgs[0], "Name: Alex J. Rivera") || strings.Contains(msgs[0], token) {
		t.Fatalf("buyer copy wrong or leaks the name:\n%s", msgs[0])
	}
	if !strings.Contains(msgs[1], token) || !strings.Contains(msgs[1], "/studio/ndas") {
		t.Fatalf("seller notice:\n%s", msgs[1])
	}

	// Review: only the seller sees and decides.
	if got, _ := ndas.ForSeller(ctx, stranger); len(got) != 0 {
		t.Fatal("stranger sees the seller's NDAs")
	}
	list, err := ndas.ForSeller(ctx, seller)
	if err != nil || len(list) != 1 {
		t.Fatalf("seller NDAs = %v %v", list, err)
	}
	sig := list[0]
	if sig.Signer.ID != buyer || sig.SignedName != "Alex J. Rivera" || sig.Status != models.NDAStatusPending || sig.ProductName != token {
		t.Fatalf("signature = %+v", sig)
	}
	if _, err := ndas.Decide(ctx, stranger, sig.ID, true); err == nil {
		t.Fatal("stranger approved")
	} else {
		wantCode(t, err, "NOT_FOUND")
	}
	if sig, err = ndas.Decide(ctx, seller, sig.ID, true); err != nil || sig.Status != models.NDAStatusApproved || sig.DecidedAt == nil {
		t.Fatalf("approve = %+v %v", sig, err)
	}
	d, _ = listings.Detail(ctx, listingID, &buyer)
	if !d.NDA.Unlocked || d.Name != token || d.Description == "" || len(d.TechStack) != 1 {
		t.Fatalf("approved signer view = %q %+v", d.Name, d.NDA)
	}
	if name, _ := repos.ListingNameFor(ctx, pool, listingID, buyer); name != token {
		t.Fatalf("approved buyer's lists show %q", name)
	}
	flush(buyer)
	if msgs = smtp.Messages(); len(msgs) != 3 || !strings.Contains(msgs[2], token) {
		t.Fatalf("approval email missing: %d", len(msgs))
	}

	// Declining again hides it again.
	if _, err := ndas.Decide(ctx, seller, sig.ID, false); err != nil {
		t.Fatal(err)
	}
	flush(buyer)
	if msgs = smtp.Messages(); len(msgs) != 4 || !strings.Contains(msgs[3], "didn't share") || strings.Contains(msgs[3], token) {
		t.Fatalf("decline email missing or leaks the hidden name: %d", len(msgs))
	}
	if d, _ = listings.Detail(ctx, listingID, &buyer); d.NDA.Unlocked || d.NDA.Status != models.NDAStatusDeclined {
		t.Fatalf("declined view = %+v", d.NDA)
	}
	f, err := ndas.SignedDocument(ctx, seller, sig.ID)
	if err != nil || !strings.Contains(string(f.Data), "Alex J. Rivera") || !strings.HasSuffix(f.Filename, ".txt") {
		t.Fatalf("signed document = %q %v", f.Filename, err)
	}

	// Custom NDA: PDFs only; signers get it attached.
	if _, err := studio.UploadNDADocument(ctx, seller, productID, "nda.pdf", []byte("not a pdf")); err == nil {
		t.Fatal("non-PDF accepted")
	}
	pdf := []byte("%PDF-1.4\n% our NDA\n")
	if p, err = studio.UploadNDADocument(ctx, seller, productID, "Our NDA.pdf", pdf); err != nil || p.NDA.DocumentName != "Our NDA.pdf" {
		t.Fatalf("upload = %+v %v", p.NDA, err)
	}
	if _, err := studio.SetNDA(ctx, seller, productID, models.NDACustom, []string{"identity"}); err != nil {
		t.Fatal(err)
	}
	doc, err := ndas.Document(ctx, listingID)
	if err != nil || string(doc.Data) != string(pdf) {
		t.Fatalf("document = %v", err)
	}
	if err := ndas.Sign(ctx, listingID, stranger, shownNDA(t, ndas, listingID, esigned("Sam Stranger"))); err != nil {
		t.Fatal(err)
	}
	flush(stranger, seller)
	msgs = smtp.Messages()
	if copyMsg := msgs[4]; !strings.Contains(copyMsg, "multipart/mixed") || !strings.Contains(copyMsg, "SHA-256") {
		t.Fatalf("custom copy lacks the attachment or hash:\n%s", copyMsg)
	}
	list, _ = ndas.ForSeller(ctx, seller)
	if list[0].Signer.ID != stranger || list[0].Kind != models.NDACustom || list[0].DocumentName != "Our NDA.pdf" {
		t.Fatalf("custom signature = %+v", list[0])
	}
	if f, err = ndas.SignedDocument(ctx, seller, list[0].ID); err != nil || string(f.Data) != string(pdf) {
		t.Fatalf("signed custom document: %v", err)
	}

	// A new upload keeps the version the stranger signed.
	if _, err := studio.UploadNDADocument(ctx, seller, productID, "v2.pdf", []byte("%PDF-1.4\n% v2\n")); err != nil {
		t.Fatal(err)
	}
	if f, err = ndas.SignedDocument(ctx, seller, list[0].ID); err != nil || string(f.Data) != string(pdf) {
		t.Fatalf("signed version lost after re-upload: %v", err)
	}
}
