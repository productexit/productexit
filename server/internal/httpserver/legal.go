package httpserver

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/service"
)

func (h *handlers) listLegal(w http.ResponseWriter, r *http.Request) {
	docs, err := h.deps.Legal.Current(r.Context())
	if err != nil {
		apierr.Write(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"documents": docs})
}

func (h *handlers) getLegal(w http.ResponseWriter, r *http.Request) {
	version := 0
	if v := chi.URLParam(r, "version"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			apierr.Write(w, r, apierr.NotFound("Document not found."))
			return
		}
		version = n
	}
	doc, err := h.deps.Legal.Get(r.Context(), chi.URLParam(r, "kind"), version)
	if err != nil {
		apierr.Write(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"document": doc})
}

func (h *handlers) pendingLegal(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	pending, err := h.deps.Legal.Pending(r.Context(), userID)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"pending": pending})
	return nil
}

func (h *handlers) acceptLegal(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	var req struct {
		DocumentIDs []uuid.UUID `json:"documentIds"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		return err
	}
	if err := h.deps.Legal.Accept(r.Context(), userID, req.DocumentIDs, h.clientIP(r), truncate(r.UserAgent(), 300)); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *handlers) adminLegal(w http.ResponseWriter, r *http.Request, _ uuid.UUID) error {
	docs, err := h.deps.Legal.All(r.Context())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"documents": docs})
	return nil
}

func (h *handlers) adminSaveLegal(w http.ResponseWriter, r *http.Request, actor uuid.UUID) error {
	var in service.SaveDraftInput
	if err := decodeJSON(w, r, &in); err != nil {
		return err
	}
	doc, err := h.deps.Legal.SaveDraft(r.Context(), actor, in)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"document": doc})
	return nil
}

func (h *handlers) adminPublishLegal(w http.ResponseWriter, r *http.Request, actor uuid.UUID) error {
	id, err := uuidParam(r, "documentId")
	if err != nil {
		return err
	}
	doc, err := h.deps.Legal.Publish(r.Context(), actor, id)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"document": doc})
	return nil
}

func (h *handlers) adminDeleteLegalDraft(w http.ResponseWriter, r *http.Request, _ uuid.UUID) error {
	id, err := uuidParam(r, "documentId")
	if err != nil {
		return err
	}
	if err := h.deps.Legal.DeleteDraft(r.Context(), id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
