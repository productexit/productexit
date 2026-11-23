package siteinfo

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"testing"
)

const landing = `<!doctype html><html><head>
<title>Snapcron — Cron monitoring for developers</title>
<meta name="description" content="Get alerted the moment a scheduled job fails. Works with any cron, CI or webhook.">
<meta property="og:site_name" content="Snapcron">
<script id="__NEXT_DATA__" type="application/json">{}</script>
<script src="https://js.stripe.com/v3"></script>
<script defer data-domain="snapcron.io" src="https://plausible.io/js/script.js"></script>
</head><body><h1>Never miss a failed job</h1><p>Plans from $9/mo.</p></body></html>`

func TestExtract(t *testing.T) {
	u, _ := url.Parse("https://snapcron.io/")
	hdr := http.Header{"X-Vercel-Id": {"iad1::abc"}}
	info := Extract(Page{URL: u, Header: hdr, HTML: landing})

	if info.Name != "Snapcron" {
		t.Errorf("Name = %q", info.Name)
	}
	if info.Tagline != "Cron monitoring for developers" {
		t.Errorf("Tagline = %q", info.Tagline)
	}
	if !strings.HasPrefix(info.Description, "Get alerted the moment") {
		t.Errorf("Description = %q", info.Description)
	}
	if info.Category != "developer_tools" {
		t.Errorf("Category = %q", info.Category)
	}
	if info.BillingModel != "subscription" {
		t.Errorf("BillingModel = %q", info.BillingModel)
	}
	want := []string{"Next.js", "React", "Vercel", "Stripe", "Plausible"}
	if !slices.Equal(info.TechStack, want) {
		t.Errorf("TechStack = %v, want %v", info.TechStack, want)
	}
}

func TestExtractFallsBackToHostAndDescription(t *testing.T) {
	u, _ := url.Parse("https://www.tablebook.app/")
	info := Extract(Page{URL: u, Header: http.Header{}, HTML: `<html><head>
		<meta name="description" content="Reservations for independent restaurants. Pay per seat."></head></html>`})
	if info.Name != "Tablebook" || info.Tagline != "Reservations for independent restaurants." {
		t.Errorf("got name %q tagline %q", info.Name, info.Tagline)
	}
	if info.Category != "hospitality" || info.BillingModel != "seat_based" {
		t.Errorf("got category %q billing %q", info.Category, info.BillingModel)
	}
}

func TestClip(t *testing.T) {
	got := clip(strings.Repeat("word ", 50), 40)
	if len([]rune(got)) > 40 || !strings.HasSuffix(got, "…") {
		t.Errorf("clip = %q", got)
	}
}

func TestNormalizeURL(t *testing.T) {
	for in, want := range map[string]string{
		"snapcron.io":              "https://snapcron.io",
		" https://snapcron.io/x#y": "https://snapcron.io/x",
		"http://1.2.3.4":           "http://1.2.3.4",
	} {
		u, err := NormalizeURL(in)
		if err != nil || u.String() != want {
			t.Errorf("NormalizeURL(%q) = %v, %v; want %q", in, u, err, want)
		}
	}
	for _, in := range []string{"", "localhost", "ftp://x.io", "javascript:alert(1)", "https://user:pw@x.io"} {
		if _, err := NormalizeURL(in); err == nil {
			t.Errorf("NormalizeURL(%q) accepted", in)
		}
	}
}

func TestPublicAddr(t *testing.T) {
	for addr, want := range map[string]bool{
		"8.8.8.8": true, "2606:4700::1111": true,
		"127.0.0.1": false, "10.1.2.3": false, "192.168.1.1": false, "169.254.169.254": false,
		"100.64.0.1": false, "0.0.0.0": false, "::1": false, "fd00::1": false, "::ffff:127.0.0.1": false,
	} {
		if got := publicAddr(netip.MustParseAddr(addr)); got != want {
			t.Errorf("publicAddr(%s) = %v", addr, got)
		}
	}
}

func TestFetchRefusesPrivateAddresses(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("<title>internal</title>"))
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)

	if _, err := New(Options{}).Fetch(context.Background(), u); !errors.Is(err, ErrBlocked) {
		t.Fatalf("safe fetcher reached %s: err = %v", srv.URL, err)
	}
	page, err := New(Options{AllowPrivate: true}).Fetch(context.Background(), u)
	if err != nil || !strings.Contains(page.HTML, "internal") {
		t.Fatalf("test fetcher: %v", err)
	}
}

func TestFetchRefusesRedirectToPrivate(t *testing.T) {
	outer := httptest.NewServer(http.RedirectHandler("file:///etc/passwd", http.StatusFound))
	defer outer.Close()
	u, _ := url.Parse(outer.URL)
	if _, err := New(Options{AllowPrivate: true}).Fetch(context.Background(), u); !errors.Is(err, ErrBlocked) {
		t.Fatalf("followed a non-http redirect: %v", err)
	}
}

func TestFetchRejectsNonHTML(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/pdf")
		_, _ = w.Write([]byte("%PDF"))
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	if _, err := New(Options{AllowPrivate: true}).Fetch(context.Background(), u); !errors.Is(err, ErrNotHTML) {
		t.Fatalf("err = %v", err)
	}
}
