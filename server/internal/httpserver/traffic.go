package httpserver

import (
	"net/http"

	"github.com/google/uuid"
)

// connectPlausible serves POST /studio/products/{productId}/sources/plausible/api-key.
// The key is never echoed back.
func (h *handlers) connectPlausible(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	productID, err := uuidParam(r, "productId")
	if err != nil {
		return err
	}
	var req struct {
		APIKey string `json:"apiKey"`
		SiteID string `json:"siteId"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		return err
	}
	if err := h.deps.Traffic.ConnectPlausible(r.Context(), userID, productID, req.APIKey, req.SiteID); err != nil {
		return err
	}
	p, err := h.deps.Studio.Product(r.Context(), userID, productID)
	if err != nil {
		return err
	}
	writeProduct(w, http.StatusOK, p)
	return nil
}

// disconnectPlausible serves DELETE /studio/products/{productId}/sources/plausible.
func (h *handlers) disconnectPlausible(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	productID, err := uuidParam(r, "productId")
	if err != nil {
		return err
	}
	if err := h.deps.Traffic.DisconnectPlausible(r.Context(), userID, productID); err != nil {
		return err
	}
	p, err := h.productAfterDisconnect(r.Context(), userID, productID)
	if err != nil {
		return err
	}
	writeProduct(w, http.StatusOK, p)
	return nil
}
