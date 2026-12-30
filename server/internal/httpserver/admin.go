package httpserver

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/emailtpl"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/service"
)

// requireActive rejects an account that has been suspended, even when its
// access token is still valid.
func (h *handlers) requireActive(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		userID, err := currentUser(r)
		if err == nil {
			err = h.deps.Auth.EnsureActive(r.Context(), userID)
		}
		if err != nil {
			apierr.Write(w, r, err)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// staffTwoFactor refuses staff who haven't turned two-factor on (epic 25.3).
func (h *handlers) staffTwoFactor(ctx context.Context, userID uuid.UUID) error {
	if h.deps.MFA == nil {
		return nil
	}
	missing, err := h.deps.MFA.StaffMustEnable(ctx, userID)
	if err != nil {
		return err
	}
	if missing {
		return apierr.New(http.StatusForbidden, service.CodeMFARequired,
			"Turn on two-factor authentication in Security settings before using the admin portal.")
	}
	return nil
}

// adminStepUp asks for a fresh second factor.
func (h *handlers) adminStepUp(ctx context.Context, userID uuid.UUID) error {
	if h.deps.MFA == nil {
		return nil
	}
	return h.deps.MFA.RequireStepUp(ctx, userID)
}

// staffWriteStepUp asks for a fresh second factor before any staff write. The
// ten minutes a code lasts belong to the account, not to the session that sent
// it. Drawing an email preview changes nothing, and the editor asks for one as
// you type.
func (h *handlers) staffWriteStepUp(r *http.Request, userID uuid.UUID) error {
	if r.Method == http.MethodGet || r.Method == http.MethodHead ||
		((strings.Contains(r.URL.Path, "/email-templates/") || strings.Contains(r.URL.Path, "/email-design/")) && strings.HasSuffix(r.URL.Path, "/preview")) {
		return nil
	}
	return h.adminStepUp(r.Context(), userID)
}

// withStaffTwoFactor guards a route outside the admin portal that staff use too,
// such as a reviewer reading a data room. Everyone else passes.
func (h *handlers) withStaffTwoFactor(next func(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error) http.HandlerFunc {
	return withUser(func(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
		if err := h.staffTwoFactor(r.Context(), userID); err != nil {
			return err
		}
		return next(w, r, userID)
	})
}

// withAdminStepUp guards an admin read that hands out personal documents or
// lists. Writes are covered by requireAdmin already.
func (h *handlers) withAdminStepUp(next func(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error) http.HandlerFunc {
	return withUser(func(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
		if err := h.adminStepUp(r.Context(), userID); err != nil {
			return err
		}
		return next(w, r, userID)
	})
}

// requireAdmin rejects anyone who is not an admin. Role is read from the
// database, so a demotion takes effect before the access token expires.
func (h *handlers) requireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		userID, err := currentUser(r)
		if err == nil {
			err = h.deps.Admin.Authorize(r.Context(), userID)
		}
		if err == nil {
			err = h.staffTwoFactor(r.Context(), userID)
		}
		if err == nil {
			err = h.staffWriteStepUp(r, userID)
		}
		if err != nil {
			apierr.Write(w, r, err)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (h *handlers) listAuditLog(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	q := r.URL.Query()
	limit, err := int64Param(q, "limit")
	if err != nil {
		return err
	}
	page, err := h.deps.Admin.AuditLog(r.Context(), userID, service.AuditQuery{
		ActorID:  q.Get("actorId"),
		Action:   q.Get("action"),
		Entity:   q.Get("entity"),
		EntityID: q.Get("entityId"),
		From:     q.Get("from"),
		To:       q.Get("to"),
		Cursor:   q.Get("cursor"),
		Limit:    int(limit),
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, page)
	return nil
}

// adminSortParam reads a staff table's ?sort=&order=. The service checks the column.
func adminSortParam(q url.Values) (repos.AdminSort, error) {
	order := q.Get("order")
	if order != "" && order != "asc" && order != "desc" {
		return repos.AdminSort{}, apierr.Validation("order must be asc or desc.")
	}
	return repos.AdminSort{Column: q.Get("sort"), Desc: order == "desc"}, nil
}

func (h *handlers) listAdminUsers(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	q := r.URL.Query()
	limit, err := int64Param(q, "limit")
	if err != nil {
		return err
	}
	offset, err := int64Param(q, "offset")
	if err != nil {
		return err
	}
	sort, err := adminSortParam(q)
	if err != nil {
		return err
	}
	page, err := h.deps.Admin.SearchUsers(r.Context(), userID, repos.AdminUserFilter{
		Query:  q.Get("q"),
		Role:   q.Get("role"),
		Status: q.Get("status"),
		Sort:   sort,
	}, int(limit), int(offset))
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, page)
	return nil
}

func (h *handlers) setUserRole(w http.ResponseWriter, r *http.Request, actorID uuid.UUID) error {
	targetID, err := uuidParam(r, "userId")
	if err != nil {
		return err
	}
	var req struct {
		PlatformRole string `json:"platformRole"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		return err
	}
	user, err := h.deps.Admin.SetRole(r.Context(), actorID, targetID, req.PlatformRole)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, struct {
		User models.AdminUser `json:"user"`
	}{User: user})
	return nil
}

func (h *handlers) getAdminUser(w http.ResponseWriter, r *http.Request, actorID uuid.UUID) error {
	targetID, err := uuidParam(r, "userId")
	if err != nil {
		return err
	}
	detail, err := h.deps.Admin.UserDetail(r.Context(), actorID, targetID)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, struct {
		User models.AdminUserDetail `json:"user"`
	}{User: detail})
	return nil
}

func (h *handlers) suspendUser(w http.ResponseWriter, r *http.Request, actorID uuid.UUID) error {
	targetID, err := uuidParam(r, "userId")
	if err != nil {
		return err
	}
	var req struct {
		Reason string `json:"reason"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		return err
	}
	res, err := h.deps.Admin.Suspend(r.Context(), actorID, targetID, req.Reason)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, res)
	return nil
}

func (h *handlers) reinstateUser(w http.ResponseWriter, r *http.Request, actorID uuid.UUID) error {
	targetID, err := uuidParam(r, "userId")
	if err != nil {
		return err
	}
	res, err := h.deps.Admin.Reinstate(r.Context(), actorID, targetID)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, res)
	return nil
}

func (h *handlers) clearEmailSuppression(w http.ResponseWriter, r *http.Request, actorID uuid.UUID) error {
	targetID, err := uuidParam(r, "userId")
	if err != nil {
		return err
	}
	detail, err := h.deps.Admin.ClearEmailSuppression(r.Context(), actorID, targetID)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, struct {
		User models.AdminUserDetail `json:"user"`
	}{User: detail})
	return nil
}

// setReferralReward sets one referrer's negotiated share of the success fee,
// or clears it (rewardBps null) so the platform rate applies.
func (h *handlers) setReferralReward(w http.ResponseWriter, r *http.Request, actorID uuid.UUID) error {
	targetID, err := uuidParam(r, "userId")
	if err != nil {
		return err
	}
	var req struct {
		RewardBps *int `json:"rewardBps"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		return err
	}
	detail, err := h.deps.Admin.SetReferralReward(r.Context(), actorID, targetID, req.RewardBps)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, struct {
		User models.AdminUserDetail `json:"user"`
	}{User: detail})
	return nil
}

// setSuccessFeeWaiver waives or restores the success fee on one seller's future deals.
func (h *handlers) setSuccessFeeWaiver(w http.ResponseWriter, r *http.Request, actorID uuid.UUID) error {
	targetID, err := uuidParam(r, "userId")
	if err != nil {
		return err
	}
	var req struct {
		Waived *bool `json:"waived"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		return err
	}
	if req.Waived == nil {
		return apierr.Validation("waived is required.")
	}
	detail, err := h.deps.Admin.SetSuccessFeeWaiver(r.Context(), actorID, targetID, *req.Waived)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, struct {
		User models.AdminUserDetail `json:"user"`
	}{User: detail})
	return nil
}

func (h *handlers) listIntegrations(w http.ResponseWriter, r *http.Request, actorID uuid.UUID) error {
	list, err := h.deps.Admin.Integrations(r.Context(), actorID)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, list)
	return nil
}

func (h *handlers) updateIntegrations(w http.ResponseWriter, r *http.Request, actorID uuid.UUID) error {
	var req struct {
		Values map[string]string `json:"values"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		return err
	}
	list, err := h.deps.Admin.UpdateIntegrations(r.Context(), actorID, req.Values)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, list)
	return nil
}

func (h *handlers) listEmailTemplates(w http.ResponseWriter, r *http.Request, actorID uuid.UUID) error {
	list, err := h.deps.Admin.EmailTemplates(r.Context(), actorID)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, list)
	return nil
}

type emailTemplateBody struct {
	Subject string `json:"subject"`
	Body    string `json:"body"`
	// Blocks is missing when the admin iPhone app edits an email as text.
	Blocks []emailtpl.Block `json:"blocks"`
}

func (b emailTemplateBody) content() emailtpl.Content {
	return emailtpl.Content{Subject: b.Subject, Body: b.Body, Blocks: b.Blocks}
}

func (h *handlers) saveEmailTemplate(w http.ResponseWriter, r *http.Request, actorID uuid.UUID) error {
	var req emailTemplateBody
	if err := decodeJSON(w, r, &req); err != nil {
		return err
	}
	t, err := h.deps.Admin.SaveEmailTemplate(r.Context(), actorID, chi.URLParam(r, "key"), req.content())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, t)
	return nil
}

func (h *handlers) resetEmailTemplate(w http.ResponseWriter, r *http.Request, actorID uuid.UUID) error {
	t, err := h.deps.Admin.ResetEmailTemplate(r.Context(), actorID, chi.URLParam(r, "key"))
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, t)
	return nil
}

func (h *handlers) previewEmailTemplate(w http.ResponseWriter, r *http.Request, actorID uuid.UUID) error {
	var req emailTemplateBody
	if err := decodeJSON(w, r, &req); err != nil {
		return err
	}
	p, err := h.deps.Admin.PreviewEmailTemplate(r.Context(), actorID, chi.URLParam(r, "key"), req.content())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, p)
	return nil
}

func (h *handlers) testEmailTemplate(w http.ResponseWriter, r *http.Request, actorID uuid.UUID) error {
	var req emailTemplateBody
	if err := decodeJSON(w, r, &req); err != nil {
		return err
	}
	res, err := h.deps.Admin.SendTestEmail(r.Context(), actorID, chi.URLParam(r, "key"), req.content())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, res)
	return nil
}

func (h *handlers) getEmailDesign(w http.ResponseWriter, r *http.Request, actorID uuid.UUID) error {
	return writeDesign(w)(h.deps.Admin.EmailDesign(r.Context(), actorID))
}

func (h *handlers) resetEmailDesign(w http.ResponseWriter, r *http.Request, actorID uuid.UUID) error {
	return writeDesign(w)(h.deps.Admin.ResetEmailDesign(r.Context(), actorID))
}

type emailDesignBody struct {
	Design emailtpl.Design `json:"design"`
	// Key is the email to show the design on; not used when saving.
	Key string `json:"key"`
}

func (h *handlers) saveEmailDesign(w http.ResponseWriter, r *http.Request, actorID uuid.UUID) error {
	var req emailDesignBody
	if err := decodeJSON(w, r, &req); err != nil {
		return err
	}
	return writeDesign(w)(h.deps.Admin.SaveEmailDesign(r.Context(), actorID, req.Design))
}

func (h *handlers) previewEmailDesign(w http.ResponseWriter, r *http.Request, actorID uuid.UUID) error {
	var req emailDesignBody
	if err := decodeJSON(w, r, &req); err != nil {
		return err
	}
	p, err := h.deps.Admin.PreviewEmailDesign(r.Context(), actorID, req.Design, req.Key)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, p)
	return nil
}

func (h *handlers) testEmailDesign(w http.ResponseWriter, r *http.Request, actorID uuid.UUID) error {
	var req emailDesignBody
	if err := decodeJSON(w, r, &req); err != nil {
		return err
	}
	res, err := h.deps.Admin.SendDesignTest(r.Context(), actorID, req.Design, req.Key)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, res)
	return nil
}

// writeDesign writes an email design, or passes the error on.
func writeDesign(w http.ResponseWriter) func(models.EmailDesignView, error) error {
	return func(v models.EmailDesignView, err error) error {
		if err != nil {
			return err
		}
		writeJSON(w, http.StatusOK, v)
		return nil
	}
}

func (h *handlers) uploadEmailImage(w http.ResponseWriter, r *http.Request, actorID uuid.UUID) error {
	const problem = "Use a PNG, JPEG or GIF image under 1 MB."
	r.Body = http.MaxBytesReader(w, r.Body, service.MaxEmailImageBytes+4096)
	if err := r.ParseMultipartForm(service.MaxEmailImageBytes); err != nil {
		return apierr.Validation(problem)
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		return apierr.Validation("Choose an image to upload.")
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(file)
	if err != nil {
		return apierr.Validation(problem)
	}
	u, err := h.deps.Admin.UploadEmailImage(r.Context(), actorID, data)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]string{"url": u})
	return nil
}

// emailImage serves an image used in emails. Mail programs load it with no
// session, and it never changes.
func (h *handlers) emailImage(w http.ResponseWriter, r *http.Request) {
	body, contentType, err := h.deps.Admin.OpenEmailImage(r.Context(), chi.URLParam(r, "name"))
	if err != nil {
		apierr.Write(w, r, err)
		return
	}
	serveImage(w, r, body, contentType, "public, max-age=31536000, immutable", "image")
}
