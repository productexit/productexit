package service

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/csv"
	"errors"
	"io"
	"strconv"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

// maySeeEarly reports whether a signed-in non-member may open a listing before
// it is public: its seller, staff, or someone who already has an offer, a deal
// or a signed NDA on it.
func (s *ListingService) maySeeEarly(ctx context.Context, d models.ListingDetail, viewerID *uuid.UUID) (bool, error) {
	if viewerID == nil || d.Viewer == nil {
		return false, nil
	}
	if d.Viewer.IsSeller || d.Viewer.PendingOffer != nil || d.Viewer.DealID != nil {
		return true, nil
	}
	u, err := repos.GetUserByID(ctx, s.pool, *viewerID)
	if errors.Is(err, repos.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if u.PlatformRole == models.RoleAdmin || u.PlatformRole == models.RoleSupport {
		return true, nil
	}
	status, err := repos.NDAStatusFor(ctx, s.pool, d.ProductID, *viewerID)
	return err == nil && status != models.NDAStatusNone, err
}

// shareToken is the key in a seller's share link. It is derived, not stored,
// and only matters until the listing is public.
func (s *ListingService) shareToken(listingID uuid.UUID) string {
	mac := hmac.New(sha256.New, s.shareSecret)
	mac.Write([]byte("listing-share:" + listingID.String()))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil)[:18])
}

func (s *ListingService) validShareToken(listingID uuid.UUID, token string) bool {
	return len(s.shareSecret) > 0 && token != "" && hmac.Equal([]byte(token), []byte(s.shareToken(listingID)))
}

// ShareLink is what a seller sends to someone before the listing is public.
type ShareLink struct {
	// Path is the listing's path with the share token.
	Path  string `json:"path"`
	Token string `json:"token"`
}

// ShareLinkFor returns the share link of the seller's own live listing.
func (s *ListingService) ShareLinkFor(ctx context.Context, userID, productID uuid.UUID) (ShareLink, error) {
	id, err := ownedLiveListing(ctx, s.pool, userID, productID)
	if err != nil {
		return ShareLink{}, err
	}
	d, err := s.Detail(ctx, id, &userID)
	if err != nil {
		return ShareLink{}, err
	}
	token := s.shareToken(id)
	return ShareLink{Path: d.Path + "?share=" + token, Token: token}, nil
}

// ownedLiveListing returns the published or under-offer listing of a product
// the user owns.
func ownedLiveListing(ctx context.Context, db repos.DBTX, userID, productID uuid.UUID) (uuid.UUID, error) {
	var id uuid.UUID
	err := db.QueryRow(ctx, `SELECT l.id FROM listings l JOIN products p ON p.id = l.product_id
		WHERE p.id = $1 AND p.owner_id = $2 AND l.status IN ('published', 'under_offer')
		ORDER BY l.created_at DESC LIMIT 1`, productID, userID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return id, apierr.NotFound("This product has no live listing.")
	}
	return id, err
}

// ShowToEveryone ends the early-access window of the seller's live listing and
// alerts the saved searches that were waiting for it.
func (s *StudioService) ShowToEveryone(ctx context.Context, userID, productID uuid.UUID) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		id, err := ownedLiveListing(ctx, tx, userID, productID)
		if err != nil {
			return err
		}
		if err := repos.ShowListingToEveryone(ctx, tx, id); err != nil {
			return err
		}
		return matchSavedSearches(ctx, tx, id)
	})
}

// ExportMetrics writes every month of a listing's metrics as CSV. It is a Pro
// buyer benefit (the seller may also use it), and an NDA that hides the
// financials from this user blocks it.
func (s *ListingService) ExportMetrics(ctx context.Context, userID, listingID uuid.UUID, w io.Writer) error {
	d, err := s.Detail(ctx, listingID, &userID)
	if err != nil {
		return err
	}
	isSeller := d.Viewer != nil && d.Viewer.IsSeller
	if !d.ProViewer && !isSeller {
		return membershipRequired("Exporting metrics is a Pro buyer benefit.")
	}
	if d.NDASettings.Hides(models.NDASectionFinancials) && (d.NDA == nil || !d.NDA.Unlocked) {
		return apierr.New(403, "NDA_REQUIRED", "Sign the NDA to see this listing's financials.")
	}
	history, err := repos.MRRHistory(ctx, s.pool, d.ProductID, 0)
	if err != nil {
		return err
	}
	// Amounts are whole cents, so nothing is rounded.
	out := csv.NewWriter(w)
	cents := func(v *int64) string {
		if v == nil {
			return ""
		}
		return strconv.FormatInt(*v, 10)
	}
	rows := [][]string{{"month", "currency", "mrr_cents", "revenue_cents", "new_mrr_cents", "expansion_mrr_cents",
		"contraction_mrr_cents", "churned_mrr_cents", "verified"}}
	for _, p := range history {
		rows = append(rows, []string{p.Period, d.Currency, strconv.FormatInt(p.MRRCents, 10), strconv.FormatInt(p.RevenueCents, 10),
			cents(p.NewMRRCents), cents(p.ExpansionMRRCents), cents(p.ContractionMRRCents), cents(p.ChurnedMRRCents),
			strconv.FormatBool(p.Verified)})
	}
	return out.WriteAll(rows)
}
