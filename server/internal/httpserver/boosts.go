package httpserver

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/service"
)

// Listing boosts (epic 32 phase B): the seller's Studio card, the staff queue
// and the "would you boost again" links.

func (h *handlers) boostStudioRoutes(r chi.Router) {
	r.Get("/studio/products/{productId}/boost", withUser(h.studioBoost))
	r.Get("/studio/products/{productId}/boost/creatives/{file}", withUser(h.studioBoostCreative))
	r.Put("/studio/products/{productId}/boost/copy", withUser(h.studioBoostCopy))
	r.Post("/studio/products/{productId}/boost/approve", withUser(h.studioBoostApprove))
	r.Post("/studio/products/{productId}/boost/cancel", withUser(h.studioBoostCancel))
}

func (h *handlers) boostStaffRoutes(r chi.Router) {
	r.Get("/boosts", withUser(h.adminBoosts))
	r.Get("/boosts/{boostId}", withUser(h.adminBoost))
	r.Get("/boosts/{boostId}/creatives/{file}", withUser(h.adminBoostCreative))
}

func (h *handlers) boostAdminRoutes(r chi.Router) {
	r.Post("/boosts/{boostId}/approve", withUser(h.adminApproveBoost))
	r.Post("/boosts/{boostId}/request-changes", withUser(h.adminBoostRequestChanges))
	r.Put("/boosts/{boostId}/copy", withUser(h.adminBoostCopy))
	r.Post("/boosts/{boostId}/reject", withUser(h.adminRejectBoost))
	r.Post("/boosts/{boostId}/launch", withUser(h.adminLaunchBoost))
	r.Post("/boosts/{boostId}/stats", withUser(h.adminBoostStats))
	r.Post("/boosts/{boostId}/stats/csv", withUser(h.adminBoostStatsCSV))
	r.Post("/boosts/{boostId}/pause", withUser(h.adminPauseBoost))
	r.Post("/boosts/{boostId}/resume", withUser(h.adminResumeBoost))
	r.Post("/boosts/{boostId}/end", withUser(h.adminEndBoost))
	// Phase C: the Marketing API.
	r.Post("/boosts/{boostId}/sync", withUser(h.adminSyncBoost))
	r.Post("/boosts/{boostId}/retry", withUser(h.adminRetryBoost))
	r.Get("/integrations/meta-ads", withUser(h.adminMetaAdsConnection))
}

func (h *handlers) studioBoost(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	productID, err := uuidParam(r, "productId")
	if err != nil {
		return err
	}
	view, err := h.deps.Boosts.Studio(r.Context(), userID, productID)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, view)
	return nil
}

func writeBoostPNG(w http.ResponseWriter, png []byte) {
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(png) //nolint:gosec // a PNG rendered by us, served as image/png
}

func (h *handlers) studioBoostCreative(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	productID, err := uuidParam(r, "productId")
	if err != nil {
		return err
	}
	png, err := h.deps.Boosts.Preview(r.Context(), userID, productID, chi.URLParam(r, "file"))
	if err != nil {
		return err
	}
	writeBoostPNG(w, png)
	return nil
}

type boostCopyRequest struct {
	Headline    string `json:"headline"`
	PrimaryText string `json:"primaryText"`
}

func (h *handlers) studioBoostCopy(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	productID, err := uuidParam(r, "productId")
	if err != nil {
		return err
	}
	var req boostCopyRequest
	if err := decodeJSON(w, r, &req); err != nil {
		return err
	}
	view, err := h.deps.Boosts.EditCopy(r.Context(), userID, productID, req.Headline, req.PrimaryText)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, view)
	return nil
}

// boostApproveRequest names the creative version the approver saw: a 409
// answers one that changed since (an edit, or a new ad after a mask change).
type boostApproveRequest struct {
	CreativeVersion int `json:"creativeVersion"`
}

func (req boostApproveRequest) check() error {
	if req.CreativeVersion < 1 {
		return apierr.Validation("creativeVersion is required: the version of the ad you reviewed.")
	}
	return nil
}

func (h *handlers) studioBoostApprove(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	productID, err := uuidParam(r, "productId")
	if err != nil {
		return err
	}
	var req boostApproveRequest
	if err := decodeJSON(w, r, &req); err != nil {
		return err
	}
	if err := req.check(); err != nil {
		return err
	}
	view, err := h.deps.Boosts.Approve(r.Context(), userID, productID, req.CreativeVersion)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, view)
	return nil
}

func (h *handlers) studioBoostCancel(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	productID, err := uuidParam(r, "productId")
	if err != nil {
		return err
	}
	view, err := h.deps.Boosts.Cancel(r.Context(), userID, productID)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, view)
	return nil
}

// --- Staff ---

func (h *handlers) adminBoosts(w http.ResponseWriter, r *http.Request, _ uuid.UUID) error {
	list, err := h.deps.Boosts.AdminList(r.Context(), r.URL.Query().Get("tab"))
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"boosts": list})
	return nil
}

func (h *handlers) adminBoost(w http.ResponseWriter, r *http.Request, actorID uuid.UUID) error {
	id, err := uuidParam(r, "boostId")
	if err != nil {
		return err
	}
	d, err := h.deps.Boosts.AdminDetail(r.Context(), actorID, id)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, d)
	return nil
}

func (h *handlers) adminBoostCreative(w http.ResponseWriter, r *http.Request, _ uuid.UUID) error {
	id, err := uuidParam(r, "boostId")
	if err != nil {
		return err
	}
	png, err := h.deps.Boosts.AdminPreview(r.Context(), id, chi.URLParam(r, "file"))
	if err != nil {
		return err
	}
	writeBoostPNG(w, png)
	return nil
}

// adminBoostAction runs an admin action and answers with the boost's page.
func (h *handlers) adminBoostAction(w http.ResponseWriter, r *http.Request, actorID uuid.UUID, body any,
	act func(id uuid.UUID) error) error {
	id, err := uuidParam(r, "boostId")
	if err != nil {
		return err
	}
	if body != nil {
		if err := decodeJSON(w, r, body); err != nil {
			return err
		}
	}
	if err := act(id); err != nil {
		return err
	}
	d, err := h.deps.Boosts.AdminDetail(r.Context(), actorID, id)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, d)
	return nil
}

func (h *handlers) adminApproveBoost(w http.ResponseWriter, r *http.Request, actorID uuid.UUID) error {
	var req boostApproveRequest
	return h.adminBoostAction(w, r, actorID, &req, func(id uuid.UUID) error {
		if err := req.check(); err != nil {
			return err
		}
		return h.deps.Boosts.StaffApprove(r.Context(), actorID, id, req.CreativeVersion)
	})
}

type boostNoteRequest struct {
	Note string `json:"note"`
}

func (h *handlers) adminBoostRequestChanges(w http.ResponseWriter, r *http.Request, actorID uuid.UUID) error {
	var req boostNoteRequest
	return h.adminBoostAction(w, r, actorID, &req, func(id uuid.UUID) error {
		return h.deps.Boosts.RequestChanges(r.Context(), actorID, id, req.Note)
	})
}

func (h *handlers) adminBoostCopy(w http.ResponseWriter, r *http.Request, actorID uuid.UUID) error {
	var req boostCopyRequest
	return h.adminBoostAction(w, r, actorID, &req, func(id uuid.UUID) error {
		return h.deps.Boosts.StaffEditCopy(r.Context(), actorID, id, req.Headline, req.PrimaryText)
	})
}

func (h *handlers) adminRejectBoost(w http.ResponseWriter, r *http.Request, actorID uuid.UUID) error {
	var req struct {
		Reason string `json:"reason"`
	}
	return h.adminBoostAction(w, r, actorID, &req, func(id uuid.UUID) error {
		return h.deps.Boosts.Reject(r.Context(), actorID, id, req.Reason)
	})
}

func (h *handlers) adminLaunchBoost(w http.ResponseWriter, r *http.Request, actorID uuid.UUID) error {
	var req struct {
		StartsAt       *time.Time `json:"startsAt"`
		MetaCampaignID string     `json:"metaCampaignId"`
	}
	return h.adminBoostAction(w, r, actorID, &req, func(id uuid.UUID) error {
		return h.deps.Boosts.MarkLaunched(r.Context(), actorID, id, req.StartsAt, req.MetaCampaignID)
	})
}

func (h *handlers) adminBoostStats(w http.ResponseWriter, r *http.Request, actorID uuid.UUID) error {
	var req struct {
		Days          []service.BoostDayInput `json:"days"`
		LifetimeReach *int64                  `json:"lifetimeReach"`
	}
	return h.adminBoostAction(w, r, actorID, &req, func(id uuid.UUID) error {
		return h.deps.Boosts.EnterStats(r.Context(), actorID, id, req.Days, req.LifetimeReach)
	})
}

func (h *handlers) adminBoostStatsCSV(w http.ResponseWriter, r *http.Request, actorID uuid.UUID) error {
	var req struct {
		CSV           string `json:"csv"`
		LifetimeReach *int64 `json:"lifetimeReach"`
	}
	return h.adminBoostAction(w, r, actorID, &req, func(id uuid.UUID) error {
		if len(req.CSV) > 64<<10 {
			return apierr.Validation("Paste at most 64 KB of CSV.")
		}
		days, err := service.ParseAdsManagerCSV(req.CSV)
		if err != nil {
			return err
		}
		return h.deps.Boosts.EnterStats(r.Context(), actorID, id, days, req.LifetimeReach)
	})
}

func (h *handlers) adminPauseBoost(w http.ResponseWriter, r *http.Request, actorID uuid.UUID) error {
	var req struct {
		Reason string `json:"reason"`
		Note   string `json:"note"`
	}
	return h.adminBoostAction(w, r, actorID, &req, func(id uuid.UUID) error {
		return h.deps.Boosts.Pause(r.Context(), actorID, id, req.Reason, req.Note)
	})
}

func (h *handlers) adminResumeBoost(w http.ResponseWriter, r *http.Request, actorID uuid.UUID) error {
	return h.adminBoostAction(w, r, actorID, nil, func(id uuid.UUID) error {
		return h.deps.Boosts.Resume(r.Context(), actorID, id)
	})
}

func (h *handlers) adminEndBoost(w http.ResponseWriter, r *http.Request, actorID uuid.UUID) error {
	var req boostNoteRequest
	return h.adminBoostAction(w, r, actorID, &req, func(id uuid.UUID) error {
		return h.deps.Boosts.EndEarly(r.Context(), actorID, id, req.Note)
	})
}

func (h *handlers) adminSyncBoost(w http.ResponseWriter, r *http.Request, actorID uuid.UUID) error {
	return h.adminBoostAction(w, r, actorID, nil, func(id uuid.UUID) error {
		return h.deps.Boosts.ForceSync(r.Context(), actorID, id)
	})
}

func (h *handlers) adminRetryBoost(w http.ResponseWriter, r *http.Request, actorID uuid.UUID) error {
	return h.adminBoostAction(w, r, actorID, nil, func(id uuid.UUID) error {
		return h.deps.Boosts.RetryMeta(r.Context(), actorID, id)
	})
}

func (h *handlers) adminMetaAdsConnection(w http.ResponseWriter, r *http.Request, _ uuid.UUID) error {
	writeJSON(w, http.StatusOK, h.deps.Boosts.MetaConnection(r.Context()))
	return nil
}

// --- "Would you boost again?" links: GET confirms, POST records. ---

func (h *handlers) boostSurvey(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
	token := strings.TrimSpace(r.URL.Query().Get("token"))
	if r.Method == http.MethodPost {
		if token == "" {
			r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
			if err := r.ParseForm(); err == nil {
				token = strings.TrimSpace(r.PostForm.Get("token"))
			}
		}
		answer, err := h.deps.Boosts.AnswerSurvey(r.Context(), token)
		if err != nil {
			writeBoostSurveyError(w, r, err)
			return
		}
		msg := "Thanks. We've noted that you wouldn't boost again. If you can tell us why, reply to the email."
		if answer == "yes" {
			msg = "Thanks. We've noted that you would boost a listing again."
		}
		writeUnsubscribePage(w, "Thanks for your answer", msg, "", "", "")
		return
	}
	_, answer, err := h.deps.Boosts.ParseSurvey(token)
	if err != nil {
		writeBoostSurveyError(w, r, err)
		return
	}
	question := "Would you boost a listing again? Confirm your answer: " + map[string]string{"yes": "yes.", "no": "no."}[answer]
	writeBoostSurveyPage(w, question, r.URL.RequestURI(), token)
}

func writeBoostSurveyError(w http.ResponseWriter, r *http.Request, err error) {
	var ae *apierr.Error
	if !errors.As(err, &ae) || ae.Status >= 500 {
		apierr.Write(w, r, err)
		return
	}
	w.WriteHeader(http.StatusBadRequest)
	writeUnsubscribePage(w, "This link isn't valid", "The link is damaged or incomplete.", "", "", "")
}

// writeBoostSurveyPage reuses the unsubscribe page's layout with its own button.
func writeBoostSurveyPage(w http.ResponseWriter, question, action, token string) {
	var b strings.Builder
	writeUnsubscribePageTo(&b, "Would you boost again?", question, "", action, token, "Send my answer")
	_, _ = w.Write([]byte(b.String()))
}
