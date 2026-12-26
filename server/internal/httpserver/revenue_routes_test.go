package httpserver

import (
	"net/http"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// Stripe has its own /sources/stripe routes for Connect OAuth and disconnecting,
// and its pasted key must still reach the {kind}/api-key route beside them.
func TestSourceRoutes(t *testing.T) {
	r := chi.NewRouter()
	(&handlers{}).studioRoutes(r)
	base := "/studio/products/" + uuid.NewString() + "/sources/"
	const pattern = "/studio/products/{productId}/sources/"
	for _, c := range []struct{ method, path, want string }{
		{http.MethodPost, "stripe/api-key", "{kind}/api-key"},
		{http.MethodPost, "paddle/api-key", "{kind}/api-key"},
		{http.MethodPost, "plausible/api-key", "plausible/api-key"},
		{http.MethodPost, "stripe/connect", "stripe/connect"},
		{http.MethodDelete, "stripe", "stripe"},
	} {
		ctx := chi.NewRouteContext()
		if !r.Match(ctx, c.method, base+c.path) || ctx.RoutePattern() != pattern+c.want {
			t.Errorf("%s %s matched %q, want %q", c.method, c.path, ctx.RoutePattern(), pattern+c.want)
		}
		if c.want == "{kind}/api-key" && ctx.URLParam("kind")+"/api-key" != c.path {
			t.Errorf("%s: kind = %q", c.path, ctx.URLParam("kind"))
		}
	}
}
