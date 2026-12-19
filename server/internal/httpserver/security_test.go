package httpserver

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// The body a browser posts to report-uri (application/csp-report): some fields
// are numbers, and the blocked address is "blocked-uri".
func TestParseCSPReportsLegacyScrubsQueries(t *testing.T) {
	body := []byte(`{"csp-report":{
		"document-uri":"https://productexit.example/reset-password?token=abc#frag",
		"referrer":"https://productexit.example/login?next=/secret",
		"violated-directive":"script-src-elem",
		"effective-directive":"script-src-elem",
		"original-policy":"default-src 'self'; script-src 'self'; report-uri /api/v1/csp-report",
		"disposition":"report",
		"blocked-uri":"https://evil.example/x.js?token=secret",
		"line-number":12,
		"column-number":34,
		"source-file":"https://productexit.example/assets/index.js?v=1",
		"status-code":200,
		"script-sample":""}}`)
	want := cspViolation{directive: "script-src-elem", blocked: "https://evil.example/x.js",
		document: "https://productexit.example/reset-password", disposition: "report"}
	if got := parseCSPReports(body); len(got) != 1 || got[0] != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

// Older browsers leave out effective-directive and disposition, and send the
// whole directive with its sources.
func TestParseCSPReportsLegacyFallsBackToViolatedDirective(t *testing.T) {
	body := []byte(`{"csp-report":{"document-uri":"https://productexit.example/","violated-directive":"style-src 'self' https://cdn.example/?key=secret","blocked-uri":"inline","status-code":0,"line-number":null}}`)
	want := cspViolation{directive: "style-src", blocked: "inline", document: "https://productexit.example"}
	if got := parseCSPReports(body); len(got) != 1 || got[0] != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestParseCSPReportsReportingAPI(t *testing.T) {
	body := []byte(`[{"type":"csp-violation","url":"https://productexit.example/listings/x?a=1","age":10,"user_agent":"Mozilla/5.0","body":{"documentURL":"https://productexit.example/listings/x?a=1","effectiveDirective":"img-src","blockedURL":"data:image/png","disposition":"report","statusCode":200,"lineNumber":1,"columnNumber":2}},{"type":"deprecation","body":{}}]`)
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
