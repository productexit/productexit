package service

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/pdfblanks"
	"github.com/productexit/productexit/server/internal/repos"
)

// CodeNDAHasBlanks refuses a listing whose custom NDA PDF seems to have unfilled
// blanks the seller hasn't confirmed (L-3).
const CodeNDAHasBlanks = "NDA_HAS_BLANKS"

func ndaBlanksError(blanks []string) *apierr.Error {
	e := apierr.New(http.StatusConflict, CodeNDAHasBlanks,
		"Your NDA PDF seems to have blanks that aren't filled in: "+strings.Join(blanks, ", ")+
			". Upload a completed version, or confirm in the NDA settings that buyers should sign it as it is.")
	e.Missing = blanks
	return e
}

// checkNDABlanks runs the upload check on a custom NDA.
func checkNDABlanks(ctx context.Context, pdf []byte) (string, []string, error) {
	r, err := pdfblanks.Find(ctx, pdf)
	if err != nil {
		return "", nil, err
	}
	switch {
	case !r.Readable:
		return models.NDACheckUnreadable, []string{}, nil
	case len(r.Blanks) > 0:
		return models.NDACheckBlanks, r.Blanks, nil
	default:
		return models.NDACheckClear, []string{}, nil
	}
}

// requireNDABlanksConfirmed refuses a custom NDA with unconfirmed blanks. A file
// the check couldn't read, or one uploaded before the check existed, passes:
// the Studio asks the seller to check it by eye.
func requireNDABlanksConfirmed(ctx context.Context, db repos.DBTX, productID uuid.UUID, mode string) error {
	if mode != models.NDACustom {
		return nil
	}
	settings, err := repos.GetNDASettings(ctx, db, productID)
	if err != nil || settings.DocumentID == nil {
		return err
	}
	c, err := repos.GetNDADocumentCheck(ctx, db, *settings.DocumentID)
	if err != nil {
		return err
	}
	if c.Check == models.NDACheckBlanks && c.ConfirmedAt == nil {
		return ndaBlanksError(c.Blanks)
	}
	return nil
}

// listingIsLive reports whether buyers can see the product's current listing
// (or it is waiting for review), so an NDA change reaches them at once.
func listingIsLive(ctx context.Context, db repos.DBTX, productID uuid.UUID) (bool, error) {
	l, err := repos.CurrentListing(ctx, db, productID, true)
	if errors.Is(err, repos.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	switch l.Status {
	case models.ListingPublished, models.ListingUnderOffer, models.ListingPendingReview:
		return true, nil
	}
	return false, nil
}

// ConfirmNDABlanks records that the seller has seen the blanks found in their
// custom NDA and wants buyers to sign it as it is (for example, lines the buyer
// completes). Uploading a new file asks again.
func (s *StudioService) ConfirmNDABlanks(ctx context.Context, ownerID, productID uuid.UUID) (models.StudioProduct, error) {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := lockOwnedContent(ctx, tx, ownerID, productID); err != nil {
			return err
		}
		settings, err := repos.GetNDASettings(ctx, tx, productID)
		if err != nil {
			return err
		}
		if settings.DocumentID == nil {
			return apierr.Validation("Upload your NDA as a PDF first.")
		}
		ok, err := repos.ConfirmNDADocumentBlanks(ctx, tx, *settings.DocumentID)
		if err != nil || !ok {
			return err
		}
		return repos.AddAudit(ctx, tx, ownerID, "nda.blanks_confirmed", "product", productID,
			map[string]any{"documentId": settings.DocumentID.String()})
	})
	if err != nil {
		return models.StudioProduct{}, err
	}
	return s.Product(ctx, ownerID, productID)
}
