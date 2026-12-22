package httpserver

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func (h *handlers) blockRoutes(r chi.Router) {
	r.Get("/me/blocks", withUser(h.listBlocks))
	r.Put("/me/blocks/{userId}", withUser(h.blockUser))
	r.Delete("/me/blocks/{userId}", withUser(h.unblockUser))
}

func (h *handlers) listBlocks(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	blocks, err := h.deps.Blocks.List(r.Context(), userID)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"blocks": blocks})
	return nil
}

func (h *handlers) blockUser(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	other, err := uuidParam(r, "userId")
	if err != nil {
		return err
	}
	if err := h.deps.Blocks.Block(r.Context(), userID, other); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *handlers) unblockUser(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	other, err := uuidParam(r, "userId")
	if err != nil {
		return err
	}
	if err := h.deps.Blocks.Unblock(r.Context(), userID, other); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
