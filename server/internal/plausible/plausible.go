// Package plausible reads a seller's site traffic from the Plausible Stats API
// (v2) with a read-only Stats API key. It never writes to the account.
package plausible

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"
)

// DefaultBase is Plausible's hosted API. Self-hosted instances set
// PLAUSIBLE_API_BASE instead.
const DefaultBase = "https://plausible.io"

var (
	// ErrRevoked means Plausible no longer accepts the key (401/403).
	ErrRevoked = errors.New("plausible key was revoked")
	// ErrInvalidKey means Plausible refused the key or the site on connect.
	ErrInvalidKey = errors.New("plausible refused the key or site")
)

// Month is one calendar month of traffic.
type Month struct {
	Period    time.Time // first day of the month, UTC
	Visitors  int64
	Pageviews int64
}

// Client talks to Plausible. Safe for concurrent use.
type Client struct {
	base string
	http *http.Client
}

// New builds a Client. An empty base is the hosted API.
func New(base string) *Client {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if base == "" {
		base = DefaultBase
	}
	return &Client{base: base, http: &http.Client{
		Timeout:       30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

type query struct {
	SiteID     string   `json:"site_id"`
	Metrics    []string `json:"metrics"`
	DateRange  any      `json:"date_range"`
	Dimensions []string `json:"dimensions,omitempty"`
}

type result struct {
	Results []struct {
		Metrics    []json.Number `json:"metrics"`
		Dimensions []string      `json:"dimensions"`
	} `json:"results"`
}

// Validate checks that the key can read site's stats.
func (c *Client) Validate(ctx context.Context, key, site string) error {
	err := c.do(ctx, key, query{SiteID: site, Metrics: []string{"visitors"}, DateRange: "day"}, nil)
	var se *statusError
	if errors.As(err, &se) && (se.code == http.StatusBadRequest || se.code == http.StatusNotFound) {
		// Plausible answers 400 for a site the key can't see.
		return fmt.Errorf("%w: %w", ErrInvalidKey, err)
	}
	return err
}

// Monthly returns visitors and pageviews per month from since (a month start)
// through the current month, oldest first. Months with no traffic are zero.
func (c *Client) Monthly(ctx context.Context, key, site string, since, now time.Time) ([]Month, error) {
	since = monthStart(since)
	now = now.UTC()
	var out result
	q := query{SiteID: site, Metrics: []string{"visitors", "pageviews"},
		DateRange:  []string{since.Format("2006-01-02"), now.Format("2006-01-02")},
		Dimensions: []string{"time:month"}}
	if err := c.do(ctx, key, q, &out); err != nil {
		return nil, err
	}
	byMonth := map[time.Time]Month{}
	for m := since; !m.After(monthStart(now)); m = m.AddDate(0, 1, 0) {
		byMonth[m] = Month{Period: m}
	}
	for _, r := range out.Results {
		if len(r.Dimensions) < 1 || len(r.Metrics) < 2 {
			continue
		}
		day := strings.TrimSpace(r.Dimensions[0])
		if len(day) > 10 {
			day = day[:10] // "2025-01-01" or a timestamp
		}
		d, err := time.Parse("2006-01-02", day)
		if err != nil {
			continue
		}
		p := monthStart(d)
		if _, ok := byMonth[p]; !ok {
			continue
		}
		v, err1 := r.Metrics[0].Int64()
		pv, err2 := r.Metrics[1].Int64()
		if err1 != nil || err2 != nil || v < 0 || pv < 0 {
			continue
		}
		byMonth[p] = Month{Period: p, Visitors: v, Pageviews: pv}
	}
	months := make([]Month, 0, len(byMonth))
	for _, m := range byMonth {
		months = append(months, m)
	}
	sort.Slice(months, func(i, j int) bool { return months[i].Period.Before(months[j].Period) })
	return months, nil
}

type statusError struct{ code int }

func (e *statusError) Error() string { return fmt.Sprintf("plausible status %d", e.code) }

func (c *Client) do(ctx context.Context, key string, q query, dst any) error {
	body, err := json.Marshal(q)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/api/v2/query", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return redact(err, key)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return redact(err, key)
	}
	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return fmt.Errorf("%w: %w: %w", ErrRevoked, ErrInvalidKey, &statusError{resp.StatusCode})
	case resp.StatusCode/100 != 2:
		return &statusError{resp.StatusCode}
	}
	if dst == nil {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	return dec.Decode(dst)
}

// redact keeps the key out of errors that echo the request.
func redact(err error, key string) error {
	return errors.New(strings.ReplaceAll(err.Error(), key, "[redacted]"))
}

func monthStart(t time.Time) time.Time {
	t = t.UTC()
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
}

// NormalizeSite turns what a seller pastes ("https://www.Example.com/") into
// Plausible's site id form ("example.com"). Empty when it isn't a host name.
func NormalizeSite(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	for _, p := range []string{"https://", "http://"} {
		s = strings.TrimPrefix(s, p)
	}
	if i := strings.IndexAny(s, "/?#"); i >= 0 {
		s = s[:i]
	}
	s = strings.TrimSuffix(strings.TrimPrefix(s, "www."), ".")
	if s == "" || len(s) > 253 || !strings.Contains(s, ".") {
		return ""
	}
	for _, r := range s {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' && r != '.' {
			return ""
		}
	}
	return s
}

// SiteMatchesDomain reports whether site is the verified domain or one of its
// subdomains. The domain check proved control of its DNS or its home page, and
// the seller also needs a Plausible key that can read the site.
func SiteMatchesDomain(site, domain string) bool {
	site, domain = NormalizeSite(site), NormalizeSite(domain)
	if site == "" || domain == "" {
		return false
	}
	return site == domain || strings.HasSuffix(site, "."+domain)
}
