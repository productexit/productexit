// Package weblinks validates and normalizes the links a seller adds to a listing.
package weblinks

import (
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/productexit/productexit/server/internal/models"
)

// Platforms lists the supported social platforms in display order, with the
// hosts (and their subdomains) each one's links must point at.
var Platforms = []struct {
	Key   string
	Label string
	Hosts []string
}{
	{"github", "GitHub", []string{"github.com"}},
	{"x", "X", []string{"x.com", "twitter.com"}},
	{"instagram", "Instagram", []string{"instagram.com"}},
	{"facebook", "Facebook", []string{"facebook.com", "fb.com", "fb.me"}},
	{"tiktok", "TikTok", []string{"tiktok.com"}},
	{"youtube", "YouTube", []string{"youtube.com", "youtu.be"}},
}

// Normalize turns pasted text into an absolute http(s) URL. A missing scheme
// is assumed to be https. Anything else (javascript:, data:, credentials in
// the URL, no host) is rejected.
func Normalize(raw string) (*url.URL, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > models.MaxLinkURLLength || strings.ContainsAny(raw, " \t\r\n") {
		return nil, false
	}
	if !strings.Contains(raw, "://") {
		if i := strings.Index(raw, ":"); i >= 0 && !isPort(raw[i+1:]) {
			return nil, false // javascript:, mailto:, data: …
		}
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil {
		return nil, false
	}
	host := strings.ToLower(u.Hostname())
	if host == "" || !strings.Contains(host, ".") {
		return nil, false
	}
	u.Host = strings.ToLower(u.Host)
	u.Fragment = ""
	return u, true
}

// isPort reports whether s starts like a port number ("8080/path").
func isPort(s string) bool {
	if s == "" || s[0] < '0' || s[0] > '9' {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] == '/' {
			return true
		}
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func hostMatches(host string, allowed []string) bool {
	for _, a := range allowed {
		if host == a || strings.HasSuffix(host, "."+a) {
			return true
		}
	}
	return false
}

// Socials validates a platform → pasted link map. Blank entries are dropped.
// The result follows the display order of Platforms. The second return is a
// user-facing message when something is wrong.
func Socials(in map[string]string) ([]models.SocialLink, string) {
	known := map[string]bool{}
	for _, p := range Platforms {
		known[p.Key] = true
	}
	for k := range in {
		if !known[k] {
			return nil, "Unknown social platform."
		}
	}
	out := []models.SocialLink{}
	for _, p := range Platforms {
		raw := strings.TrimSpace(in[p.Key])
		if raw == "" {
			continue
		}
		u, ok := Normalize(raw)
		if !ok || !hostMatches(strings.ToLower(u.Hostname()), p.Hosts) {
			return nil, "Use a " + p.Label + " link, like https://" + p.Hosts[0] + "/yourname."
		}
		out = append(out, models.SocialLink{Platform: p.Key, URL: u.String()})
	}
	return out, ""
}

// Links validates the labeled links. Fully blank rows are dropped.
func Links(in []models.LabeledLink) ([]models.LabeledLink, string) {
	out := []models.LabeledLink{}
	for _, l := range in {
		label, raw := strings.TrimSpace(l.Label), strings.TrimSpace(l.URL)
		if label == "" && raw == "" {
			continue
		}
		if label == "" {
			return nil, "Give each link a label."
		}
		if utf8.RuneCountInString(label) > models.MaxLinkLabelRunes {
			return nil, "Link labels can be up to 40 characters."
		}
		u, ok := Normalize(raw)
		if !ok {
			return nil, "“" + label + "” needs a valid web address, like https://example.com."
		}
		out = append(out, models.LabeledLink{Label: label, URL: u.String()})
	}
	if len(out) > models.MaxCustomLinks {
		return nil, "You can add up to 10 links."
	}
	return out, ""
}
