package httpserver

import (
	"net/http"

	"github.com/google/uuid"
)

// adminReissueAgreements rewrites unsigned deal agreements from the current
// templates (all deals before funding, or one with dealId). Admin only; each
// deal changed is audited as deal.agreements_reissued.
func (h *handlers) adminReissueAgreements(w http.ResponseWriter, r *http.Request, actor uuid.UUID) error {
	var in struct {
		DealID *uuid.UUID `json:"dealId"`
	}
	if r.ContentLength != 0 {
		if err := decodeJSON(w, r, &in); err != nil {
			return err
		}
	}
	out, err := h.deps.Deals.ReissueAgreements(r.Context(), actor, in.DealID)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}
