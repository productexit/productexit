package httpserver

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/service"
)

func (h *handlers) setSaleTypes(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	id, err := uuidParam(r, "productId")
	if err != nil {
		return err
	}
	var req struct {
		SaleTypes []string `json:"saleTypes"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		return err
	}
	if err := h.deps.DealStructures.SetSaleTypes(r.Context(), userID, id, req.SaleTypes); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *handlers) dealStructures(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	id, err := uuidParam(r, "dealId")
	if err != nil {
		return err
	}
	out, err := h.deps.DealStructures.Structures(r.Context(), userID, id)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (h *handlers) saveDisclosure(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	id, err := uuidParam(r, "dealId")
	if err != nil {
		return err
	}
	var req struct {
		Jurisdiction string `json:"jurisdiction"`
		Confirmed    bool   `json:"noUndisclosedLiabilities"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		return err
	}
	if err := h.deps.DealStructures.SaveDisclosure(r.Context(), userID, id, req.Jurisdiction, req.Confirmed); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *handlers) proposeSellerNote(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	id, err := uuidParam(r, "dealId")
	if err != nil {
		return err
	}
	var req service.SellerNoteInput
	if err := decodeJSON(w, r, &req); err != nil {
		return err
	}
	if err := h.deps.DealStructures.ProposeSellerNote(r.Context(), userID, id, req); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *handlers) acceptSellerNote(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	id, err := uuidParam(r, "dealId")
	if err != nil {
		return err
	}
	var req service.Signing
	if err := decodeJSON(w, r, &req); err != nil {
		return err
	}
	h.stampSigning(r, &req)
	if err := h.deps.DealStructures.AcceptSellerNote(r.Context(), userID, id, req); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *handlers) countersignSellerNote(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	id, err := uuidParam(r, "dealId")
	if err != nil {
		return err
	}
	var req service.Signing
	if err := decodeJSON(w, r, &req); err != nil {
		return err
	}
	h.stampSigning(r, &req)
	if err := h.deps.DealStructures.CountersignSellerNote(r.Context(), userID, id, req); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *handlers) confirmInstallment(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	id, err := uuidParam(r, "dealId")
	if err != nil {
		return err
	}
	inst, err := uuidParam(r, "installmentId")
	if err != nil {
		return err
	}
	if err := h.deps.DealStructures.ConfirmInstallment(r.Context(), userID, id, inst); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *handlers) proposeEarnout(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	id, err := uuidParam(r, "dealId")
	if err != nil {
		return err
	}
	var req service.EarnoutInput
	if err := decodeJSON(w, r, &req); err != nil {
		return err
	}
	if err := h.deps.DealStructures.ProposeEarnout(r.Context(), userID, id, req); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *handlers) acceptEarnout(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	id, err := uuidParam(r, "dealId")
	if err != nil {
		return err
	}
	var req service.Signing
	if err := decodeJSON(w, r, &req); err != nil {
		return err
	}
	h.stampSigning(r, &req)
	if err := h.deps.DealStructures.AcceptEarnout(r.Context(), userID, id, req); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *handlers) confirmMeasurement(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	id, err := uuidParam(r, "dealId")
	if err != nil {
		return err
	}
	m, err := uuidParam(r, "measurementId")
	if err != nil {
		return err
	}
	if err := h.deps.DealStructures.ConfirmMeasurement(r.Context(), userID, id, m); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *handlers) saveTransitionPlan(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	id, err := uuidParam(r, "dealId")
	if err != nil {
		return err
	}
	var req service.TransitionPlanInput
	if err := decodeJSON(w, r, &req); err != nil {
		return err
	}
	if err := h.deps.DealStructures.SaveTransitionPlan(r.Context(), userID, id, req); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *handlers) logSupportSession(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	id, err := uuidParam(r, "dealId")
	if err != nil {
		return err
	}
	var req struct {
		Hours     float64 `json:"hours"`
		SessionOn string  `json:"sessionOn"`
		Notes     string  `json:"notes"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		return err
	}
	sid, err := h.deps.DealStructures.LogSupportSession(r.Context(), userID, id, req.Hours, req.SessionOn, req.Notes)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": sid})
	return nil
}

func (h *handlers) confirmSupportSession(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	id, err := uuidParam(r, "dealId")
	if err != nil {
		return err
	}
	sid, err := uuidParam(r, "sessionId")
	if err != nil {
		return err
	}
	if err := h.deps.DealStructures.ConfirmSupportSession(r.Context(), userID, id, sid); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// dealStructureRoutes are the signed-in routes for a deal's shape.
func (h *handlers) dealStructureRoutes(r chi.Router) {
	r.Put("/studio/products/{productId}/listing/sale-types", withUser(h.setSaleTypes))
	r.Get("/deals/{dealId}/structure", withUser(h.dealStructures))
	r.Put("/deals/{dealId}/disclosure", withUser(h.saveDisclosure))
	r.Put("/deals/{dealId}/seller-note", withUser(h.proposeSellerNote))
	r.Post("/deals/{dealId}/seller-note/accept", withUser(h.acceptSellerNote))
	r.Post("/deals/{dealId}/seller-note/countersign", withUser(h.countersignSellerNote))
	r.Post("/deals/{dealId}/installments/{installmentId}/confirm", withUser(h.confirmInstallment))
	r.Put("/deals/{dealId}/earnout", withUser(h.proposeEarnout))
	r.Post("/deals/{dealId}/earnout/accept", withUser(h.acceptEarnout))
	r.Post("/deals/{dealId}/earnout-measurements/{measurementId}/confirm", withUser(h.confirmMeasurement))
	r.Put("/deals/{dealId}/transition-plan", withUser(h.saveTransitionPlan))
	r.Post("/deals/{dealId}/support-sessions", withUser(h.logSupportSession))
	r.Post("/deals/{dealId}/support-sessions/{sessionId}/confirm", withUser(h.confirmSupportSession))
}
