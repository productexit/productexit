package stripeconnect

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/productexit/productexit/server/internal/revenue"
)

const testKey = "rk_live_abc123"

// keyServer answers every list with an empty page, except paths in status.
func keyServer(t *testing.T, status map[string]int, account string) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/v1")
		if r.Header.Get("Authorization") != "Bearer "+testKey {
			t.Errorf("%s used %q", path, r.Header.Get("Authorization"))
		}
		if s := status[path]; s != 0 {
			w.WriteHeader(s)
		}
		if path == "/account" {
			_, _ = w.Write([]byte(account))
			return
		}
		_, _ = w.Write([]byte(`{"data":[],"has_more":false}`))
	}))
	t.Cleanup(srv.Close)
	return newTestClient(srv)
}

func TestValidateKeyReference(t *testing.T) {
	ctx := context.Background()
	for name, c := range map[string]struct {
		status  int
		account string
		want    string
	}{
		"readable account": {0, `{"id":"acct_1Abc"}`, "acct_1Abc"},
		"named in refusal": {403, `{"error":{"message":"No permission on account 'acct_1Xyz'."}}`, "acct_1Xyz"},
	} {
		ref, err := keyServer(t, map[string]int{"/account": c.status}, c.account).ValidateKey(ctx, testKey)
		if err != nil || ref != c.want {
			t.Errorf("%s: ref = %q err = %v, want %q", name, ref, err, c.want)
		}
	}
	ref, err := keyServer(t, map[string]int{"/account": 403}, `{"error":{"message":"No."}}`).ValidateKey(ctx, testKey)
	if err != nil || !strings.HasPrefix(ref, "key_") || strings.Contains(ref, "abc123") {
		t.Errorf("fallback ref = %q err = %v", ref, err)
	}
	if _, err := keyServer(t, map[string]int{"/account": 500}, `{}`).ValidateKey(ctx, testKey); err == nil {
		t.Error("an outage fell back to a fingerprint")
	}
}

func TestValidateKeyNamesTheMissingPermission(t *testing.T) {
	for path, want := range map[string]string{
		"/subscriptions": "Subscriptions", "/invoices": "Invoices", "/charges": "Charges and Refunds", "/refunds": "Charges and Refunds",
	} {
		_, err := keyServer(t, map[string]int{path: 403}, `{}`).ValidateKey(context.Background(), testKey)
		var missing *MissingPermissionError
		if !errors.As(err, &missing) || missing.Permission != want {
			t.Errorf("%s: err = %v, want missing %q", path, err, want)
		}
	}
	_, err := keyServer(t, map[string]int{"/subscriptions": 401}, `{}`).ValidateKey(context.Background(), testKey)
	if !errors.Is(err, revenue.ErrInvalidKey) {
		t.Errorf("401: err = %v", err)
	}
}

func TestValidateKeyNeverSendsAWrongKindOfKey(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("key was sent") }))
	defer srv.Close()
	for key, want := range map[string]error{
		"sk_live_x": ErrFullAccessKey, "rk_test_x": ErrTestKey, "sk_test_x": ErrTestKey, "pk_live_x": revenue.ErrInvalidKey, "x": revenue.ErrInvalidKey,
	} {
		if _, err := newTestClient(srv).ValidateKey(context.Background(), key); !errors.Is(err, want) {
			t.Errorf("%s: err = %v, want %v", key, err, want)
		}
	}
}

// Taking a permission off the key ends the link, like deleting the key.
func TestForbiddenListIsRevoked(t *testing.T) {
	c := keyServer(t, map[string]int{"/invoices": 403}, `{}`)
	_, err := NewConnector(c, testKey, "USD", nil).Fetch(context.Background(), time.Now().AddDate(0, -1, 0))
	if !errors.Is(err, ErrRevoked) {
		t.Fatalf("err = %v, want ErrRevoked", err)
	}
}
