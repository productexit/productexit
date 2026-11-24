package httpserver

import (
	"bytes"
	"net/http"

	"github.com/google/uuid"
)

// showToEveryone ends the early-access window of the seller's live listing.
func (h *handlers) showToEveryone(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	productID, err := uuidParam(r, "productId")
	if err != nil {
		return err
	}
	if err := h.deps.Studio.ShowToEveryone(r.Context(), userID, productID); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *handlers) shareLink(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	productID, err := uuidParam(r, "productId")
	if err != nil {
		return err
	}
	link, err := h.deps.Listings.ShareLinkFor(r.Context(), userID, productID)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"link": link})
	return nil
}

func (h *handlers) exportMetrics(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	id, err := uuidParam(r, "listingId")
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	if err := h.deps.Listings.ExportMetrics(r.Context(), userID, id, &buf); err != nil {
		return err
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="metrics-`+id.String()[:8]+`.csv"`)
	w.Header().Set("Cache-Control", "private, no-store")
	_, err = w.Write(buf.Bytes())
	return err
}
