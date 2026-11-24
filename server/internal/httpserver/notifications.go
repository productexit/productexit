package httpserver

import (
	"errors"
	"html"
	"net/http"
	"strconv"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/emailtpl"
)

func (h *handlers) listNotifications(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	limit := 0
	if v := r.URL.Query().Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			return apierr.Validation("limit must be a positive number.")
		}
		limit = n
	}
	page, err := h.deps.Notifications.List(r.Context(), userID, r.URL.Query().Get("cursor"), limit)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, page)
	return nil
}

func (h *handlers) unreadNotifications(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	n, err := h.deps.Notifications.UnreadCount(r.Context(), userID)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]int{"count": n})
	return nil
}

func (h *handlers) markNotificationsRead(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	var req struct {
		IDs []uuid.UUID `json:"ids"`
		All bool        `json:"all"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		return err
	}
	if err := h.deps.Notifications.MarkRead(r.Context(), userID, req.IDs, req.All); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// unsubscribe is the one-click link in every optional email. GET is the link
// itself; POST is what mail clients send for List-Unsubscribe-Post. The signed
// token is the credential, so no sign-in is needed.
func (h *handlers) unsubscribe(w http.ResponseWriter, r *http.Request) {
	category, err := h.deps.Notifications.Unsubscribe(r.Context(), r.URL.Query().Get("token"))
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
	if err != nil {
		var ae *apierr.Error
		if !errors.As(err, &ae) || ae.Status >= 500 {
			apierr.Write(w, r, err)
			return
		}
		w.WriteHeader(http.StatusBadRequest)
		writeUnsubscribePage(w, "This link isn't valid", "The unsubscribe link is damaged or incomplete. You can change your email preferences in your settings.", h.deps.PublicWebOrigin)
		return
	}
	writeUnsubscribePage(w, "You're unsubscribed",
		"You won't get "+emailtpl.CategoryLabel(category)+" emails from Product Exit any more. Emails that need your attention, like a deal that needs you to act, are still sent.",
		h.deps.PublicWebOrigin)
}

func writeUnsubscribePage(w http.ResponseWriter, title, message, origin string) {
	_, _ = w.Write([]byte(`<!doctype html><html lang="en"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1"><title>` + html.EscapeString(title) + ` · Product Exit</title>
<style>body{font:17px/1.55 system-ui,sans-serif;max-width:32rem;margin:15vh auto;padding:0 1.5rem;color:#0f172a}
h1{font-size:1.75rem;margin:0 0 .5rem}a{color:#1d4ed8;font-weight:600}</style></head><body><main>
<h1>` + html.EscapeString(title) + `</h1><p>` + html.EscapeString(message) + `</p>
<p><a href="` + html.EscapeString(origin) + `/studio/settings">Manage your email notifications</a></p>
</main></body></html>`))
}

func (h *handlers) listEmailDeliveries(w http.ResponseWriter, r *http.Request, actorID uuid.UUID) error {
	list, err := h.deps.Admin.EmailDeliveries(r.Context(), actorID, r.URL.Query().Get("template"))
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, list)
	return nil
}
