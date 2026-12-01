package httpserver

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/service"
)

// getListing serves GET /api/v1/listings/{listingId}. Public; signed-in
// visitors also get their own offer/deal state.
func (h *handlers) getListing(w http.ResponseWriter, r *http.Request) {
	id, err := h.deps.Listings.Resolve(r.Context(), chi.URLParam(r, "listingId"))
	if err != nil {
		apierr.Write(w, r, err)
		return
	}
	d, err := h.deps.Listings.SharedDetail(r.Context(), id, optionalUser(r), r.URL.Query().Get("share"))
	if err != nil {
		apierr.Write(w, r, err)
		return
	}
	if err := h.deps.Listings.ApplyDisplay(r.Context(), &d, r.URL.Query().Get("currency")); err != nil {
		apierr.Write(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"listing": d})
	h.recordView(r, id)
}

func (h *handlers) makeOffer(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	listingID, err := uuidParam(r, "listingId")
	if err != nil {
		return err
	}
	var in service.MakeOfferInput
	if err := decodeJSON(w, r, &in); err != nil {
		return err
	}
	ref, err := h.deps.Offers.MakeOffer(r.Context(), userID, listingID, in)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, map[string]any{"offer": ref})
	return nil
}

func (h *handlers) myOffers(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	offers, err := h.deps.Offers.MyOffers(r.Context(), userID)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"offers": offers})
	return nil
}

func (h *handlers) withdrawOffer(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	id, err := uuidParam(r, "offerId")
	if err != nil {
		return err
	}
	if err := h.deps.Offers.Withdraw(r.Context(), userID, id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *handlers) declineOffer(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	id, err := uuidParam(r, "offerId")
	if err != nil {
		return err
	}
	if err := h.deps.Offers.Decline(r.Context(), userID, id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *handlers) acceptOffer(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	id, err := uuidParam(r, "offerId")
	if err != nil {
		return err
	}
	var in service.AcceptOfferInput
	if err := decodeJSON(w, r, &in); err != nil {
		return err
	}
	h.stampSigning(r, &in.Signing)
	dealID, err := h.deps.Offers.Accept(r.Context(), userID, id, in)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, map[string]any{"dealId": dealID})
	return nil
}

// placeBid serves POST /api/v1/listings/{listingId}/bids and returns the
// refreshed listing so the bidder sees the new state immediately.
func (h *handlers) placeBid(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	listingID, err := uuidParam(r, "listingId")
	if err != nil {
		return err
	}
	var in struct {
		AmountCents int64  `json:"amountCents"`
		Currency    string `json:"currency"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		return err
	}
	if err := h.deps.Auctions.PlaceBidIn(r.Context(), userID, listingID, in.AmountCents, in.Currency); err != nil {
		return err
	}
	d, err := h.deps.Listings.Detail(r.Context(), listingID, &userID)
	if err != nil {
		return err
	}
	// The refreshed listing is shown in the same display currency as the page that bid.
	if err := h.deps.Listings.ApplyDisplay(r.Context(), &d, r.URL.Query().Get("currency")); err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, map[string]any{"listing": d})
	return nil
}

// counterOffer serves POST /api/v1/offers/{offerId}/counter.
func (h *handlers) counterOffer(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	id, err := uuidParam(r, "offerId")
	if err != nil {
		return err
	}
	var in service.CounterInput
	if err := decodeJSON(w, r, &in); err != nil {
		return err
	}
	ref, err := h.deps.Offers.Counter(r.Context(), userID, id, in)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, map[string]any{"offer": ref})
	return nil
}

// counterHighBid serves POST /api/v1/studio/products/{productId}/listing/counter-high-bid.
func (h *handlers) counterHighBid(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	productID, err := uuidParam(r, "productId")
	if err != nil {
		return err
	}
	var in service.CounterInput
	if err := decodeJSON(w, r, &in); err != nil {
		return err
	}
	ref, err := h.deps.Offers.CounterHighBid(r.Context(), userID, productID, in)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, map[string]any{"offer": ref})
	return nil
}
