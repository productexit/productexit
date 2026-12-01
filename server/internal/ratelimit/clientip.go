package ratelimit

import (
	"crypto/sha256"
	"crypto/subtle"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// ParseProxies parses a comma-separated list of IPs and CIDRs.
func ParseProxies(list string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, part := range strings.Split(list, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if p, err := netip.ParsePrefix(part); err == nil {
			out = append(out, p)
			continue
		}
		a, err := netip.ParseAddr(part)
		if err != nil {
			return nil, fmt.Errorf("TRUSTED_PROXIES: %q is not an IP or CIDR", part)
		}
		out = append(out, netip.PrefixFrom(a, a.BitLen()))
	}
	return out, nil
}

func trusted(a netip.Addr, proxies []netip.Prefix) bool {
	for _, p := range proxies {
		if p.Contains(a.Unmap()) {
			return true
		}
	}
	return false
}

// ClientIP returns the caller's address. X-Forwarded-For is read only when the
// request arrives from a trusted proxy, and then from the right: the first
// entry that is not itself a trusted proxy is the client. Everything left of
// it is attacker-controlled.
func ClientIP(r *http.Request, proxies []netip.Prefix) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	peer, err := netip.ParseAddr(host)
	if err != nil {
		return host
	}
	if len(proxies) == 0 || !trusted(peer, proxies) {
		return peer.Unmap().String()
	}
	hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(hops) - 1; i >= 0; i-- {
		a, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
		if err != nil {
			break
		}
		if !trusted(a, proxies) {
			return a.Unmap().String()
		}
	}
	return peer.Unmap().String()
}

// Headers a proxy uses to pass the client address when it proves itself with a
// shared secret (PROXY_SHARED_SECRET) rather than by its own address.
const (
	ProxySecretHeader   = "X-Proxy-Secret"
	ProxyClientIPHeader = "X-Proxy-Client-Ip"
)

// ResolveClientIP returns the caller's address. A request that carries the
// proxy secret takes the address from ProxyClientIPHeader, for proxies whose
// own address isn't known in advance (the Cloudflare Worker in front of the API
// container). Anything else, including a wrong secret or an unusable address,
// falls back to ClientIP, so the headers alone never change the result.
func ResolveClientIP(r *http.Request, proxies []netip.Prefix, secret string) string {
	if secret != "" && sameSecret(r.Header.Values(ProxySecretHeader), secret) {
		if v := r.Header.Values(ProxyClientIPHeader); len(v) == 1 {
			if a, err := netip.ParseAddr(strings.TrimSpace(v[0])); err == nil && a.Zone() == "" {
				return a.Unmap().String()
			}
		}
	}
	return ClientIP(r, proxies)
}

// sameSecret compares in constant time, and refuses a repeated header.
func sameSecret(got []string, want string) bool {
	if len(got) != 1 {
		return false
	}
	a, b := sha256.Sum256([]byte(got[0])), sha256.Sum256([]byte(want))
	return subtle.ConstantTimeCompare(a[:], b[:]) == 1
}
