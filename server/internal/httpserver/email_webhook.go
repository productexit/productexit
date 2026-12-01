package httpserver

import (
	"io"
	"net/http"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/resend"
)

func (h *handlers) resendWebhook(w http.ResponseWriter, r *http.Request) {
	if h.deps.EmailSuppression == nil {
		apierr.Write(w, r, apierr.Unavailable("Email suppression isn't available on this server."))
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		apierr.Write(w, r, apierr.BadRequest("Invalid Resend event."))
		return
	}
	headers := resend.Headers{
		ID:        firstHeader(r, "svix-id", "webhook-id"),
		Timestamp: firstHeader(r, "svix-timestamp", "webhook-timestamp"),
		Signature: firstHeader(r, "svix-signature", "webhook-signature"),
	}
	if err := h.deps.EmailSuppression.HandleWebhook(r.Context(), body, headers); err != nil {
		apierr.Write(w, r, err)
		return
	}
	w.WriteHeader(http.StatusOK)
}

func firstHeader(r *http.Request, names ...string) string {
	for _, name := range names {
		if v := r.Header.Get(name); v != "" {
			return v
		}
	}
	return ""
}
