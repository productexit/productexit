package httpserver

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestParseCSPReportsLegacyScrubsQueries(t *testing.T) {
	body := []byte(`{"csp-report":{"effective-directive":"script-src-elem","blocked-url":"https://evil.example/x.js?token=secret","document-uri":"https://productexit.example/reset-password?token=abc#frag","disposition":"report"}}`)
	got := parseCSPReports(body)
	if len(got) != 1 {
		t.Fatalf("want 1 report, got %d", len(got))
	}
	if got[0].directive != "script-src-elem" || got[0].blocked != "https://evil.example/x.js" || got[0].document != "https://productexit.example/reset-password" {
		t.Fatalf("unexpected report: %+v", got[0])
	}
}

func TestParseCSPReportsReportingAPI(t *testing.T) {
	body := []byte(`[{"type":"csp-violation","url":"https://productexit.example/listings/x?a=1","body":{"effectiveDirective":"img-src","blockedURL":"data:image/png","disposition":"report"}},{"type":"deprecation","body":{}}]`)
	got := parseCSPReports(body)
	if len(got) != 1 || got[0].directive != "img-src" || got[0].document != "https://productexit.example/listings/x" {
		t.Fatalf("unexpected reports: %+v", got)
	}
}

func TestParseCSPReportsIgnoresGarbage(t *testing.T) {
	if got := parseCSPReports([]byte("not json")); len(got) != 0 {
		t.Fatalf("want none, got %+v", got)
	}
}

func TestScrubURL(t *testing.T) {
	cases := map[string]string{
		"":                        "",
		"inline":                  "inline",
		"https://a.example/p?q=1": "https://a.example/p",
		"javascript:alert(1)":     "",
		"relative/path":           "",
	}
	for in, want := range cases {
		if got := scrubURL(in); got != want {
			t.Errorf("scrubURL(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSetImageHeaders(t *testing.T) {
	rec := httptest.NewRecorder()
	setImageHeaders(rec, "image/png", "public, max-age=60", "logo")
	h := rec.Header()
	if h.Get("X-Content-Type-Options") != "nosniff" {
		t.Error("missing nosniff")
	}
	if h.Get("Content-Disposition") != `inline; filename="logo"` {
		t.Errorf("disposition = %q", h.Get("Content-Disposition"))
	}
}

func TestNoStoreMiddleware(t *testing.T) {
	rec := httptest.NewRecorder()
	noStore(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {})).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q", got)
	}
}
