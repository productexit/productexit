package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/emailtpl"
	"github.com/productexit/productexit/server/internal/execdoc"
	"github.com/productexit/productexit/server/internal/metrics"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/safego"
	"github.com/productexit/productexit/server/internal/storage"
)

const (
	executedBatch      = 50
	executedMaxBackoff = 6 * time.Hour
	executedTimeout    = 2 * time.Minute
	// attachExecutedKey is the outbox data key that names an executed document
	// whose copy the sender attaches. The file is the recipient's own.
	attachExecutedKey = "AttachExecutedDocument"
	// maxEmailedCopy is the largest PDF attached to an email. Base64 adds a
	// third, and many mail servers refuse messages much bigger than this.
	maxEmailedCopy = 10 << 20
)

var errExecutedNotFound = apierr.NotFound("Document not found.")

// ExecutedDocumentService makes the executed PDF of each signed document and
// serves it to the parties.
type ExecutedDocumentService struct {
	pool   *pgxpool.Pool
	blobs  storage.Store
	logger *slog.Logger
	now    func() time.Time
}

// NewExecutedDocumentService creates the service. blobs stores the PDFs.
func NewExecutedDocumentService(pool *pgxpool.Pool, logger *slog.Logger, blobs storage.Store) *ExecutedDocumentService {
	if logger == nil {
		logger = slog.Default()
	}
	return &ExecutedDocumentService{pool: pool, blobs: blobs, logger: logger, now: time.Now}
}

// RunGenerator makes executed copies of newly signed documents until ctx is
// cancelled. It runs in every API instance: SKIP LOCKED keeps two instances off
// the same document.
func (s *ExecutedDocumentService) RunGenerator(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	loop := metrics.NewLoop("executed_documents", interval)
	for {
		loop.Run(ctx, func(ctx context.Context) {
			safego.Run(ctx, "executed documents", func() {
				if n, err := s.GenerateDue(ctx); err != nil && ctx.Err() == nil {
					metrics.Fail(ctx, err)
					s.logger.ErrorContext(ctx, "make executed documents", "err", err)
				} else if n > 0 {
					s.logger.InfoContext(ctx, "made executed documents", "count", n)
				}
			})
		})
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// GenerateDue queues newly signed documents and renders those that are due,
// returning how many were completed. A document that fails is retried later,
// with growing delays, and never given up on: it is the parties' contract.
func (s *ExecutedDocumentService) GenerateDue(ctx context.Context) (int, error) {
	return s.generateFor(ctx, nil)
}

// generateFor is GenerateDue limited to some parties (all of them when empty).
func (s *ExecutedDocumentService) generateFor(ctx context.Context, only []uuid.UUID) (int, error) {
	if err := repos.DiscoverExecutedDocuments(ctx, s.pool, only); err != nil {
		return 0, fmt.Errorf("queue signed documents: %w", err)
	}
	done := 0
	for i := 0; i < executedBatch && ctx.Err() == nil; i++ {
		claimed, completed, err := s.generateNext(ctx, only)
		if err != nil {
			return done, err
		}
		if !claimed {
			break
		}
		if completed {
			done++
		}
	}
	return done, ctx.Err()
}

// generateNext claims one document and renders it. The attempt is committed
// first. The copies, the ready mark and the emails then commit together, so each
// happens once.
func (s *ExecutedDocumentService) generateNext(ctx context.Context, only []uuid.UUID) (claimed, completed bool, err error) {
	var job repos.ExecutedJob
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		job, err = repos.ClaimExecutedJob(ctx, tx, only)
		if errors.Is(err, repos.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		claimed = true
		return repos.StartExecutedAttempt(ctx, tx, job.ID, s.nextAttempt(job))
	})
	if err != nil || !claimed {
		return false, false, err
	}

	var written []string
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if ok, err := repos.LockExecutedJob(ctx, tx, job.ID); err != nil || !ok {
			return err
		}
		if err := repos.AllowLongWork(ctx, tx); err != nil {
			return err
		}
		// A savepoint, so a failure still leaves the transaction able to record it.
		failure := safego.Call(ctx, "executed document "+job.Kind, func() error {
			itemCtx, cancel := context.WithTimeout(ctx, executedTimeout)
			defer cancel()
			return pgx.BeginFunc(itemCtx, tx, func(sp pgx.Tx) error {
				return s.generate(itemCtx, sp, job, &written)
			})
		})
		switch {
		case failure == nil:
			completed = true
			return nil
		case ctx.Err() != nil:
			return ctx.Err()
		}
		s.discard(ctx, written)
		written = nil
		if errors.Is(failure, errSourceGone) {
			s.logger.WarnContext(ctx, "signed document no longer exists", "document_id", job.ID, "kind", job.Kind)
			return repos.DropExecutedJob(ctx, tx, job.ID)
		}
		metrics.Fail(ctx, fmt.Errorf("executed document: %w", failure))
		s.logger.ErrorContext(ctx, "make executed document", "document_id", job.ID, "kind", job.Kind,
			"attempt", job.Attempts+1, "err", failure)
		return repos.FailExecutedAttempt(ctx, tx, job.ID, truncate(failure.Error(), 500), s.nextAttempt(job))
	})
	if err != nil {
		after := context.WithoutCancel(ctx)
		s.discard(after, written)
		// A shutdown is not the document's fault. Anything else already waits:
		// the attempt was committed before the work began.
		if ctx.Err() != nil {
			err = errors.Join(err, repos.UndoExecutedAttempt(after, s.pool, job.ID, s.now()))
		}
		return true, false, err
	}
	return true, completed, nil
}

// nextAttempt waits longer after each attempt.
func (s *ExecutedDocumentService) nextAttempt(job repos.ExecutedJob) time.Time {
	return s.now().Add(min(time.Minute<<min(job.Attempts, 10), executedMaxBackoff))
}

// discard removes files written by an attempt that didn't commit.
func (s *ExecutedDocumentService) discard(ctx context.Context, keys []string) {
	for _, key := range keys {
		if err := s.blobs.Delete(ctx, key); err != nil {
			s.logger.WarnContext(ctx, "delete an unused executed copy", "err", err)
		}
	}
}

var errSourceGone = errors.New("the signed document no longer exists")

// signedBy is a signature the source rows say is on the document.
type signedBy struct {
	role   string // buyer or seller
	userID uuid.UUID
	name   string
	at     time.Time
}

// executedSource is what a document was made from.
type executedSource struct {
	title, reference string
	// text is the executed text. Empty means "the one the last signer signed",
	// for documents whose only stored text is the audit record's.
	text    string
	textOf  string // that signer's role
	signers []signedBy
	filter  repos.SignatureFilter
	notes   []string
	// The seller's own NDA.
	file        []byte
	fileName    string
	amendmentID *uuid.UUID
}

func (s *ExecutedDocumentService) source(ctx context.Context, tx repos.DBTX, job repos.ExecutedJob) (executedSource, error) {
	src := executedSource{title: ExecutedTitle(job.Kind, job.AgreementKind)}
	gone := func(err error) error {
		if errors.Is(err, repos.ErrNotFound) {
			return errSourceGone
		}
		return err
	}
	party := func(role, name string, at *time.Time) error {
		if at == nil {
			return fmt.Errorf("the %s's signature is missing", role)
		}
		id := job.BuyerID
		if role == "seller" {
			id = job.SellerID
		}
		src.signers = append(src.signers, signedBy{role: role, userID: id, name: name, at: *at})
		return nil
	}

	if job.Kind == models.ExecutedNDA {
		if job.NDASignatureID == nil {
			return src, errSourceGone
		}
		sig, err := repos.GetNDASignatureForSeller(ctx, tx, *job.NDASignatureID, job.SellerID, false)
		if err != nil {
			return src, gone(err)
		}
		src.reference = "Listing " + job.ListingID.String()
		src.text = sig.AgreementText
		src.filter = repos.SignatureFilter{Subject: models.SignatureNDA, NDASignatureID: job.NDASignatureID}
		src.notes = []string{"The seller, as the disclosing party, provides this agreement to buyers. Only the buyer signs it."}
		if sig.Kind == models.NDACustom {
			doc, err := repos.GetSignedNDADocument(ctx, tx, *job.NDASignatureID)
			if err != nil {
				return src, gone(err)
			}
			src.file, src.fileName = doc.Data, doc.Filename
		}
		return src, party("buyer", sig.SignedName, &sig.SignedAt)
	}

	if job.DealID == nil {
		return src, errSourceGone
	}
	deal, err := repos.DealLegalFor(ctx, tx, *job.DealID)
	if err != nil {
		return src, gone(err)
	}
	src.reference = deal.Reference
	src.filter = repos.SignatureFilter{DealID: job.DealID}

	switch job.Kind {
	case models.ExecutedDealAgreement:
		src.filter.Subject, src.filter.AgreementKind = models.SignatureDealAgreement, job.AgreementKind
		agreements, err := repos.Agreements(ctx, tx, *job.DealID)
		if err != nil {
			return src, err
		}
		for _, a := range agreements {
			if a.Kind != job.AgreementKind {
				continue
			}
			src.text = a.Body
			if err := party("buyer", a.BuyerSignedName, a.BuyerSignedAt); err != nil {
				return src, err
			}
			return src, party("seller", a.SellerSignedName, a.SellerSignedAt)
		}
		return src, errSourceGone

	case models.ExecutedLOIAmendment:
		src.filter.Subject, src.amendmentID = models.SignatureLOIAmendment, job.AmendmentID
		if job.AmendmentID == nil {
			return src, errSourceGone
		}
		a, err := repos.SignedAmendment(ctx, tx, *job.AmendmentID)
		if err != nil {
			return src, gone(err)
		}
		src.text = a.Body
		if err := party("buyer", a.BuyerSignedName, a.BuyerSignedAt); err != nil {
			return src, err
		}
		return src, party("seller", a.SellerSignedName, a.SellerSignedAt)

	case models.ExecutedSellerNote:
		src.filter.Subject, src.textOf = models.SignatureSellerNote, "buyer"
		n, ok, err := repos.GetSellerNote(ctx, tx, *job.DealID)
		if err != nil {
			return src, err
		}
		if !ok {
			return src, errSourceGone
		}
		if err := party("seller", n.AcceptedName, n.AcceptedAt); err != nil {
			return src, err
		}
		return src, party("buyer", n.BuyerSignedName, n.BuyerSignedAt)

	case models.ExecutedEarnout:
		src.filter.Subject, src.textOf = models.SignatureEarnout, "seller"
		e, ok, err := repos.GetEarnout(ctx, tx, *job.DealID)
		if err != nil {
			return src, err
		}
		if !ok {
			return src, errSourceGone
		}
		src.notes = []string{"The buyer proposed this earnout in the deal room. The seller accepts it by signing; " +
			"the buyer does not sign this document."}
		return src, party("seller", e.AcceptedName, e.AcceptedAt)
	}
	return src, fmt.Errorf("unknown document kind %q", job.Kind)
}

// assemble joins the source to its audit records, checking every recorded hash.
// Voided records are never read. A signature with no record is shown as such.
func (s *ExecutedDocumentService) assemble(ctx context.Context, tx repos.DBTX, job repos.ExecutedJob) (execdoc.Document, []signedBy, bool, error) {
	var d execdoc.Document
	src, err := s.source(ctx, tx, job)
	if err != nil {
		return d, nil, false, err
	}
	records, err := repos.SignatureRecords(ctx, tx, src.filter)
	if err != nil {
		return d, nil, false, err
	}
	bySigner := map[string]models.SignatureRecord{}
	for _, r := range records { // oldest first, so the latest wins
		if src.amendmentID != nil && (r.AmendmentID == nil || *r.AmendmentID != *src.amendmentID) {
			continue
		}
		for _, p := range src.signers {
			if r.SignerRole == p.role && r.SignerID == p.userID {
				bySigner[p.role] = r
			}
		}
	}
	text := src.text
	if src.textOf != "" {
		r, ok := bySigner[src.textOf]
		if !ok {
			return d, nil, false, errors.New("the signed text was not recorded")
		}
		text = r.DocumentText
	}

	d = execdoc.Document{
		Title: src.title, Reference: src.reference, ID: job.ID.String(),
		Text: text, TextSHA256: sha256Hexed([]byte(text)), Notes: src.notes, GeneratedAt: s.now().UTC(),
		Original: src.file, OriginalName: src.fileName,
	}
	if src.file != nil {
		d.OriginalSHA256 = sha256Hexed(src.file)
	}
	for _, p := range src.signers {
		signer := execdoc.Signer{Role: roleName(p.role), Name: p.name, SignedAt: p.at}
		if r, ok := bySigner[p.role]; ok {
			signed := []byte(r.DocumentText)
			if r.HashOf == models.SignatureHashPDF {
				signed = src.file
			}
			if signed == nil || sha256Hexed(signed) != r.DocumentSHA256 {
				return d, nil, false, fmt.Errorf("signature record %s does not match what it says was signed", r.ID)
			}
			signer.Name, signer.SignedAt, signer.Recorded = r.SignedName, r.SignedAt, true
			signer.ConsentVersion, signer.SHA256, signer.HashOf = r.ConsentVersion, r.DocumentSHA256, r.HashOf
			signer.IP, signer.UserAgent = r.IP, r.UserAgent
			if r.HashOf == models.SignatureHashText && r.DocumentText != text {
				d.Variants = addVariant(d.Variants, roleName(p.role), r.DocumentText, r.DocumentSHA256)
			}
		}
		d.Signers = append(d.Signers, signer)
	}
	return d, src.signers, len(bySigner) > 0, nil
}

func addVariant(vs []execdoc.Variant, role, text, hash string) []execdoc.Variant {
	for i := range vs {
		if vs[i].Text == text {
			vs[i].Label += " and the " + strings.ToLower(role)
			return vs
		}
	}
	return append(vs, execdoc.Variant{Label: "As presented to the " + strings.ToLower(role), Text: text, SHA256: hash})
}

func roleName(role string) string {
	if role == "seller" {
		return "Seller"
	}
	return "Buyer"
}

func sha256Hexed(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// generate renders both parties' copies, stores them and queues the emails.
func (s *ExecutedDocumentService) generate(ctx context.Context, tx pgx.Tx, job repos.ExecutedJob, written *[]string) error {
	doc, signers, recorded, err := s.assemble(ctx, tx, job)
	if err != nil {
		return err
	}
	for _, copyRole := range []string{"buyer", "seller"} {
		userID := job.BuyerID
		if copyRole == "seller" {
			userID = job.SellerID
		}
		pdf, err := execdoc.Render(ctx, copyOf(doc, signers, copyRole, userID))
		if err != nil {
			return fmt.Errorf("render the %s's copy: %w", copyRole, err)
		}
		sum := sha256Hexed(pdf)
		// Named after the content, so no attempt can overwrite a stored copy.
		key := "executed/" + job.ID.String() + "/" + copyRole + "-" + sum + ".pdf"
		if err := s.blobs.Put(ctx, key, pdf, "application/pdf"); err != nil {
			return fmt.Errorf("store the %s's copy: %w", copyRole, err)
		}
		*written = append(*written, key)
		reference := doc.Reference
		if job.Kind == models.ExecutedNDA {
			reference = job.ListingID.String()[:8]
		}
		if err := repos.InsertExecutedCopy(ctx, tx, repos.ExecutedCopy{
			DocumentID: job.ID, Role: copyRole, UserID: userID, StorageKey: key, SizeBytes: int64(len(pdf)), SHA256: sum,
			Filename: cleanFilename(fmt.Sprintf("%s - %s (%s copy).pdf", doc.Title, reference, copyRole)),
		}); err != nil {
			return err
		}
		// Documents signed before signatures were recorded are made available
		// without an email, so turning this on doesn't mail old deals.
		if recorded {
			if err := notifyExecuted(ctx, tx, job, copyRole, userID, doc.Title); err != nil {
				return err
			}
		}
	}
	return repos.CompleteExecutedJob(ctx, tx, job.ID, doc.Title, doc.TextSHA256, recorded, doc.GeneratedAt)
}

// copyOf is one party's copy: it carries the IP address and browser of that
// party's own signature and of nobody else's.
func copyOf(doc execdoc.Document, signers []signedBy, role string, userID uuid.UUID) execdoc.Document {
	doc.CopyFor = roleName(role)
	doc.Signers = append([]execdoc.Signer(nil), doc.Signers...)
	for i := range doc.Signers {
		if signers[i].userID == userID {
			doc.Signers[i].ShowNetwork = true
		} else {
			doc.Signers[i].IP, doc.Signers[i].UserAgent = "", ""
		}
	}
	return doc
}

// notifyExecuted queues one party's email with their copy attached.
func notifyExecuted(ctx context.Context, tx repos.DBTX, job repos.ExecutedJob, role string, userID uuid.UUID, title string) error {
	deleted, err := repos.UserDeleted(ctx, tx, userID)
	if err != nil || deleted {
		return err
	}
	name, err := shownName(ctx, tx, job.ListingID, userID)
	if errors.Is(err, repos.ErrNotFound) {
		name, err = "a listing", nil
	}
	if err != nil {
		return err
	}
	path := ""
	switch {
	case job.DealID != nil:
		path = dealPath(*job.DealID)
	case role == "seller":
		path = "/studio/ndas"
	default:
		path = "/account/data" // lists every signed copy, even after the listing is gone
	}
	return enqueue(ctx, tx, notice{
		userID: userID, key: emailtpl.ExecutedDocument, dedupe: job.ID.String() + ":" + role, path: path,
		title: "Your signed copy is ready: " + title, body: name,
		data: map[string]string{"Listing": name, "Document": title, attachExecutedKey: job.ID.String()},
	})
}

// ExecutedTitle names a kind of signed document.
func ExecutedTitle(kind, agreementKind string) string {
	switch kind {
	case models.ExecutedNDA:
		return "Non-disclosure agreement"
	case models.ExecutedLOIAmendment:
		return "Exclusivity amendment"
	case models.ExecutedSellerNote:
		return "Seller note (promissory note)"
	case models.ExecutedEarnout:
		return "Earnout"
	}
	switch agreementKind {
	case models.AgreementLOI:
		return "Letter of intent"
	case "asset_purchase":
		return "Asset purchase agreement"
	case models.AgreementSharePurchase:
		return "Share purchase agreement"
	case "ip_assignment":
		return "IP assignment"
	case "transition_services":
		return "Transition services agreement"
	case models.AgreementNonCompeteSupport:
		return "Non-compete and post-sale support agreement"
	}
	return "Agreement"
}

// --- Reading. Only a party reads a document, and only their own copy. ---

// Mine lists the caller's own signed documents.
func (s *ExecutedDocumentService) Mine(ctx context.Context, userID uuid.UUID) ([]models.ExecutedDocument, error) {
	return titled(repos.ExecutedDocumentsFor(ctx, s.pool, userID, repos.ExecutedFilter{}))
}

// ForDeal lists the caller's copies of a deal's documents, including the NDA the
// buyer signed for that product. Anyone but the two parties gets 404.
func (s *ExecutedDocumentService) ForDeal(ctx context.Context, userID, dealID uuid.UUID) ([]models.ExecutedDocument, error) {
	if _, _, _, _, _, err := repos.DealProduct(ctx, s.pool, dealID, userID); errors.Is(err, repos.ErrNotFound) {
		return nil, errDealNotFound
	} else if err != nil {
		return nil, err
	}
	return titled(repos.ExecutedDocumentsFor(ctx, s.pool, userID, repos.ExecutedFilter{DealID: &dealID}))
}

func titled(docs []models.ExecutedDocument, err error) ([]models.ExecutedDocument, error) {
	for i := range docs {
		docs[i].Title = ExecutedTitle(docs[i].Kind, docs[i].AgreementKind)
	}
	return docs, err
}

// Download returns the caller's own copy. Everyone else gets 404.
func (s *ExecutedDocumentService) Download(ctx context.Context, userID, documentID uuid.UUID) (SignedFile, error) {
	c, err := repos.GetExecutedCopy(ctx, s.pool, documentID, userID)
	if errors.Is(err, repos.ErrNotFound) {
		return SignedFile{}, errExecutedNotFound
	}
	if err != nil {
		return SignedFile{}, err
	}
	return readExecutedCopy(ctx, s.blobs, c)
}

// readExecutedCopy loads a stored copy and refuses it if it is not byte for
// byte what was stored.
func readExecutedCopy(ctx context.Context, blobs storage.Store, c repos.ExecutedCopy) (SignedFile, error) {
	data, err := blobs.Get(ctx, c.StorageKey)
	if err != nil {
		return SignedFile{}, fmt.Errorf("read executed copy %s: %w", c.DocumentID, err)
	}
	if sha256Hexed(data) != c.SHA256 {
		return SignedFile{}, fmt.Errorf("executed copy %s does not match its SHA-256", c.DocumentID)
	}
	return SignedFile{Filename: c.Filename, ContentType: "application/pdf", Data: data}, nil
}

// DisputeDocument returns one party's copy to staff reading a dispute. Each
// read is audited like the dispute view itself.
func (s *AdminService) DisputeDocument(ctx context.Context, actorID, disputeID, documentID uuid.UUID, party string) (SignedFile, error) {
	if _, err := s.AuthorizeStaff(ctx, actorID); err != nil {
		return SignedFile{}, err
	}
	if party != "buyer" && party != "seller" {
		return SignedFile{}, apierr.Validation("party must be buyer or seller.")
	}
	row, err := repos.AdminDispute(ctx, s.pool, disputeID)
	if errors.Is(err, repos.ErrNotFound) {
		return SignedFile{}, errDisputeNotFound
	}
	if err != nil {
		return SignedFile{}, err
	}
	c, err := repos.StaffExecutedCopy(ctx, s.pool, row.DealID, documentID, party)
	if errors.Is(err, repos.ErrNotFound) {
		return SignedFile{}, errExecutedNotFound
	}
	if err != nil {
		return SignedFile{}, err
	}
	if s.documents == nil {
		return SignedFile{}, errors.New("admin service has no document storage")
	}
	file, err := readExecutedCopy(ctx, s.documents, c)
	if err != nil {
		return SignedFile{}, err
	}
	return file, repos.AddAudit(ctx, s.pool, actorID, "deal.staff_viewed", "deal", row.DealID,
		map[string]any{"disputeId": disputeID, "documentId": documentID, "copy": party})
}

// WithDocuments lets staff download a disputed deal's signed documents.
func (s *AdminService) WithDocuments(blobs storage.Store) *AdminService {
	s.documents = blobs
	return s
}
