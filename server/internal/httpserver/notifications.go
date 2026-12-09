package httpserver

import (
	"errors"
	"html"
	"net/http"
	"strconv"
	"strings"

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

// unsubscribe is the link in every optional email, including the newsletter.
// GET only shows a confirmation page: corporate scanners prefetch GET and
// must not change preferences. POST is the confirmation button and what mail
// clients send for List-Unsubscribe-Post (RFC 8058). The signed token is the
// credential, so no sign-in is needed.
func (h *handlers) unsubscribe(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
	if r.Method == http.MethodPost {
		h.unsubscribePost(w, r)
		return
	}
	h.unsubscribeConfirm(w, r)
}

// unsubscribeConfirm shows the button. It never calls Unsubscribe.
func (h *handlers) unsubscribeConfirm(w http.ResponseWriter, r *http.Request) {
	token := strings.TrimSpace(r.URL.Query().Get("token"))
	category, err := h.deps.Notifications.ParseUnsubscribe(token)
	if err != nil {
		writeUnsubscribeError(w, r, h.deps.PublicWebOrigin, err)
		return
	}
	label := emailtpl.CategoryLabel(category)
	writeUnsubscribePage(w, "Unsubscribe from "+label+" emails?",
		"Nothing has changed yet. Confirm to stop "+label+" emails from Product Exit. Emails that need your attention, like a deal that needs you to act, are still sent.",
		h.deps.PublicWebOrigin, r.URL.RequestURI(), token)
}

// unsubscribePost switches the category off. The token is in the query (the
// link mail clients POST to, and the confirmation form's action) or, if not,
// in the form body. A List-Unsubscribe=One-Click body is the RFC 8058 signal
// and is not required: the confirmation button is a POST too.
func (h *handlers) unsubscribePost(w http.ResponseWriter, r *http.Request) {
	category, err := h.deps.Notifications.Unsubscribe(r.Context(), unsubscribePostToken(w, r))
	if err != nil {
		writeUnsubscribeError(w, r, h.deps.PublicWebOrigin, err)
		return
	}
	writeUnsubscribePage(w, "You're unsubscribed",
		"You won't get "+emailtpl.CategoryLabel(category)+" emails from Product Exit any more. Emails that need your attention, like a deal that needs you to act, are still sent.",
		h.deps.PublicWebOrigin, "", "")
}

// unsubscribePostToken reads the signed token. The query wins when it is set,
// which is how RFC 8058 posts the List-Unsubscribe URL. The hidden field is
// the fallback when a client drops the query on submit.
func unsubscribePostToken(w http.ResponseWriter, r *http.Request) string {
	if token := strings.TrimSpace(r.URL.Query().Get("token")); token != "" {
		return token
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := r.ParseForm(); err != nil {
		return ""
	}
	return strings.TrimSpace(r.PostForm.Get("token"))
}

func writeUnsubscribeError(w http.ResponseWriter, r *http.Request, origin string, err error) {
	var ae *apierr.Error
	if !errors.As(err, &ae) || ae.Status >= 500 {
		apierr.Write(w, r, err)
		return
	}
	w.WriteHeader(http.StatusBadRequest)
	writeUnsubscribePage(w, "This link isn't valid",
		"The unsubscribe link is damaged or incomplete. You can change your email preferences in your settings.",
		origin, "", "")
}

// writeUnsubscribePage renders the confirmation, success, or error page.
// A non-empty token adds the POST form that actually unsubscribes. action is
// the current request URI, so the token stays in the query.
func writeUnsubscribePage(w http.ResponseWriter, title, message, origin, action, token string) {
	var b strings.Builder
	writeUnsubscribePageTo(&b, title, message, origin, action, token, "Unsubscribe")
	_, _ = w.Write([]byte(b.String()))
}

// writeUnsubscribePageTo writes the page; button labels the POST form's button.
func writeUnsubscribePageTo(b *strings.Builder, title, message, origin, action, token, button string) {
	b.WriteString(`<!doctype html><html lang="en"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1"><title>`)
	b.WriteString(html.EscapeString(title))
	b.WriteString(` · Product Exit</title>
<style>body{font:17px/1.55 system-ui,sans-serif;max-width:32rem;margin:15vh auto;padding:0 1.5rem;color:#0f172a}
h1{font-size:1.75rem;margin:0 0 .5rem}a{color:#1d4ed8;font-weight:600}
button{font:inherit;font-weight:600;background:#1d4ed8;color:#fff;border:0;border-radius:.4rem;padding:.55rem 1.1rem;cursor:pointer}</style></head><body><main>
<h1>`)
	b.WriteString(html.EscapeString(title))
	b.WriteString(`</h1><p>`)
	b.WriteString(html.EscapeString(message))
	b.WriteString(`</p>`)
	if token != "" {
		b.WriteString(`<form method="post" action="`)
		b.WriteString(html.EscapeString(action))
		b.WriteString(`"><input type="hidden" name="token" value="`)
		b.WriteString(html.EscapeString(token))
		b.WriteString(`"><p><button type="submit">`)
		b.WriteString(html.EscapeString(button))
		b.WriteString(`</button></p></form>`)
	}
	if origin != "" {
		b.WriteString(`<p><a href="`)
		b.WriteString(html.EscapeString(origin))
		b.WriteString(`/studio/settings">Manage your email notifications</a></p>`)
	}
	b.WriteString(`</main></body></html>`)
}

func (h *handlers) listEmailDeliveries(w http.ResponseWriter, r *http.Request, actorID uuid.UUID) error {
	list, err := h.deps.Admin.EmailDeliveries(r.Context(), actorID, r.URL.Query().Get("template"))
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, list)
	return nil
}
