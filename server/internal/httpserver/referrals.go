package httpserver

import (
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/service"
)

const referralCookie = "ref"

// referralLanding handles a visit to /r/<code>. It sets the first-party cookie
// that signup reads, then sends the visitor to the valuation tool. An unknown
// code still redirects, without a cookie.
func (h *handlers) referralLanding(w http.ResponseWriter, r *http.Request) {
	code := chi.URLParam(r, "code")
	if service.ValidReferralCode(code) {
		http.SetCookie(w, &http.Cookie{
			Name:     referralCookie,
			Value:    code,
			Path:     "/",
			MaxAge:   int(service.ReferralCookieMaxAge / time.Second),
			HttpOnly: true,
			Secure:   h.deps.CookieSecure,
			SameSite: http.SameSiteLaxMode,
		})
	}
	http.Redirect(w, r, "/valuation", http.StatusFound)
}

// referralCodeFromCookie returns the referral code a visitor arrived with.
func referralCodeFromCookie(r *http.Request) string {
	c, err := r.Cookie(referralCookie)
	if err != nil || !service.ValidReferralCode(c.Value) {
		return ""
	}
	return c.Value
}

func (h *handlers) referralSummary(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	sum, err := h.deps.Referrals.Summary(r.Context(), userID)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, sum)
	return nil
}

// uploadTaxForm stores the referrer's W-9. Multipart field "file", 2 MB at most.
func (h *handlers) uploadTaxForm(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	const max = 2 << 20
	r.Body = http.MaxBytesReader(w, r.Body, max+512)
	if err := r.ParseMultipartForm(max); err != nil {
		return apierr.Validation("Upload a PDF, PNG or JPEG under 2 MB.")
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		return apierr.Validation("Choose a file to upload.")
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(io.LimitReader(file, max+1))
	if err != nil {
		return err
	}
	if err := h.deps.Referrals.UploadTaxForm(r.Context(), userID, header.Filename, data); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *handlers) adminReferrals(w http.ResponseWriter, r *http.Request, _ uuid.UUID) error {
	rows, err := h.deps.Referrals.FlaggedReferrals(r.Context())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": rows})
	return nil
}

func (h *handlers) adminRewards(w http.ResponseWriter, r *http.Request, _ uuid.UUID) error {
	status := r.URL.Query().Get("status")
	if status == "" {
		status = "approved"
	}
	rows, err := h.deps.Referrals.RewardsForPayout(r.Context(), status)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": rows})
	return nil
}

func (h *handlers) adminClearReferral(w http.ResponseWriter, r *http.Request, actor uuid.UUID) error {
	id, err := uuidParam(r, "referralId")
	if err != nil {
		return err
	}
	if err := h.deps.Referrals.ClearFlag(r.Context(), actor, id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *handlers) adminVoidReferral(w http.ResponseWriter, r *http.Request, actor uuid.UUID) error {
	id, err := uuidParam(r, "referralId")
	if err != nil {
		return err
	}
	if err := h.deps.Referrals.VoidReferral(r.Context(), actor, id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *handlers) adminPayReward(w http.ResponseWriter, r *http.Request, actor uuid.UUID) error {
	id, err := uuidParam(r, "rewardId")
	if err != nil {
		return err
	}
	var req struct {
		Reference string `json:"reference"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil {
		return apierr.Validation("Send the payment reference.")
	}
	if err := h.deps.Referrals.PayReward(r.Context(), actor, id, req.Reference); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *handlers) adminTaxForm(w http.ResponseWriter, r *http.Request, _ uuid.UUID) error {
	id, err := uuidParam(r, "userId")
	if err != nil {
		return err
	}
	f, err := h.deps.Referrals.TaxFormForAdmin(r.Context(), id)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", f.ContentType)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": f.Filename}))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, no-store")
	_, _ = w.Write(f.Data)
	return nil
}

// referralRoutes are the signed-in referral routes.
func (h *handlers) referralRoutes(r chi.Router) {
	r.Get("/me/referrals", withUser(h.referralSummary))
	r.Put("/me/referrals/tax-form", withUser(h.uploadTaxForm))
}

// adminReferralRoutes are mounted in the admin group.
func (h *handlers) adminReferralRoutes(r chi.Router) {
	r.Get("/referrals", withUser(h.adminReferrals))
	r.Get("/referral-rewards", withUser(h.adminRewards))
	r.Post("/referrals/{referralId}/clear", withUser(h.adminClearReferral))
	r.Post("/referrals/{referralId}/void", withUser(h.adminVoidReferral))
	r.Post("/referral-rewards/{rewardId}/pay", withUser(h.adminPayReward))
	r.Get("/referrers/{userId}/tax-form", withUser(h.adminTaxForm))
}
