package httpserver

import (
	"net/http"

	"github.com/productexit/productexit/server/internal/service"
)

// verifyTurnstile checks the Cloudflare token for action. A nil client skips
// the check, which is only for tests that do not wire Turnstile. The process
// always wires one: with no secret key, development skips and production
// fails closed.
func (h *handlers) verifyTurnstile(r *http.Request, token, action string) error {
	if h.deps.Turnstile == nil {
		return nil
	}
	return h.deps.Turnstile.Verify(r.Context(), token, h.clientIP(r), action)
}

func (h *handlers) turnstileSiteKey() string {
	if h.deps.Turnstile == nil {
		return ""
	}
	return h.deps.Turnstile.SiteKey()
}

// publicSettingsBody is GET /api/v1/settings. The site key is public; the
// secret is never added here.
type publicSettingsBody struct {
	service.PublicSettings
	TurnstileSiteKey string `json:"turnstileSiteKey"`
	// BackgroundChecks is true once Checkr is configured and a check can be
	// bought (or checks are free). Until then the SPA hides background checks.
	BackgroundChecks bool `json:"backgroundChecks"`
	// StripeConnect is true once sellers can approve access on Stripe's page
	// (Connect OAuth). Otherwise Studio asks for a read-only Stripe key.
	StripeConnect bool `json:"stripeConnect"`
}
