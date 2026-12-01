package httpserver

import (
	"net/http"
	"strings"

	"github.com/productexit/productexit/server/internal/service"
)

// stampSigning records where a signature came from, taken from the request the
// same way as legal acceptances. Every signing handler calls it.
func (h *handlers) stampSigning(r *http.Request, s *service.Signing) {
	s.IP = h.clientIP(r)
	s.UserAgent = truncate(strings.ToValidUTF8(r.UserAgent(), ""), 300)
}

// esignConsent serves GET /api/v1/esign-consent: the wording a signer agrees to
// and the version to send back with the signature.
func (h *handlers) esignConsent(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"version": service.ESignConsentVersion, "text": service.ESignConsentText})
}
