package httpserver

import (
	"net/http"

	"github.com/google/uuid"
)

func (h *handlers) adminGetIdentityThreshold(w http.ResponseWriter, r *http.Request, actor uuid.UUID) error {
	out, err := h.deps.Admin.IdentityThreshold(r.Context(), actor)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (h *handlers) adminSetIdentityThreshold(w http.ResponseWriter, r *http.Request, actor uuid.UUID) error {
	var in struct {
		AmountCents int64 `json:"amountCents"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		return err
	}
	out, err := h.deps.Admin.SetIdentityThreshold(r.Context(), actor, in.AmountCents)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}
