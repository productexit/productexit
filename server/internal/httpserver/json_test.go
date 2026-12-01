package httpserver

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/productexit/productexit/server/internal/apierr"
)

func TestDecodeJSONHidesInternals(t *testing.T) {
	for _, body := range []string{`{"nope":1}`, `{"name":5}`, `{bad`} {
		r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
		var dst struct {
			Name string `json:"name"`
		}
		err := decodeJSON(httptest.NewRecorder(), r, &dst)
		var ae *apierr.Error
		if !errors.As(err, &ae) {
			t.Fatalf("%s: want *apierr.Error, got %v", body, err)
		}
		if ae.Message != "Request body is not valid." || strings.Contains(ae.Message, "json:") {
			t.Fatalf("%s: unexpected message %q", body, ae.Message)
		}
	}
}
