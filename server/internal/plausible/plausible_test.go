package plausible

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestMonthlyFillsGapsAndParses(t *testing.T) {
	var got query
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v2/query" || r.Method != http.MethodPost || r.Header.Get("Authorization") != "Bearer k1" {
			http.Error(w, "bad", http.StatusBadRequest)
			return
		}
		_ = json.NewDecoder(r.Body).Decode(&got)
		_, _ = w.Write([]byte(`{"results":[{"metrics":[120,300],"dimensions":["2026-10-01"]},{"metrics":[50,90],"dimensions":["2026-12-01"]}]}`))
	}))
	defer srv.Close()
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	months, err := New(srv.URL).Monthly(context.Background(), "k1", "example.com", time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC), now)
	if err != nil {
		t.Fatal(err)
	}
	if got.SiteID != "example.com" || len(got.Dimensions) != 1 || got.Dimensions[0] != "time:month" {
		t.Fatalf("query = %+v", got)
	}
	if len(months) != 4 || months[0].Visitors != 0 || months[1].Visitors != 120 || months[1].Pageviews != 300 || months[3].Pageviews != 90 {
		t.Fatalf("months = %+v", months)
	}
}

func TestErrorsAndRedaction(t *testing.T) {
	status := http.StatusUnauthorized
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"error":"nope"}`))
	}))
	defer srv.Close()
	c := New(srv.URL)
	if err := c.Validate(context.Background(), "k", "example.com"); !errors.Is(err, ErrRevoked) || !errors.Is(err, ErrInvalidKey) {
		t.Fatalf("401: %v", err)
	}
	status = http.StatusBadRequest
	if err := c.Validate(context.Background(), "k", "example.com"); !errors.Is(err, ErrInvalidKey) || errors.Is(err, ErrRevoked) {
		t.Fatalf("400: %v", err)
	}
	status = http.StatusInternalServerError
	if err := c.Validate(context.Background(), "k", "example.com"); err == nil || errors.Is(err, ErrInvalidKey) {
		t.Fatalf("500: %v", err)
	}
	err := New("http://127.0.0.1:1").Validate(context.Background(), "secret-key-value", "example.com")
	if err == nil || strings.Contains(err.Error(), "secret-key-value") {
		t.Fatalf("unredacted: %v", err)
	}
}

func TestSiteMatching(t *testing.T) {
	if NormalizeSite("https://www.Example.com/path") != "example.com" || NormalizeSite("not a host") != "" || NormalizeSite("localhost") != "" {
		t.Fatal("normalize")
	}
	cases := []struct {
		site, domain string
		ok           bool
	}{
		{"example.com", "example.com", true},
		{"app.example.com", "example.com", true},
		{"www.example.com", "example.com", true},
		{"badexample.com", "example.com", false},
		{"example.com", "app.example.com", false},
		{"other.com", "example.com", false},
		{"", "example.com", false},
	}
	for _, c := range cases {
		if SiteMatchesDomain(c.site, c.domain) != c.ok {
			t.Errorf("%q vs %q", c.site, c.domain)
		}
	}
}
