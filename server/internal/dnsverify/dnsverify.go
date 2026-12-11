// Package dnsverify builds and checks what a seller publishes to prove they
// control a domain: a DNS TXT record, or a meta tag on its home page.
package dnsverify

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"golang.org/x/net/idna"
)

const (
	// HostLabel is the DNS label placed in front of the domain.
	HostLabel = "_productexit"
	// ValuePrefix is the start of the TXT value. The rest is the token.
	ValuePrefix = "productexit-verify="
	// RecordType is the DNS record type the seller adds.
	RecordType = "TXT"
	// ChallengeTTL is how long a token stays valid.
	ChallengeTTL = 7 * 24 * time.Hour
	// TokenBytes is the entropy in a token. Hex-encoded, it is 32 characters,
	// which matches the domain_challenges.token check.
	TokenBytes = 16
)

// ErrBadDomain means the input is not a domain Product Exit will check.
var ErrBadDomain = errors.New("dnsverify: bad domain")

// NewToken returns a random hex token.
func NewToken() (string, error) {
	b := make([]byte, TokenBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// RecordHost is the name the TXT record is published at.
func RecordHost(domain string) string { return HostLabel + "." + domain }

// RecordValue is the exact TXT value for token.
func RecordValue(token string) string { return ValuePrefix + token }

// Match reports whether any TXT record is exactly the expected value.
func Match(records []string, token string) bool {
	want := RecordValue(token)
	for _, r := range records {
		if strings.Trim(strings.TrimSpace(r), `"`) == want {
			return true
		}
	}
	return false
}

// NormalizeDomain accepts a domain or an http(s) URL and returns a lowercase
// ASCII hostname. IP addresses, single-label names, and local names are refused.
func NormalizeDomain(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > 300 {
		return "", ErrBadDomain
	}
	if strings.Contains(raw, "://") || strings.ContainsAny(raw, "/?#") {
		if !strings.Contains(raw, "://") {
			raw = "https://" + raw
		}
		u, err := url.Parse(raw)
		if err != nil || u.User != nil || u.Hostname() == "" {
			return "", ErrBadDomain
		}
		if !strings.EqualFold(u.Scheme, "http") && !strings.EqualFold(u.Scheme, "https") {
			return "", ErrBadDomain
		}
		raw = u.Hostname()
	}
	raw = strings.TrimSuffix(strings.ToLower(raw), ".")
	if raw == "" || strings.ContainsAny(raw, ": \t") {
		return "", ErrBadDomain
	}
	ascii, err := idna.Lookup.ToASCII(raw)
	if err != nil {
		return "", ErrBadDomain
	}
	ascii = strings.ToLower(strings.TrimSuffix(ascii, "."))
	if !validHostname(ascii) || len(RecordHost(ascii)) > 253 {
		return "", ErrBadDomain
	}
	return ascii, nil
}

func validHostname(host string) bool {
	if _, err := netip.ParseAddr(host); err == nil {
		return false
	}
	if !strings.Contains(host, ".") || blocked(host) {
		return false
	}
	for _, label := range strings.Split(host, ".") {
		if !validLabel(label) {
			return false
		}
	}
	return true
}

func validLabel(label string) bool {
	if label == "" || len(label) > 63 {
		return false
	}
	if label[0] == '-' || label[len(label)-1] == '-' {
		return false
	}
	for _, c := range label {
		switch {
		case c >= 'a' && c <= 'z', c >= '0' && c <= '9', c == '-':
		default:
			return false
		}
	}
	return true
}

func blocked(host string) bool {
	if host == "localhost" {
		return true
	}
	for _, suf := range []string{".local", ".localhost", ".internal", ".intranet", ".home", ".lan", ".localdomain", ".arpa"} {
		if strings.HasSuffix(host, suf) {
			return true
		}
	}
	return false
}
