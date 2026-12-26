package service

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/emailtpl"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/pdfguard"
	"github.com/productexit/productexit/server/internal/repos"
)

const maxSignedNameRunes = 120

var (
	errNoNDA         = apierr.NotFound("This listing doesn't require an NDA.")
	errNDANotFound   = apierr.NotFound("NDA not found.")
	errListingAbsent = apierr.NotFound("Listing not found.")
)

// NDAService lets buyers sign a listing's NDA and sellers decide who sees
// the confidential details.
type NDAService struct {
	pool      *pgxpool.Pool
	logger    *slog.Logger
	webOrigin string
	// blockPlaceholders refuses signatures on documents with template blanks.
	blockPlaceholders bool
}

// NewNDAService creates an NDAService.
func NewNDAService(pool *pgxpool.Pool, logger *slog.Logger) *NDAService {
	if logger == nil {
		logger = slog.Default()
	}
	return &NDAService{pool: pool, logger: logger}
}

// WithOrigin sets the public site address used in links inside the NDA text.
func (s *NDAService) WithOrigin(webOrigin string) *NDAService {
	s.webOrigin = strings.TrimRight(webOrigin, "/")
	return s
}

func (s *NDAService) listingURL(id uuid.UUID) string { return s.webOrigin + "/listings/" + id.String() }

// gate loads a listing that requires an NDA.
func (s *NDAService) gate(ctx context.Context, db repos.DBTX, listingID uuid.UUID) (repos.NDAGate, error) {
	g, err := repos.GetNDAGate(ctx, db, listingID)
	if errors.Is(err, repos.ErrNotFound) {
		return g, errListingAbsent
	}
	if err != nil {
		return g, err
	}
	if !g.Settings.Required() {
		return g, errNoNDA
	}
	return g, nil
}

// Agreement returns the NDA a visitor is asked to sign, before they sign it.
func (s *NDAService) Agreement(ctx context.Context, listingID uuid.UUID) (models.NDAAgreement, error) {
	g, err := s.gate(ctx, s.pool, listingID)
	if err != nil {
		return models.NDAAgreement{}, err
	}
	a := models.NDAAgreement{Kind: g.Settings.Mode, SellerName: g.SellerName}
	switch g.Settings.Mode {
	case models.NDACustom:
		if g.Settings.DocumentID == nil {
			return a, apierr.Conflict("The seller hasn't uploaded their NDA yet.")
		}
		if a.DocumentName, err = repos.NDADocumentName(ctx, s.pool, *g.Settings.DocumentID); err != nil {
			return a, err
		}
		if a.DocumentHash, err = repos.NDADocumentHash(ctx, s.pool, *g.Settings.DocumentID); err != nil {
			return a, err
		}
		a.Text = "This seller uses their own NDA. Read the attached document before you sign. " +
			"Signing records your typed name, the date and the exact document, and emails you a copy."
	default:
		a.Text = s.builtinToSign(g)
		a.DocumentHash = documentHash(a.Text)
	}
	return a, nil
}

// builtinToSign is the built-in NDA as a visitor reads it: the recipient's name
// and the date are still blank, and signing fills them in.
func (s *NDAService) builtinToSign(g repos.NDAGate) string {
	return BuiltinNDAText(NDAParties{
		Discloser: g.SellerName, ListingID: g.ListingID.String(), ListingURL: s.listingURL(g.ListingID),
	})
}

// Document returns a listing's custom NDA so a buyer can read it before signing.
func (s *NDAService) Document(ctx context.Context, listingID uuid.UUID) (repos.NDADocument, error) {
	g, err := s.gate(ctx, s.pool, listingID)
	if err != nil {
		return repos.NDADocument{}, err
	}
	if g.Settings.Mode != models.NDACustom || g.Settings.DocumentID == nil {
		return repos.NDADocument{}, apierr.NotFound("This listing uses the built-in NDA.")
	}
	return repos.GetNDADocument(ctx, s.pool, *g.Settings.DocumentID)
}

// Sign records a buyer's signature. It stays pending until the seller
// approves it; the buyer is emailed their copy and the seller is told, both
// through the outbox.
func (s *NDAService) Sign(ctx context.Context, listingID, signerID uuid.UUID, signing Signing) error {
	if err := requireVerifiedEmail(ctx, s.pool, signerID); err != nil {
		return err
	}
	if err := signing.checkConsent(); err != nil {
		return err
	}
	signedName := strings.Join(strings.Fields(signing.SignedName), " ")
	if n := utf8.RuneCountInString(signedName); n < 2 || n > maxSignedNameRunes {
		return apierr.Validation("Type your full legal name to sign.")
	}
	g, err := s.gate(ctx, s.pool, listingID)
	if err != nil {
		return err
	}
	if g.SellerID == signerID {
		return apierr.Validation("This is your own listing.")
	}
	if err := enforceBuyerRequirements(ctx, s.pool, signerID, moneyIn(g.AskingPriceCents, g.Currency), g.RequireVerifiedIdentity, g.RequireProofOfFunds); err != nil {
		return err
	}
	if g.ListingStatus == models.ListingEnded {
		return apierr.Conflict("This auction has ended.")
	}
	signer, err := repos.GetUserByID(ctx, s.pool, signerID)
	if err != nil {
		return err
	}

	now := time.Now().UTC()
	// The signature and both emails commit together.
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// The seller can change the NDA at any time, so read again what is being
		// signed with their changes held off; signed.shownHash then ties it to
		// what the buyer read.
		if err := repos.LockProductNDA(ctx, tx, g.ProductID); err != nil {
			return err
		}
		g, err := s.gate(ctx, tx, listingID)
		if err != nil {
			return err
		}
		if err := requireNotBlocked(ctx, tx, signerID, g.SellerID); err != nil {
			return err
		}
		parties := NDAParties{
			Discloser: g.SellerName, Recipient: signedName, ListingID: listingID.String(),
			ListingURL: s.listingURL(listingID), Date: now.Format("January 2, 2006"),
		}
		sig := repos.NewNDASignature{
			ProductID: g.ProductID, ListingID: listingID, SignerID: signerID, Kind: g.Settings.Mode, SignedName: signedName,
		}
		signed := signedDocument{subject: models.SignatureNDA, role: "buyer"}
		publicName := g.ProductName
		if g.Settings.Hides(models.NDASectionIdentity) {
			publicName = models.ConfidentialName
		}
		copyData := map[string]string{
			"Listing": publicName, "Seller": g.SellerName, "SignedName": signedName,
			"SignedAt": now.Format("Jan 2, 2006 at 15:04 UTC"),
		}
		if g.Settings.Mode == models.NDACustom {
			if g.Settings.DocumentID == nil {
				return apierr.Conflict("The seller hasn't uploaded their NDA yet.")
			}
			doc, err := repos.GetNDADocument(ctx, tx, *g.Settings.DocumentID)
			if err != nil {
				return err
			}
			sig.DocumentID = &doc.ID
			sig.AgreementText = customNDARecord(parties, doc.Filename, doc.SHA256)
			signed.file, signed.fileID, signed.shownHash = doc.Data, &doc.ID, doc.SHA256
			copyData[attachNDAKey] = doc.ID.String() // the sender attaches the PDF
		} else {
			sig.AgreementText = BuiltinNDAText(parties)
			signed.shownHash = documentHash(s.builtinToSign(g))
		}
		copyData["Agreement"] = sig.AgreementText
		sigID, _, err := repos.CreateNDASignature(ctx, tx, sig)
		if err != nil {
			return err
		}
		signed.ndaSignatureID, signed.text = &sigID, sig.AgreementText
		if err := recordSignature(ctx, tx, s.blockPlaceholders, signerID, signedName, signing, signed); err != nil {
			return err
		}
		if err := enqueue(ctx, tx, notice{
			userID: signerID, key: emailtpl.NDASignedCopy, dedupe: sigID.String(), path: listingPath(listingID),
			title: "You signed the NDA for " + publicName, body: "A copy was emailed to you. The seller will review it.",
			data: copyData,
		}); err != nil {
			return err
		}
		return enqueue(ctx, tx, notice{
			userID: g.SellerID, key: emailtpl.NDANewSignature, dedupe: sigID.String(), path: "/studio/ndas",
			title: signer.DisplayName + " signed the NDA for " + g.ProductName, body: "Review their profile and decide.",
			data: map[string]string{"Listing": g.ProductName, "Signer": signer.DisplayName},
		})
	})
	if errors.Is(err, repos.ErrConflict) {
		return apierr.Conflict("You've already signed the NDA for this listing.")
	}
	return err
}

// ForSeller lists the NDAs signed on the seller's listings, pending first.
func (s *NDAService) ForSeller(ctx context.Context, ownerID uuid.UUID) ([]models.NDASignature, error) {
	sigs, err := repos.NDASignaturesForSeller(ctx, s.pool, ownerID)
	if err != nil {
		return nil, err
	}
	return s.withBuyers(ctx, sigs)
}

// Decide approves (unveils the confidential details) or declines a signed NDA.
// A seller can change their mind either way.
func (s *NDAService) Decide(ctx context.Context, ownerID, signatureID uuid.UUID, approve bool) (models.NDASignature, error) {
	status := models.NDAStatusDeclined
	if approve {
		status = models.NDAStatusApproved
	}
	var before models.NDASignature
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		before, err = repos.GetNDASignatureForSeller(ctx, tx, signatureID, ownerID, true)
		if errors.Is(err, repos.ErrNotFound) {
			return errNDANotFound
		}
		if err != nil || before.Status == status {
			return err
		}
		if approve {
			exclusive, err := repos.ExclusiveBuyer(ctx, tx, before.ListingID)
			if err != nil {
				return err
			}
			if exclusive != uuid.Nil && exclusive != before.Signer.ID {
				return apierr.Conflict("The seller is in exclusive talks, so new buyers can't be approved yet.")
			}
		}
		if err := repos.SetNDASignatureStatus(ctx, tx, signatureID, status); err != nil {
			return err
		}
		// Deciding is the seller's own access control, so a block doesn't stop
		// it. Each change of mind would be another notice, so the buyer gets none.
		blocked, err := repos.Blocked(ctx, tx, ownerID, before.Signer.ID)
		if err != nil || blocked {
			return err
		}
		return notifyNDADecision(ctx, tx, ownerID, before, approve)
	})
	if err != nil {
		return models.NDASignature{}, err
	}
	sig, err := repos.GetNDASignatureForSeller(ctx, s.pool, signatureID, ownerID, false)
	if err != nil {
		return models.NDASignature{}, err
	}
	filled, err := s.withBuyers(ctx, []models.NDASignature{sig})
	if err != nil {
		return models.NDASignature{}, err
	}
	return filled[0], nil
}

func (s *NDAService) withBuyers(ctx context.Context, sigs []models.NDASignature) ([]models.NDASignature, error) {
	if len(sigs) == 0 {
		return sigs, nil
	}
	ids := make([]uuid.UUID, len(sigs))
	for i := range sigs {
		ids[i] = sigs[i].Signer.ID
	}
	cards, err := repos.BuyerSummaries(ctx, s.pool, ids)
	if err != nil {
		return nil, err
	}
	for i := range sigs {
		sigs[i].Buyer = cards[sigs[i].Signer.ID]
	}
	return sigs, nil
}

// notifyNDADecision tells the buyer what the seller decided. The decision can
// change back and forth, so each one is its own event. The name is read after
// the status changed, so an approved buyer sees the real one.
func notifyNDADecision(ctx context.Context, tx repos.DBTX, sellerID uuid.UUID, sig models.NDASignature, approve bool) error {
	seller, err := repos.GetUserByID(ctx, tx, sellerID)
	if err != nil {
		return err
	}
	name, err := shownName(ctx, tx, sig.ListingID, sig.Signer.ID)
	if err != nil {
		return err
	}
	n := notice{
		userID: sig.Signer.ID, key: emailtpl.NDADeclined, dedupe: sig.ID.String() + eventSuffix(), path: listingPath(sig.ListingID),
		title: seller.DisplayName + " didn't share the details of " + name, body: "Your NDA was declined.",
		data: map[string]string{"Listing": name, "Seller": seller.DisplayName},
	}
	if approve {
		n.key = emailtpl.NDAApproved
		n.title, n.body = seller.DisplayName+" shared the details of "+name, "The confidential details are now visible to you."
	}
	return enqueue(ctx, tx, n)
}

// SignedFile is a signed NDA as a downloadable file.
type SignedFile struct {
	Filename    string
	ContentType string
	Data        []byte
}

// SignedDocument returns what a buyer signed: the custom PDF, or the built-in
// agreement as text.
func (s *NDAService) SignedDocument(ctx context.Context, ownerID, signatureID uuid.UUID) (SignedFile, error) {
	sig, err := repos.GetNDASignatureForSeller(ctx, s.pool, signatureID, ownerID, false)
	if errors.Is(err, repos.ErrNotFound) {
		return SignedFile{}, errNDANotFound
	}
	if err != nil {
		return SignedFile{}, err
	}
	if sig.Kind == models.NDACustom {
		d, err := repos.GetSignedNDADocument(ctx, s.pool, signatureID)
		if err != nil {
			return SignedFile{}, err
		}
		return SignedFile{Filename: d.Filename, ContentType: d.ContentType, Data: d.Data}, nil
	}
	return SignedFile{
		Filename:    "NDA - " + cleanFilename(sig.SignedName) + ".txt",
		ContentType: "text/plain; charset=utf-8",
		Data:        []byte(sig.AgreementText),
	}, nil
}

// cleanNDASettings validates a seller's NDA choices and puts the sections in
// display order.
func cleanNDASettings(mode string, hidden []string) (string, []string, error) {
	if !models.Valid(mode, models.NDAModes) {
		return "", nil, apierr.Validation("mode must be one of: " + strings.Join(models.NDAModes, ", ") + ".")
	}
	for _, h := range hidden {
		if !models.Valid(h, models.NDASections) {
			return "", nil, apierr.Validation("hidden must only contain: " + strings.Join(models.NDASections, ", ") + ".")
		}
	}
	out := []string{}
	for _, section := range models.NDASections {
		if slices.Contains(hidden, section) {
			out = append(out, section)
		}
	}
	if mode != models.NDANone && len(out) == 0 {
		return "", nil, apierr.Validation("Choose at least one thing to keep confidential until a buyer signs.")
	}
	return mode, out, nil
}

// SetNDA saves whether buyers must sign an NDA and what it hides. Allowed on a
// live listing. A custom NDA needs its document uploaded first.
func (s *StudioService) SetNDA(ctx context.Context, ownerID, productID uuid.UUID, mode string, hidden []string) (models.StudioProduct, error) {
	mode, hidden, err := cleanNDASettings(mode, hidden)
	if err != nil {
		return models.StudioProduct{}, err
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := lockOwnedContent(ctx, tx, ownerID, productID); err != nil {
			return err
		}
		current, err := repos.GetNDASettings(ctx, tx, productID)
		if err != nil {
			return err
		}
		if mode == models.NDACustom && current.DocumentID == nil {
			return apierr.Validation("Upload your NDA as a PDF before choosing it.")
		}
		if live, err := listingIsLive(ctx, tx, productID); err != nil {
			return err
		} else if live {
			if err := requireNDABlanksConfirmed(ctx, tx, productID, mode); err != nil {
				return err
			}
		}
		return repos.SetNDASettings(ctx, tx, productID, mode, hidden)
	})
	if err != nil {
		return models.StudioProduct{}, err
	}
	return s.Product(ctx, ownerID, productID)
}

var errPDFTooComplex = apierr.Validation("This PDF is too complex to process. Export it again from your word processor, without embedded images, and upload that.")

// UploadNDADocument stores the seller's own NDA (a PDF). Buyers who already
// signed keep the version they signed.
func (s *StudioService) UploadNDADocument(ctx context.Context, ownerID, productID uuid.UUID, filename string, data []byte) (models.StudioProduct, error) {
	return s.UploadNDADocumentConfirmed(ctx, ownerID, productID, filename, data, false)
}

// UploadNDADocumentConfirmed is UploadNDADocument with the seller's answer to
// the blank check (L-3): the file is checked for unfilled blanks and the result
// is shown in the Studio. While a live listing uses the custom NDA, a file with
// blanks is refused (NDA_HAS_BLANKS) unless confirmBlanks is set.
func (s *StudioService) UploadNDADocumentConfirmed(ctx context.Context, ownerID, productID uuid.UUID, filename string, data []byte, confirmBlanks bool) (models.StudioProduct, error) {
	if len(data) == 0 || len(data) > models.MaxNDADocumentBytes {
		return models.StudioProduct{}, apierr.Validation("Upload a PDF under 10 MB.")
	}
	if ct, _, _ := strings.Cut(http.DetectContentType(data), ";"); ct != "application/pdf" {
		return models.StudioProduct{}, apierr.Validation("Upload your NDA as a PDF.")
	}
	name := cleanFilename(filename)
	if !strings.HasSuffix(strings.ToLower(name), ".pdf") {
		name += ".pdf"
	}
	// Before the slow check, so only the seller of an editable product can ask
	// for it. The transaction below checks again under its lock.
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		_, err := lockOwnedContent(ctx, tx, ownerID, productID)
		return err
	})
	if err != nil {
		return models.StudioProduct{}, err
	}
	check, blanks, err := checkNDABlanks(ctx, data)
	if errors.Is(err, pdfguard.ErrTooLarge) {
		return models.StudioProduct{}, errPDFTooComplex
	}
	if err != nil {
		return models.StudioProduct{}, err
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := lockOwnedContent(ctx, tx, ownerID, productID); err != nil {
			return err
		}
		if check == models.NDACheckBlanks && !confirmBlanks {
			settings, err := repos.GetNDASettings(ctx, tx, productID)
			if err != nil {
				return err
			}
			live, err := listingIsLive(ctx, tx, productID)
			if err != nil {
				return err
			}
			if live && settings.Mode == models.NDACustom {
				return ndaBlanksError(blanks)
			}
		}
		if err := repos.ReplaceNDADocument(ctx, tx, productID, name, "application/pdf", data); err != nil {
			return err
		}
		return repos.SetNDADocumentCheck(ctx, tx, productID, check, blanks, confirmBlanks && check == models.NDACheckBlanks)
	})
	if err != nil {
		return models.StudioProduct{}, err
	}
	return s.Product(ctx, ownerID, productID)
}

// studioNDA is the NDA section of a product's Studio detail.
func studioNDA(ctx context.Context, db repos.DBTX, productID uuid.UUID) (models.StudioNDA, error) {
	settings, err := repos.GetNDASettings(ctx, db, productID)
	if err != nil {
		return models.StudioNDA{}, err
	}
	out := models.StudioNDA{Mode: settings.Mode, Hidden: settings.Hidden, DocumentBlanks: []string{}}
	if settings.DocumentID != nil {
		if out.DocumentName, err = repos.NDADocumentName(ctx, db, *settings.DocumentID); err != nil {
			return out, err
		}
		c, err := repos.GetNDADocumentCheck(ctx, db, *settings.DocumentID)
		if err != nil {
			return out, err
		}
		out.DocumentCheck, out.DocumentBlanks, out.DocumentBlanksConfirmed = c.Check, c.Blanks, c.ConfirmedAt != nil
	}
	out.PendingCount, err = repos.PendingNDACount(ctx, db, productID)
	return out, err
}

// ndaForViewer fills in the listing's NDA state for the visitor and strips
// whatever they may not see yet.
func ndaForViewer(ctx context.Context, db repos.DBTX, d *models.ListingDetail, viewerID *uuid.UUID) error {
	if !d.NDASettings.Required() {
		return nil
	}
	nda := &models.ListingNDA{Kind: d.NDASettings.Mode, Hidden: d.NDASettings.Hidden, Status: models.NDAStatusNone}
	if viewerID != nil {
		status, err := repos.NDAStatusFor(ctx, db, d.ProductID, *viewerID)
		if err != nil {
			return err
		}
		nda.Status = status
		nda.Unlocked = status == models.NDAStatusApproved ||
			(d.Viewer != nil && (d.Viewer.IsSeller || d.Viewer.DealID != nil))
	}
	if !nda.Unlocked {
		d.NDASettings.MaskDetail(d)
	}
	d.NDA = nda
	return nil
}
