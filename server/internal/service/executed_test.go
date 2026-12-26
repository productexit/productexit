package service

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"

	"github.com/productexit/productexit/server/internal/emailtpl"
	"github.com/productexit/productexit/server/internal/mailer"
	"github.com/productexit/productexit/server/internal/mailer/mailertest"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/storage"
)

// failingStore fails or panics on writes until told otherwise.
type failingStore struct {
	storage.Store
	puts  int
	after int // writes that succeed before failing
	panic bool
	onPut func()
}

func (f *failingStore) Put(ctx context.Context, key string, body []byte, contentType string) error {
	f.puts++
	if f.onPut != nil {
		f.onPut()
	}
	if f.puts > f.after {
		if f.panic {
			panic("storage broke")
		}
		return errors.New("storage is down")
	}
	return f.Store.Put(ctx, key, body, contentType)
}

func pdfAttachments(t *testing.T, pdf []byte) map[string]string {
	t.Helper()
	list, err := api.ExtractAttachmentsRaw(t.Context(), bytes.NewReader(pdf), "", nil, model.NewStatelessConfiguration())
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, a := range list {
		data, err := io.ReadAll(a)
		if err != nil {
			t.Fatal(err)
		}
		out[a.FileName] = string(data)
	}
	return out
}

// documentsOf maps the user's documents by agreement kind, or by kind.
func documentsOf(t *testing.T, s *ExecutedDocumentService, user uuid.UUID) map[string]models.ExecutedDocument {
	t.Helper()
	docs, err := s.Mine(context.Background(), user)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]models.ExecutedDocument{}
	for _, d := range docs {
		key := d.AgreementKind
		if key == "" {
			key = d.Kind
		}
		out[key] = d
	}
	return out
}

func generate(t *testing.T, s *ExecutedDocumentService, want int, users ...uuid.UUID) {
	t.Helper()
	n, err := s.generateFor(context.Background(), users)
	if err != nil || n != want {
		t.Fatalf("generated %d documents, want %d (%v)", n, want, err)
	}
}

func userEmail(t *testing.T, pool *pgxpool.Pool, id uuid.UUID) string {
	t.Helper()
	var email string
	if err := pool.QueryRow(context.Background(), `SELECT email FROM users WHERE id = $1`, id).Scan(&email); err != nil {
		t.Fatal(err)
	}
	return email
}

func TestExecutedDealDocuments(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	blobs := storage.NewLocal(t.TempDir())
	executed := NewExecutedDocumentService(pool, nil, blobs)
	offers, deals := NewOfferService(pool), NewDealService(pool)
	structures := NewDealStructuresService(pool, nil)
	seller, buyer, other := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer"), newUser(t, pool, "Stranger")
	cleanupUsers(t, pool, seller, buyer, other)

	listing := publishedListing(t, pool, seller, "published")
	exec(t, pool, `UPDATE listings SET use_loi = true WHERE id = $1`, listing)
	ref, err := offers.MakeOffer(ctx, buyer, listing, MakeOfferInput{AmountCents: 400_000})
	if err != nil {
		t.Fatal(err)
	}
	dealID, err := offers.Accept(ctx, seller, ref.ID, AcceptOfferInput{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { exec(t, pool, `DELETE FROM deal_fee_receivables WHERE deal_id = $1`, dealID) })
	draft := LOIInput{
		AmountCents: 400_000, Assets: "The repo", DDDays: 21, ExclusivityDays: 14,
		TargetClose: time.Now().UTC().AddDate(0, 0, 40).Format("2006-01-02"), GoverningLaw: "Delaware",
	}
	if _, err := deals.EditLOI(ctx, seller, dealID, draft); err != nil {
		t.Fatal(err)
	}
	// A signature that an edit voids must not appear on the executed copy.
	if _, err := deals.SignLOI(ctx, buyer, dealID, shownLOI(t, pool, buyer, dealID, signedFrom("Voided Name", "192.0.2.66"))); err != nil {
		t.Fatal(err)
	}
	draft.Conditions = "Board approval"
	if _, err := deals.EditLOI(ctx, seller, dealID, draft); err != nil {
		t.Fatal(err)
	}
	if _, err := deals.SignLOI(ctx, buyer, dealID, shownLOI(t, pool, buyer, dealID, signedFrom("Buyer Name", "203.0.113.1"))); err != nil {
		t.Fatal(err)
	}
	generate(t, executed, 0, buyer, seller) // one signature is not enough
	if _, err := deals.SignLOI(ctx, seller, dealID, shownLOI(t, pool, seller, dealID, signedFrom("Seller Name", "198.51.100.2"))); err != nil {
		t.Fatal(err)
	}

	// The attempt is on record before the work starts, so a document that takes
	// the whole process down waits instead of being tried again at once.
	recorded := false
	generate(t, NewExecutedDocumentService(pool, nil, &failingStore{Store: blobs, onPut: func() {
		var ok bool
		if err := pool.QueryRow(ctx, `SELECT attempts = 1 AND next_attempt_at > now() FROM executed_documents WHERE deal_id = $1`, dealID).Scan(&ok); err != nil {
			t.Error(err)
		}
		recorded = ok
	}}), 0, buyer, seller)
	if !recorded {
		t.Fatal("the attempt wasn't committed before the work began")
	}
	exec(t, pool, `UPDATE executed_documents SET attempts = 0, next_attempt_at = now() WHERE deal_id = $1`, dealID)

	// A failure, then a panic, leave the document queued with nothing stored.
	for i, broken := range []*failingStore{{Store: blobs, after: 1}, {Store: blobs, panic: true}} {
		failing := NewExecutedDocumentService(pool, nil, broken)
		generate(t, failing, 0, buyer, seller)
		var attempts, copies int
		var waiting bool
		if err := pool.QueryRow(ctx, `SELECT d.attempts, d.next_attempt_at > now(),
			(SELECT count(*) FROM executed_copies c WHERE c.document_id = d.id)
			FROM executed_documents d WHERE d.deal_id = $1`, dealID).Scan(&attempts, &waiting, &copies); err != nil ||
			attempts != i+1 || !waiting || copies != 0 {
			t.Fatalf("after failure %d: attempts %d, waiting %v, copies %d, %v", i+1, attempts, waiting, copies, err)
		}
		if d := documentsOf(t, executed, buyer)[models.AgreementLOI]; d.Status != models.ExecutedPreparing {
			t.Fatalf("status = %q", d.Status)
		}
		exec(t, pool, `UPDATE executed_documents SET next_attempt_at = now() WHERE deal_id = $1`, dealID)
	}

	// Instances running at once make each document once.
	var wg sync.WaitGroup
	counts := make([]int, 4)
	for i := range counts {
		wg.Go(func() {
			n, err := executed.generateFor(ctx, []uuid.UUID{buyer, seller})
			if err != nil {
				t.Error(err)
			}
			counts[i] = n
		})
	}
	wg.Wait()
	if total := counts[0] + counts[1] + counts[2] + counts[3]; total != 1 {
		t.Fatalf("made %d letters", total)
	}

	loi := documentsOf(t, executed, buyer)[models.AgreementLOI]
	if loi.Status != models.ExecutedReady || !loi.AuditRecorded || loi.Role != "buyer" || loi.Title != "Letter of intent" ||
		loi.Reference == "" || !strings.HasSuffix(loi.Filename, "(buyer copy).pdf") {
		t.Fatalf("letter = %+v", loi)
	}
	body, _, err := repos.SignedAgreement(ctx, pool, dealID, models.AgreementLOI)
	if err != nil {
		t.Fatal(err)
	}
	files := map[uuid.UUID][]byte{}
	for _, party := range []uuid.UUID{buyer, seller} {
		f, err := executed.Download(ctx, party, loi.ID)
		if err != nil || f.ContentType != "application/pdf" {
			t.Fatalf("download: %v", err)
		}
		attached := pdfAttachments(t, f.Data)
		// The frozen letter, plus the texts each signer saw with a line still blank.
		if attached["signed-text.txt"] != body || len(attached) != 3 {
			t.Fatalf("attached = %d files", len(attached))
		}
		files[party] = f.Data
	}
	if bytes.Equal(files[buyer], files[seller]) {
		t.Fatal("each party has their own copy")
	}
	_, err = executed.Download(ctx, other, loi.ID)
	wantCode(t, err, "NOT_FOUND")
	_, err = executed.ForDeal(ctx, other, dealID)
	wantCode(t, err, "NOT_FOUND")
	if docs, err := executed.Mine(ctx, other); err != nil || len(docs) != 0 {
		t.Fatalf("stranger sees %d documents, %v", len(docs), err)
	}

	// What goes on each copy: both signers, only the owner's address, no voided signature.
	job := repos.ExecutedJob{ID: loi.ID, Kind: models.ExecutedDealAgreement, AgreementKind: models.AgreementLOI,
		DealID: &dealID, ListingID: listing, BuyerID: buyer, SellerID: seller}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	doc, signers, recorded, err := executed.assemble(ctx, tx, job)
	_ = tx.Rollback(ctx)
	if err != nil || !recorded || len(doc.Signers) != 2 || len(doc.Variants) != 2 {
		t.Fatalf("assembled %+v %v", doc, err)
	}
	mine := copyOf(doc, signers, "seller", seller)
	if mine.Signers[0].Name != "Buyer Name" || mine.Signers[0].IP != "" || mine.Signers[0].UserAgent != "" ||
		mine.Signers[0].ShowNetwork || mine.Signers[1].IP != "198.51.100.2" || !mine.Signers[1].ShowNetwork {
		t.Fatalf("seller's copy = %+v", mine.Signers)
	}
	if doc.Signers[0].IP != "203.0.113.1" {
		t.Fatal("a copy must not change the shared document")
	}

	// Stored copies can't be changed, and a changed file isn't served.
	for _, q := range []string{
		`UPDATE executed_copies SET sha256 = repeat('a', 64) WHERE document_id = $1`,
		`UPDATE executed_documents SET title = 'x' WHERE id = $1`,
	} {
		if _, err := pool.Exec(ctx, q, loi.ID); err == nil {
			t.Errorf("allowed: %s", q)
		}
	}
	c, err := repos.GetExecutedCopy(ctx, pool, loi.ID, seller)
	if err != nil {
		t.Fatal(err)
	}
	if err := blobs.Put(ctx, c.StorageKey, []byte("%PDF tampered"), "application/pdf"); err != nil {
		t.Fatal(err)
	}
	if _, err := executed.Download(ctx, seller, loi.ID); err == nil {
		t.Fatal("a tampered file was served")
	}
	if err := blobs.Put(ctx, c.StorageKey, files[seller], "application/pdf"); err != nil {
		t.Fatal(err)
	}

	// The amendment, then the purchase agreements, seller note and earnout.
	in := ExclusivityInput{EndsOn: time.Now().UTC().AddDate(0, 0, 40).Format("2006-01-02"), Signing: esigned("Buyer Name")}
	if _, err := deals.ProposeExclusivity(ctx, buyer, dealID, in); err != nil {
		t.Fatal(err)
	}
	generate(t, executed, 0, buyer, seller)
	if _, err := deals.SignExclusivity(ctx, seller, dealID, shownAmendment(t, pool, seller, dealID, esigned("Seller Name"))); err != nil {
		t.Fatal(err)
	}
	generate(t, executed, 1, buyer, seller)
	if _, err := deals.Proceed(ctx, buyer, dealID); err != nil {
		t.Fatal(err)
	}
	if _, err := deals.ConfirmProceed(ctx, seller, dealID); err != nil {
		t.Fatal(err)
	}
	if err := structures.ProposeSellerNote(ctx, buyer, dealID, SellerNoteInput{PrincipalCents: 100_000, RateBps: 500, TermMonths: 6, Frequency: "monthly"}); err != nil {
		t.Fatal(err)
	}
	percent := 500
	if err := structures.ProposeEarnout(ctx, buyer, dealID, EarnoutInput{Kind: "revenue_share", PercentBps: &percent, Months: 6, IntervalMonths: 3}); err != nil {
		t.Fatal(err)
	}
	if err := structures.AcceptSellerNote(ctx, seller, dealID, shownNote(t, pool, seller, dealID, esigned("Seller Name"))); err != nil {
		t.Fatal(err)
	}
	generate(t, executed, 0, buyer, seller) // the note needs the countersignature
	if err := structures.CountersignSellerNote(ctx, buyer, dealID, shownNote(t, pool, buyer, dealID, esigned("Buyer Name"))); err != nil {
		t.Fatal(err)
	}
	if err := structures.AcceptEarnout(ctx, seller, dealID, shownEarnout(t, pool, seller, dealID, esigned("Seller Name"))); err != nil {
		t.Fatal(err)
	}
	generate(t, executed, 2, buyer, seller)

	for _, kind := range models.AgreementKindsFor(models.SaleAsset) {
		for _, party := range []uuid.UUID{buyer, seller} {
			name := "Buyer Name"
			if party == seller {
				name = "Seller Name"
			}
			if _, err := deals.SignAgreement(ctx, party, dealID, kind, shownAgreement(t, pool, dealID, kind, esigned(name))); err != nil {
				t.Fatalf("sign %s: %v", kind, err)
			}
		}
	}
	// One of them looks as if it was signed before signature records existed.
	exec(t, pool, `DELETE FROM signature_records WHERE deal_id = $1 AND agreement_kind = 'ip_assignment'`, dealID)
	agreements := len(models.AgreementKindsFor(models.SaleAsset))
	generate(t, executed, agreements, buyer, seller)
	generate(t, executed, 0, buyer, seller)

	all := documentsOf(t, executed, seller)
	total := agreements + 4 // letter, amendment, note, earnout
	if len(all) != total {
		t.Fatalf("documents = %d, want %d", len(all), total)
	}
	if old := all["ip_assignment"]; old.AuditRecorded || old.Status != models.ExecutedReady {
		t.Fatalf("unrecorded agreement = %+v", old)
	}
	inDeal, err := executed.ForDeal(ctx, buyer, dealID)
	if err != nil || len(inDeal) != total {
		t.Fatalf("deal documents = %d %v", len(inDeal), err)
	}

	// One email each per recorded document, with the recipient's own PDF.
	for _, party := range []uuid.UUID{buyer, seller} {
		rows := outboxRows(t, pool, party, emailtpl.ExecutedDocument)
		if len(rows) != total-1 {
			t.Fatalf("%d emails queued, want %d", len(rows), total-1)
		}
	}
	var leaked int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM email_outbox WHERE user_id = $1 AND template_key = $2
		AND data::text LIKE '%@%'`, buyer, emailtpl.ExecutedDocument).Scan(&leaked); err != nil || leaked != 0 {
		t.Fatalf("addresses in outbox data: %d %v", leaked, err)
	}
	smtp := mailertest.Start(t)
	m := mailer.New(mapSettings{"SMTP_HOST": smtp.Host, "SMTP_PORT": smtp.Port, "EMAIL_FROM": "no-reply@example.com"})
	notes := NewNotificationService(pool, nil, m, "https://productexit.test", "test-secret").WithDocuments(blobs)
	exec(t, pool, `UPDATE email_outbox SET status = 'skipped' WHERE user_id = ANY($1) AND template_key <> $2 AND status = 'pending'`,
		[]uuid.UUID{buyer, seller}, emailtpl.ExecutedDocument)
	if n, err := notes.sendDueTo(ctx, []uuid.UUID{buyer}); err != nil || n != total-1 {
		t.Fatalf("sent %d %v", n, err)
	}
	sellerEmail := userEmail(t, pool, seller)
	for _, msg := range smtp.Messages() {
		if !strings.Contains(msg, "(buyer copy).pdf") || !strings.Contains(msg, "application/pdf") ||
			strings.Contains(msg, "(seller copy)") || strings.Contains(msg, sellerEmail) ||
			!strings.Contains(msg, "The signed PDF is attached") {
			t.Fatalf("unexpected email:\n%.1500s", msg)
		}
	}
	// An email can only carry its recipient's copy.
	if _, err := notes.attachExecutedCopy(ctx, pool, other, loi.ID, map[string]string{}); err == nil {
		t.Fatal("attached a document to a stranger's email")
	}

	// Staff read the copies from a dispute, and each read is audited.
	admin := newUser(t, pool, "Admin")
	exec(t, pool, `UPDATE users SET platform_role = 'admin' WHERE id = $1`, admin)
	t.Cleanup(func() { exec(t, pool, `DELETE FROM users WHERE id = $1`, admin) })
	t.Cleanup(func() { exec(t, pool, `DELETE FROM audit_log WHERE actor_id = $1`, admin) })
	if _, err := deals.RaiseIssue(ctx, buyer, dealID, "Something is wrong."); err != nil {
		t.Fatal(err)
	}
	var disputeID uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT id FROM disputes WHERE deal_id = $1`, dealID).Scan(&disputeID); err != nil {
		t.Fatal(err)
	}
	staff := NewAdminService(pool).WithDeals(deals).WithDocuments(blobs)
	detail, err := staff.DisputeDetail(ctx, admin, disputeID)
	if err != nil || len(detail.Documents) != 2*total {
		t.Fatalf("dispute documents = %d %v", len(detail.Documents), err)
	}
	f, err := staff.DisputeDocument(ctx, admin, disputeID, loi.ID, "seller")
	if err != nil || !bytes.Equal(f.Data, files[seller]) {
		t.Fatalf("staff download: %v", err)
	}
	var audited int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_log WHERE actor_id = $1 AND action = 'deal.staff_viewed'
		AND data->>'documentId' = $2`, admin, loi.ID.String()).Scan(&audited); err != nil || audited != 1 {
		t.Fatalf("audit rows = %d %v", audited, err)
	}
	_, err = staff.DisputeDocument(ctx, other, disputeID, loi.ID, "seller")
	wantCode(t, err, "FORBIDDEN")
	_, err = executed.Download(ctx, admin, loi.ID) // staff have no copy of their own
	wantCode(t, err, "NOT_FOUND")

	// The export holds the owner's copies, and anonymising one party keeps the other's.
	account := NewAccountService(pool, nil, blobs, t.TempDir(), "https://productexit.test")
	zipped, err := account.buildZIP(ctx, buyer)
	if err != nil {
		t.Fatal(err)
	}
	if n := bytes.Count(zipped, []byte("(buyer copy).pdf")); n < total {
		t.Fatalf("export names %d signed PDFs", n)
	}
	if bytes.Contains(zipped, []byte("(seller copy)")) {
		t.Fatal("export holds the other party's copy")
	}
	if err := repos.AnonymiseUser(ctx, pool, buyer, "deleted-"+buyer.String()+"@productexit.invalid"); err != nil {
		t.Fatal(err)
	}
	if _, err := executed.Download(ctx, seller, loi.ID); err != nil {
		t.Fatalf("the seller lost their copy: %v", err)
	}
}

func TestExecutedNDA(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	blobs := storage.NewLocal(t.TempDir())
	executed := NewExecutedDocumentService(pool, nil, blobs)
	studio, ndas := NewStudioService(pool), NewNDAService(pool, nil)
	seller, first, second := newUser(t, pool, "Seller"), newUser(t, pool, "First"), newUser(t, pool, "Second")
	cleanupUsers(t, pool, seller, first, second)
	listing := publishedListing(t, pool, seller, "published")
	var productID uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT product_id FROM listings WHERE id = $1`, listing).Scan(&productID); err != nil {
		t.Fatal(err)
	}
	own := []byte("%PDF-1.4\n% the seller's agreement\n")
	if _, err := studio.UploadNDADocument(ctx, seller, productID, "mine.pdf", own); err != nil {
		t.Fatal(err)
	}
	if _, err := studio.SetNDA(ctx, seller, productID, models.NDACustom, []string{"identity"}); err != nil {
		t.Fatal(err)
	}
	if err := ndas.Sign(ctx, listing, first, shownNDA(t, ndas, listing, esigned("First Buyer"))); err != nil {
		t.Fatal(err)
	}
	if _, err := studio.SetNDA(ctx, seller, productID, models.NDABuiltin, []string{"identity"}); err != nil {
		t.Fatal(err)
	}
	if err := ndas.Sign(ctx, listing, second, shownNDA(t, ndas, listing, esigned("Second Buyer"))); err != nil {
		t.Fatal(err)
	}
	generate(t, executed, 2, seller)

	sellers, err := executed.Mine(ctx, seller)
	if err != nil || len(sellers) != 2 {
		t.Fatalf("seller documents = %d %v", len(sellers), err)
	}
	custom := documentsOf(t, executed, first)[models.ExecutedNDA]
	builtin := documentsOf(t, executed, second)[models.ExecutedNDA]
	if custom.NDASignatureID == nil || custom.Role != "buyer" || custom.ID == builtin.ID || !custom.AuditRecorded {
		t.Fatalf("NDA documents = %+v %+v", custom, builtin)
	}
	f, err := executed.Download(ctx, first, custom.ID)
	if err != nil || pdfAttachments(t, f.Data)["signed-nda.pdf"] != string(own) {
		t.Fatalf("custom NDA: %v", err)
	}
	f, err = executed.Download(ctx, second, builtin.ID)
	if err != nil || !strings.Contains(pdfAttachments(t, f.Data)["signed-text.txt"], "Second Buyer") {
		t.Fatalf("built-in NDA: %v", err)
	}
	// One buyer never reads another's NDA.
	_, err = executed.Download(ctx, second, custom.ID)
	wantCode(t, err, "NOT_FOUND")
	_, err = executed.Download(ctx, first, builtin.ID)
	wantCode(t, err, "NOT_FOUND")
	for user, path := range map[uuid.UUID]string{first: "/account/data", seller: "/studio/ndas"} {
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM email_outbox WHERE user_id = $1 AND template_key = $2
			AND data->>'Path' = $3`, user, emailtpl.ExecutedDocument, path).Scan(&n); err != nil || n == 0 {
			t.Fatalf("email to %s: %d %v", path, n, err)
		}
	}

	// A copy too large to email is linked instead.
	var large uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO executed_documents (source_key, kind, product_id, listing_id, buyer_id, seller_id, signed_at)
		VALUES ($1, 'nda', $2, $3, $4, $5, now()) RETURNING id`, "test:"+uuid.NewString(), productID, listing, first, seller).
		Scan(&large); err != nil {
		t.Fatal(err)
	}
	if err := repos.InsertExecutedCopy(ctx, pool, repos.ExecutedCopy{DocumentID: large, Role: "buyer", UserID: first,
		Filename: "big.pdf", StorageKey: "executed/" + large.String(), SizeBytes: maxEmailedCopy + 1, SHA256: strings.Repeat("a", 64)}); err != nil {
		t.Fatal(err)
	}
	data := map[string]string{}
	notes := NewNotificationService(pool, nil, nil, "https://productexit.test", "test-secret").WithDocuments(blobs)
	attached, err := notes.attachExecutedCopy(ctx, pool, first, large, data)
	if err != nil || len(attached) != 0 || !strings.Contains(data["CopyNote"], "too large") {
		t.Fatalf("large copy: %d %q %v", len(attached), data["CopyNote"], err)
	}
}
