// Package siteinfo reads a public web page and pulls out what it says about
// the product behind it: name, tagline, description, and the technology it
// visibly runs on. It is used to pre-fill a new Studio listing from a URL.
//
// The fetcher dials only public addresses on ports 80 and 443. It checks the
// IP actually connected to (after DNS), so a hostname that resolves to a
// private or loopback address, or a redirect to one, is refused.
package siteinfo

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"syscall"
	"time"

	"golang.org/x/net/html/charset"
)

const (
	maxBodyBytes = 1 << 20 // 1 MiB of HTML is plenty for the <head> and a landing page
	maxRedirects = 5
	userAgent    = "Mozilla/5.0 (compatible; Product ExitBot/1.0; listing autofill)"
)

// ErrBlocked means the URL points somewhere the fetcher will not go.
var ErrBlocked = errors.New("siteinfo: address not allowed")

// ErrNotHTML means the URL answered, but not with a web page.
var ErrNotHTML = errors.New("siteinfo: response is not HTML")

// Fetcher downloads pages for Read.
type Fetcher struct {
	client *http.Client
}

// Options tune a Fetcher. The zero value is the safe production setup.
type Options struct {
	// AllowPrivate permits loopback/private addresses and any port. Tests only.
	AllowPrivate bool
	Timeout      time.Duration
}

// New builds a Fetcher.
func New(opts Options) *Fetcher {
	if opts.Timeout == 0 {
		opts.Timeout = 8 * time.Second
	}
	dialer := &net.Dialer{Timeout: 4 * time.Second}
	if !opts.AllowPrivate {
		dialer.Control = func(_, address string, _ syscall.RawConn) error {
			ap, err := netip.ParseAddrPort(address)
			if err != nil {
				return ErrBlocked
			}
			if !publicAddr(ap.Addr()) || (ap.Port() != 80 && ap.Port() != 443) {
				return ErrBlocked
			}
			return nil
		}
	}
	transport := &http.Transport{
		Proxy:                 nil, // never route through an env-configured proxy
		DialContext:           dialer.DialContext,
		TLSHandshakeTimeout:   4 * time.Second,
		ResponseHeaderTimeout: 6 * time.Second,
		MaxIdleConns:          10,
		IdleConnTimeout:       30 * time.Second,
	}
	return &Fetcher{client: &http.Client{
		Transport: transport,
		Timeout:   opts.Timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= maxRedirects {
				return errors.New("siteinfo: too many redirects")
			}
			if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
				return ErrBlocked
			}
			return nil
		},
	}}
}

// blockedPrefixes are non-public ranges netip's helpers don't already cover.
var blockedPrefixes = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"), // carrier-grade NAT
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("64:ff9b::/96"), // NAT64 can reach IPv4 internals
	netip.MustParsePrefix("2001:db8::/32"),
}

func publicAddr(a netip.Addr) bool {
	a = a.Unmap()
	if !a.IsValid() || a.IsLoopback() || a.IsPrivate() || a.IsUnspecified() || a.IsLinkLocalUnicast() ||
		a.IsLinkLocalMulticast() || a.IsInterfaceLocalMulticast() || a.IsMulticast() {
		return false
	}
	for _, p := range blockedPrefixes {
		if p.Contains(a) {
			return false
		}
	}
	return true
}

// NormalizeURL accepts what a person types ("acme.io", "https://acme.io/")
// and returns an absolute http(s) URL, or an error.
func NormalizeURL(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > 200 {
		return nil, errors.New("invalid url")
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil {
		return nil, errors.New("invalid url")
	}
	host := u.Hostname()
	if _, err := netip.ParseAddr(host); err != nil && !strings.Contains(host, ".") {
		return nil, errors.New("invalid url") // "localhost", "intranet"
	}
	u.Fragment = ""
	return u, nil
}

// Page is a fetched web page.
type Page struct {
	URL    *url.URL // after redirects
	Header http.Header
	HTML   string
}

// Fetch downloads u and returns its HTML, decoded to UTF-8.
func (f *Fetcher) Fetch(ctx context.Context, u *url.URL) (Page, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return Page{}, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml;q=0.9,*/*;q=0.1")
	req.Header.Set("Accept-Language", "en")

	resp, err := f.client.Do(req)
	if err != nil {
		if errors.Is(err, ErrBlocked) {
			return Page{}, ErrBlocked
		}
		return Page{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 400 {
		return Page{}, fmt.Errorf("siteinfo: %s answered %d", u.Host, resp.StatusCode)
	}
	ct := resp.Header.Get("Content-Type")
	if mt, _, err := mime.ParseMediaType(ct); ct != "" && (err != nil || (mt != "text/html" && mt != "application/xhtml+xml")) {
		return Page{}, ErrNotHTML
	}
	body, err := charset.NewReader(io.LimitReader(resp.Body, maxBodyBytes), ct)
	if err != nil {
		return Page{}, err
	}
	b, err := io.ReadAll(body)
	if err != nil {
		return Page{}, err
	}
	return Page{URL: resp.Request.URL, Header: resp.Header, HTML: string(b)}, nil
}
