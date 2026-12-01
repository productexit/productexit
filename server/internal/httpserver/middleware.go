package httpserver

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/auth"
)

// RequireAuth rejects requests without a valid Bearer access token and puts
// the verified claims on the request context.
func RequireAuth(signer *auth.Signer) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			header := r.Header.Get("Authorization")
			token, ok := strings.CutPrefix(header, "Bearer ")
			if !ok || token == "" {
				apierr.Write(w, r, apierr.Unauthorized("Authentication required."))
				return
			}
			claims, err := signer.Verify(token)
			if err != nil {
				apierr.Write(w, r, apierr.Unauthorized("Invalid or expired access token."))
				return
			}
			next.ServeHTTP(w, r.WithContext(auth.WithClaims(r.Context(), claims)))
		})
	}
}

// OptionalAuth attaches claims when a valid Bearer token belongs to an active
// account, and otherwise treats the request as anonymous. Public pages use it
// to show extra state to signed-in visitors. It never rejects a request.
//
// active is AuthService.EnsureActive, or a test double. When it reports the
// account suspended, deleted, or missing, the claims are left off, so a
// still-valid access token cannot keep member privileges such as early access.
// A nil active skips the lookup, for handlers built without an Auth service.
// An unexpected error from active is logged and also leaves the visitor anonymous.
func OptionalAuth(signer *auth.Signer, active func(context.Context, uuid.UUID) error) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok && token != "" {
				if claims, err := signer.Verify(token); err == nil && optionalAccountActive(r, claims, active) {
					r = r.WithContext(auth.WithClaims(r.Context(), claims))
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

// optionalAccountActive reports whether verified claims may be attached.
// Any error from active — suspension, a deleted or missing account, or a
// failed lookup — withholds the claims. The request itself still proceeds.
func optionalAccountActive(r *http.Request, claims *auth.Claims, active func(context.Context, uuid.UUID) error) bool {
	if active == nil {
		return true
	}
	userID, err := claims.UserID()
	if err != nil {
		return false
	}
	err = active(r.Context(), userID)
	if err == nil {
		return true
	}
	var apiErr *apierr.Error
	if !errors.As(err, &apiErr) {
		slog.ErrorContext(r.Context(), "optional auth account check", "err", err)
	}
	return false
}

func accessLog(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			next.ServeHTTP(ww, r)
			logger.InfoContext(r.Context(), "http request",
				"method", r.Method,
				"path", accessLogPath(r),
				"status", ww.Status(),
				"bytes", ww.BytesWritten(),
				"duration_ms", time.Since(start).Milliseconds(),
				"request_id", middleware.GetReqID(r.Context()),
			)
		})
	}
}

// accessLogPath is the path written to the access log. Chi's route pattern is
// read after the handler runs, so a secret in the path (the Escrow.com webhook
// token) is logged as {token}. When no pattern matched, the raw path is
// redacted the same way. Query strings are never included.
func accessLogPath(r *http.Request) string {
	if r == nil || r.URL == nil {
		return ""
	}
	path := ""
	if rctx := chi.RouteContext(r.Context()); rctx != nil {
		path = rctx.RoutePattern()
	}
	if path == "" {
		path = r.URL.Path
	}
	return redactSecretPath(path)
}

// secretPathPrefixes are URL prefixes whose next segment is a credential.
var secretPathPrefixes = []string{
	"/webhooks/escrowcom/",
}

// redactSecretPath replaces a credential path segment with {token}. A route
// pattern that already uses that placeholder is left unchanged.
func redactSecretPath(path string) string {
	if i := strings.IndexByte(path, '?'); i >= 0 {
		path = path[:i]
	}
	for _, prefix := range secretPathPrefixes {
		i := strings.Index(path, prefix)
		if i < 0 {
			continue
		}
		rest := path[i+len(prefix):]
		seg, after, _ := strings.Cut(rest, "/")
		if seg == "" || seg == "{token}" {
			continue
		}
		path = path[:i+len(prefix)] + "{token}"
		if after != "" {
			path += "/" + after
		}
	}
	return path
}
