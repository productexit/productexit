package httpserver

import (
	"net/http"

	"github.com/google/uuid"
)

func (h *handlers) adminDisputes(w http.ResponseWriter, r *http.Request, actor uuid.UUID) error {
	q := r.URL.Query()
	page, err := h.deps.Admin.Disputes(r.Context(), actor, q.Get("status"), q.Get("cursor"))
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, page)
	return nil
}

func (h *handlers) adminDispute(w http.ResponseWriter, r *http.Request, actor uuid.UUID) error {
	id, err := uuidParam(r, "disputeId")
	if err != nil {
		return err
	}
	d, err := h.deps.Admin.DisputeDetail(r.Context(), actor, id)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"dispute": d})
	return nil
}

func (h *handlers) adminDisputeNote(w http.ResponseWriter, r *http.Request, actor uuid.UUID) error {
	id, err := uuidParam(r, "disputeId")
	if err != nil {
		return err
	}
	var req struct {
		Body       string `json:"body"`
		Visibility string `json:"visibility"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		return err
	}
	if err := h.deps.Admin.AddDisputeNote(r.Context(), actor, id, req.Body, req.Visibility); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *handlers) adminResolveDispute(w http.ResponseWriter, r *http.Request, actor uuid.UUID) error {
	id, err := uuidParam(r, "disputeId")
	if err != nil {
		return err
	}
	var req struct {
		Outcome string `json:"outcome"`
		Note    string `json:"note"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		return err
	}
	if err := h.deps.Admin.ResolveDispute(r.Context(), actor, id, req.Outcome, req.Note); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *handlers) adminMessageReports(w http.ResponseWriter, r *http.Request, actor uuid.UUID) error {
	status := r.URL.Query().Get("status")
	if status == "" {
		status = "open"
	}
	reports, err := h.deps.Admin.MessageReports(r.Context(), actor, status)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"reports": reports})
	return nil
}

func (h *handlers) adminResolveMessageReport(w http.ResponseWriter, r *http.Request, actor uuid.UUID) error {
	id, err := uuidParam(r, "messageId")
	if err != nil {
		return err
	}
	var req struct {
		Action string `json:"action"`
		Reason string `json:"reason"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		return err
	}
	if err := h.deps.Admin.ResolveMessageReport(r.Context(), actor, id, req.Action, req.Reason); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
