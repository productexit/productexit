package httpserver

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// executedRoutes serves the executed copies of signed documents. They belong to
// the signer and the counterparty only; they are not data-room files, so no
// folder or grant ever opens one.
func (h *handlers) executedRoutes(r chi.Router) {
	r.Get("/me/signed-documents", withUser(h.mySignedDocuments))
	r.Get("/deals/{dealId}/signed-documents", withUser(h.dealSignedDocuments))
	r.Get("/signed-documents/{documentId}/file", withUser(h.signedDocumentFile))
}

func (h *handlers) mySignedDocuments(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	docs, err := h.deps.Executed.Mine(r.Context(), userID)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"documents": docs})
	return nil
}

func (h *handlers) dealSignedDocuments(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	dealID, err := uuidParam(r, "dealId")
	if err != nil {
		return err
	}
	docs, err := h.deps.Executed.ForDeal(r.Context(), userID, dealID)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"documents": docs})
	return nil
}

func (h *handlers) signedDocumentFile(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	id, err := uuidParam(r, "documentId")
	if err != nil {
		return err
	}
	file, err := h.deps.Executed.Download(r.Context(), userID, id)
	if err != nil {
		return err
	}
	serveFile(w, r, file.Filename, file.ContentType, file.Data, "attachment")
	return nil
}

// adminDisputeDocument serves one party's copy to staff, from the dispute view.
func (h *handlers) adminDisputeDocument(w http.ResponseWriter, r *http.Request, actor uuid.UUID) error {
	disputeID, documentID, err := twoIDs(r, "disputeId", "documentId")
	if err != nil {
		return err
	}
	file, err := h.deps.Admin.DisputeDocument(r.Context(), actor, disputeID, documentID, r.URL.Query().Get("party"))
	if err != nil {
		return err
	}
	serveFile(w, r, file.Filename, file.ContentType, file.Data, "attachment")
	return nil
}
