package httpserver

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/safego"
	"github.com/productexit/productexit/server/internal/service"
)

// recordView counts a listing visit after the response has been written, so it
// never slows the page. The request's own context ends with the request, so it
// runs on a detached one with a short deadline.
func (h *handlers) recordView(r *http.Request, listingID uuid.UUID) {
	if h.deps.Analytics == nil {
		return
	}
	q := r.URL.Query()
	if q.Get("view") == "0" { // a refetch of a page the visitor already opened
		return
	}
	v := service.ViewContext{
		IP: h.clientIP(r), UserAgent: r.UserAgent(),
		Ref: clip(q.Get("ref"), 200), Src: clip(q.Get("src"), 40),
	}
	viewer := optionalUser(r)
	ctx := context.WithoutCancel(r.Context())
	safego.Go(ctx, "record listing view", func() {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		if err := h.deps.Analytics.RecordView(ctx, listingID, viewer, v); err != nil {
			h.deps.Logger.WarnContext(ctx, "record listing view", "err", err)
		}
	})
}

func clip(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

// listingAnalytics serves GET /studio/products/{productId}/analytics?range=7|30|90.
func (h *handlers) listingAnalytics(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	productID, err := uuidParam(r, "productId")
	if err != nil {
		return err
	}
	days := 30
	if s := r.URL.Query().Get("range"); s != "" {
		// A bad number is rejected by the service with the allowed values.
		if days, err = strconv.Atoi(s); err != nil {
			days = 0
		}
	}
	a, err := h.deps.Analytics.Analytics(r.Context(), userID, productID, days)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, a)
	return nil
}
