package ratelimit

import (
	"net/http/httptest"
	"testing"
)

// Topologies behind one and two trusted proxies, with forged leftmost entries.
func TestClientIPBehindProxyChains(t *testing.T) {
	cases := []struct {
		name, trusted, remote string
		xff                   []string
		want                  string
	}{
		{"one proxy", "10.0.0.5", "10.0.0.5:443", []string{"198.51.100.7"}, "198.51.100.7"},
		{"one proxy, forged leftmost", "10.0.0.5", "10.0.0.5:443", []string{"1.1.1.1, 198.51.100.7"}, "198.51.100.7"},
		{"two proxies", "10.0.0.5, 10.0.1.5", "10.0.1.5:443", []string{"198.51.100.7, 10.0.0.5"}, "198.51.100.7"},
		{"two proxies, forged leftmost", "10.0.0.5, 10.0.1.5", "10.0.1.5:443", []string{"1.1.1.1, 198.51.100.7, 10.0.0.5"}, "198.51.100.7"},
		{"forged entry in a second header line", "10.0.0.5", "10.0.0.5:443", []string{"1.1.1.1", "198.51.100.7"}, "198.51.100.7"},
		{"untrusted peer ignores header", "10.0.0.5", "203.0.113.9:443", []string{"1.1.1.1, 10.0.0.5"}, "203.0.113.9"},
		{"untrusted peer, IPv6", "10.0.0.5", "[2001:db8::9]:443", []string{"1.1.1.1"}, "2001:db8::9"},
	}
	for _, c := range cases {
		proxies, err := ParseProxies(c.trusted)
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = c.remote
		for _, v := range c.xff {
			r.Header.Add("X-Forwarded-For", v)
		}
		if got := ClientIP(r, proxies); got != c.want {
			t.Errorf("%s: got %s, want %s", c.name, got, c.want)
		}
	}
}

// An untrusted peer cannot steer the result with any forwarding header,
// including the proxy-secret headers when no secret is configured.
func TestUntrustedPeerIgnoresAllForwardingHeaders(t *testing.T) {
	proxies, _ := ParseProxies("10.0.0.0/8")
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "203.0.113.9:1234"
	r.Header.Set("X-Forwarded-For", "6.6.6.6")
	r.Header.Set("X-Real-IP", "6.6.6.6")
	r.Header.Set("Forwarded", "for=6.6.6.6")
	r.Header.Set(ProxyClientIPHeader, "6.6.6.6")
	r.Header.Set(ProxySecretHeader, "")
	for _, secret := range []string{"", "Qw7eR2tY9uI4oP1aS6dF3gH8jK5lZ0xC"} {
		if got := ResolveClientIP(r, proxies, secret); got != "203.0.113.9" {
			t.Errorf("secret %q: got %s", secret, got)
		}
	}
}
