package httpserver

import (
	"net/http"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/ratelimit"
)

func (h *handlers) clientIP(r *http.Request) string {
	return ratelimit.ResolveClientIP(r, h.deps.TrustedProxies, h.deps.ProxySecret)
}

// checkLimit counts a hit against the named rule and returns a 429 error when
// the key is over it. Use it where the key comes from the request body.
func (h *handlers) checkLimit(r *http.Request, name, key string) error {
	if ok, retry := h.deps.RateLimits.Check(r.Context(), name, key); !ok {
		return apierr.RateLimited(retry)
	}
	return nil
}

// limitIP limits a route per client address. Use it on unauthenticated routes.
func (h *handlers) limitIP(name string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if err := h.checkLimit(r, name, h.clientIP(r)); err != nil {
				apierr.Write(w, r, err)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// limitUser limits a route per signed-in user. Put it after RequireAuth.
func (h *handlers) limitUser(name string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			id, err := currentUser(r)
			if err == nil {
				err = h.checkLimit(r, name, id.String())
			}
			if err != nil {
				apierr.Write(w, r, err)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
