package httpserver

import (
	"io"
	"log/slog"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/auth"
	"github.com/productexit/productexit/server/internal/service"
)

func TestPublicAPINeedsAnAPIKey(t *testing.T) {
	signer := auth.NewSigner("0123456789abcdef0123456789abcdef", time.Minute)
	h := NewHandler(Deps{
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), DB: fakeDB{}, Signer: signer,
		PublicAPI:         service.NewPublicAPIService(nil, nil, nil, "https://productexit.test"),
		PublicOpenAPISpec: []byte("openapi: 3.1.0"),
	})
	userToken, _, err := signer.Sign(uuid.New(), "u@example.com")
	if err != nil {
		t.Fatal(err)
	}
	for name, header := range map[string]http.Header{
		"no header":    nil,
		"not a bearer": {"Authorization": []string{"sk_abc"}},
		"user token":   {"Authorization": []string{"Bearer " + userToken}},
	} {
		for _, path := range []string{"/public-api/v1/listings", "/public-api/v1/listings/" + uuid.NewString()} {
			rec := do(h, http.MethodGet, path, header)
			if rec.Code != http.StatusUnauthorized {
				t.Errorf("%s %s = %d %s", name, path, rec.Code, rec.Body.String())
			}
		}
	}
	if rec := do(h, http.MethodGet, "/public-api/v1/openapi.yaml", nil); rec.Code != http.StatusOK {
		t.Errorf("contract = %d", rec.Code)
	}
	if rec := do(h, http.MethodPost, "/public-api/v1/listings", nil); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("the API is read only: %d", rec.Code)
	}
}
