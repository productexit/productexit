package service

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"io"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/storage"
)

func TestDataRoomAccessAndQuestions(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	dir := t.TempDir()
	svc := NewDataRoomService(pool, storage.New(dir, nil))

	seller := newUser(t, pool, "Seller")
	buyer := newUser(t, pool, "Priya Shah")
	stranger := newUser(t, pool, "Stranger")
	pending := newUser(t, pool, "Pending")
	cleanupUsers(t, pool, seller, buyer, stranger, pending)

	listing := publishedListing(t, pool, seller, "published")
	var productID uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT product_id FROM listings WHERE id = $1`, listing).Scan(&productID); err != nil {
		t.Fatal(err)
	}

	room, err := svc.Studio(ctx, seller, productID)
	if err != nil {
		t.Fatal(err)
	}
	if len(room.Folders) != len(models.StandardFolders) || room.Hint == "" {
		t.Fatalf("seeded room folders=%d hint=%q", len(room.Folders), room.Hint)
	}
	financials := folderNamed(t, room, "Financials")
	metrics := folderNamed(t, room, "Metrics")
	legal := folderNamed(t, room, "Legal")

	if _, err := svc.UpdateFolder(ctx, seller, productID, financials.ID, FolderPatch{Access: strPtr(models.AccessNDA)}); err == nil {
		t.Fatal("NDA access must be refused while the listing has no NDA")
	}

	exec(t, pool, `UPDATE products SET nda_mode = 'builtin' WHERE id = $1`, productID)
	room, err = svc.UpdateFolder(ctx, seller, productID, financials.ID, FolderPatch{Access: strPtr(models.AccessNDA)})
	if err != nil {
		t.Fatal(err)
	}
	financials = folderNamed(t, room, "Financials")

	if _, err := svc.Listing(ctx, stranger, listing); !errors.Is(err, errRoomNotFound) && codeOf(err) != "NOT_FOUND" {
		t.Fatalf("stranger err = %v", err)
	}
	if _, err := svc.Listing(ctx, buyer, listing); codeOf(err) != "NOT_FOUND" {
		t.Fatalf("unapproved buyer err = %v", err)
	}
	if _, err := svc.Listing(ctx, pending, listing); codeOf(err) != "NOT_FOUND" {
		t.Fatalf("pending signer err = %v", err)
	}

	exec(t, pool, `
		INSERT INTO nda_signatures (product_id, listing_id, signer_id, kind, agreement_text, signed_name, status)
		VALUES ($1, $2, $3, 'builtin', 'nda', 'Priya Shah', 'approved')`, productID, listing, buyer)

	pdfBytes := tinyPDF(t)
	room, err = svc.UploadFile(ctx, seller, productID, financials.ID, "pnl.pdf", pdfBytes)
	if err != nil {
		t.Fatal(err)
	}
	financials = folderNamed(t, room, "Financials")
	if len(financials.Files) != 1 {
		t.Fatalf("files = %+v", financials.Files)
	}
	fileID := financials.Files[0].ID

	seen, err := svc.Listing(ctx, buyer, listing)
	if err != nil {
		t.Fatal(err)
	}
	if len(folderNamed(t, seen, "Financials").Files) != 1 {
		t.Fatal("approved signer should see the file")
	}
	if folderNamed(t, seen, "Financials").Files[0].New {
		t.Fatal("the first visit has no new markers")
	}

	pngRaw := tinyPNG()
	room, err = svc.UploadFile(ctx, seller, productID, financials.ID, "shot.png", pngRaw)
	if err != nil {
		t.Fatal(err)
	}
	var imageID uuid.UUID
	for _, f := range folderNamed(t, room, "Financials").Files {
		if f.Mime == "image/png" {
			imageID = f.ID
		}
	}
	img, name, mime, err := svc.OpenFile(ctx, buyer, imageID, true)
	if err != nil || mime != "image/png" || name != "shot.png" || !bytes.Equal(img, pngRaw) {
		t.Fatalf("image = %s %s %d err %v", name, mime, len(img), err)
	}

	if _, _, _, err := svc.OpenFile(ctx, buyer, fileID, false); err != nil {
		t.Fatal(err)
	}
	body, _, mime, err := svc.OpenFile(ctx, buyer, fileID, true)
	if err != nil || mime != "application/pdf" || !bytes.HasPrefix(body, []byte("%PDF")) || bytes.Equal(body, pdfBytes) {
		t.Fatalf("pdf download mime=%s changed=%v err=%v", mime, !bytes.Equal(body, pdfBytes), err)
	}
	ownerBody, _, _, err := svc.OpenFile(ctx, seller, fileID, true)
	if err != nil || !bytes.Equal(ownerBody, pdfBytes) {
		t.Fatal("the seller download must be the original")
	}

	if _, err := svc.UpdateFolder(ctx, seller, productID, financials.ID, FolderPatch{ViewOnly: ptrBool(true)}); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := svc.OpenFile(ctx, buyer, fileID, true); codeOf(err) != "VIEW_ONLY" {
		t.Fatalf("view-only download err = %v", err)
	}
	if _, _, _, err := svc.OpenFile(ctx, seller, fileID, true); err != nil {
		t.Fatal("the seller can still download a view-only file")
	}

	room, err = svc.Studio(ctx, seller, productID)
	if err != nil {
		t.Fatal(err)
	}
	if len(room.Activity) != 1 || room.Activity[0].DisplayName != "Priya Shah" || room.Activity[0].Downloads < 1 || room.Activity[0].FilesViewed < 1 {
		t.Fatalf("activity = %+v", room.Activity)
	}

	room, err = svc.Grant(ctx, seller, productID, legal.ID, buyer)
	if err != nil {
		t.Fatal(err)
	}
	legal = folderNamed(t, room, "Legal")
	if legal.Access != models.AccessSellerOnly || len(legal.Grants) != 1 {
		t.Fatalf("grant = %+v", legal)
	}
	seen, err = svc.Listing(ctx, buyer, listing)
	if err != nil {
		t.Fatal(err)
	}
	if folderNamed(t, seen, "Legal").ID != legal.ID {
		t.Fatal("a grant should open a seller-only folder")
	}
	if _, err := svc.UpdateFolder(ctx, seller, productID, metrics.ID, FolderPatch{Access: strPtr(models.AccessLOI)}); err != nil {
		t.Fatal(err)
	}
	seen, err = svc.Listing(ctx, buyer, listing)
	if err != nil {
		t.Fatal(err)
	}
	if hasFolder(seen, "Metrics") {
		t.Fatal("an LOI folder is hidden before diligence")
	}

	dealID := diligenceDeal(t, pool, listing, seller, buyer)
	if dealRoom, err := svc.Deal(ctx, seller, dealID); err != nil || dealRoom.CanAsk {
		t.Fatalf("seller deal room canAsk=%v err=%v", dealRoom.CanAsk, err)
	}
	seen, err = svc.Listing(ctx, buyer, listing)
	if err != nil || !hasFolder(seen, "Metrics") || !seen.CanAsk {
		t.Fatalf("diligence view canAsk=%v err=%v", seen.CanAsk, err)
	}
	if _, err := svc.Listing(ctx, stranger, listing); codeOf(err) != "NOT_FOUND" {
		t.Fatalf("stranger after deal err = %v", err)
	}

	replaced, err := svc.ReplaceFile(ctx, seller, productID, fileID, "pnl-v2.pdf", tinyPDF(t))
	if err != nil {
		t.Fatal(err)
	}
	current := folderNamed(t, replaced, "Financials")
	var newID uuid.UUID
	for _, f := range current.Files {
		if f.Mime == "application/pdf" {
			newID = f.ID
			if len(f.Versions) != 1 || f.Versions[0].ID != fileID {
				t.Fatalf("versions = %+v", f.Versions)
			}
		}
	}
	if _, _, _, err := svc.OpenFile(ctx, buyer, fileID, false); codeOf(err) != "NOT_FOUND" {
		t.Fatalf("old version for buyer err = %v", err)
	}
	if _, _, _, err := svc.OpenFile(ctx, seller, fileID, false); err != nil {
		t.Fatal("the seller can open the replaced version")
	}
	if newID == uuid.Nil {
		t.Fatal("replacement id missing")
	}

	asked, err := svc.Ask(ctx, buyer, productID, &metrics.ID, "What is in the January cohort?")
	if err != nil || len(asked.Questions) != 1 || asked.Questions[0].Status != models.QuestionOpen {
		t.Fatalf("question = %+v err %v", asked.Questions, err)
	}
	var queued int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM email_outbox WHERE user_id = $1 AND template_key = 'dd_question_asked'`, seller).Scan(&queued); err != nil || queued != 1 {
		t.Fatalf("outbox = %d err %v", queued, err)
	}
	if _, err := svc.Ask(ctx, stranger, productID, nil, "hello"); codeOf(err) == "" {
		t.Fatal("a stranger must not ask")
	}
}

func folderNamed(t *testing.T, room models.DataRoom, name string) models.DataRoomFolder {
	t.Helper()
	for _, f := range room.Folders {
		if f.Name == name {
			return f
		}
	}
	t.Fatalf("folder %s missing", name)
	return models.DataRoomFolder{}
}

func hasFolder(room models.DataRoom, name string) bool {
	for _, f := range room.Folders {
		if f.Name == name {
			return true
		}
	}
	return false
}

func codeOf(err error) string {
	var ae *apierr.Error
	if errors.As(err, &ae) {
		return ae.Code
	}
	return ""
}

func strPtr(s string) *string { return &s }
func ptrBool(b bool) *bool    { return &b }

func tinyPNG() []byte {
	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func tinyPDF(t *testing.T) []byte {
	t.Helper()
	var pdf bytes.Buffer
	conf := model.NewStatelessConfiguration()
	if err := api.ImportImages(t.Context(), nil, &pdf, []io.Reader{bytes.NewReader(tinyPNG())}, pdfcpu.DefaultImportConfig(), conf); err != nil {
		t.Fatal(err)
	}
	return pdf.Bytes()
}

func diligenceDeal(t *testing.T, pool *pgxpool.Pool, listing, seller, buyer uuid.UUID) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	var offerID uuid.UUID
	if err := pool.QueryRow(ctx, `
		INSERT INTO offers (listing_id, buyer_id, amount_cents, currency, status, decided_at)
		VALUES ($1, $2, 1000000, 'USD', 'accepted', now()) RETURNING id`, listing, buyer).Scan(&offerID); err != nil {
		t.Fatal(err)
	}
	dealID, err := repos.CreateDeal(ctx, pool, repos.NewDeal{
		ListingID: listing, OfferID: &offerID, BuyerID: buyer, SellerID: seller,
		AmountCents: 1_000_000, AskingPriceCents: 1_000_000, Currency: "USD",
		FeeBps: 500, InspectionDays: 7,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	exec(t, pool, `UPDATE deals SET status = 'due_diligence' WHERE id = $1`, dealID)
	return dealID
}
