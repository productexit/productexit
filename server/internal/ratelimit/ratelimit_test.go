package ratelimit

import (
	"net/http/httptest"
	"testing"
)

func TestClientIP(t *testing.T) {
	proxies, err := ParseProxies("10.0.0.0/8, 192.168.1.1")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name, remote, xff, want string
	}{
		{"direct, header ignored", "203.0.113.9:5000", "1.2.3.4", "203.0.113.9"},
		{"trusted proxy, one hop", "10.0.0.2:80", "198.51.100.7", "198.51.100.7"},
		{"spoofed left entry ignored", "10.0.0.2:80", "6.6.6.6, 198.51.100.7", "198.51.100.7"},
		{"chain of proxies", "10.0.0.2:80", "198.51.100.7, 10.0.0.9", "198.51.100.7"},
		{"trusted but no header", "192.168.1.1:80", "", "192.168.1.1"},
		{"garbage header", "10.0.0.2:80", "not-an-ip", "10.0.0.2"},
	}
	for _, c := range cases {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = c.remote
		if c.xff != "" {
			r.Header.Set("X-Forwarded-For", c.xff)
		}
		if got := ClientIP(r, proxies); got != c.want {
			t.Errorf("%s: got %s, want %s", c.name, got, c.want)
		}
	}
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "10.0.0.2:80"
	r.Header.Set("X-Forwarded-For", "1.2.3.4")
	if got := ClientIP(r, nil); got != "10.0.0.2" {
		t.Errorf("no trusted proxies: got %s", got)
	}
	if _, err := ParseProxies("nonsense"); err == nil {
		t.Error("expected parse error")
	}
}

func TestResolveClientIP(t *testing.T) {
	const secret = "Qw7eR2tY9uI4oP1aS6dF3gH8jK5lZ0xC"
	proxies, err := ParseProxies("10.0.0.0/8")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name, configured, remote, xff, want string
		sent, ips                           []string
	}{
		{name: "right secret", configured: secret, remote: "172.16.0.9:80",
			sent: []string{secret}, ips: []string{"198.51.100.7"}, want: "198.51.100.7"},
		{name: "mapped address", configured: secret, remote: "172.16.0.9:80",
			sent: []string{secret}, ips: []string{"::ffff:198.51.100.7"}, want: "198.51.100.7"},
		{name: "IPv6", configured: secret, remote: "172.16.0.9:80",
			sent: []string{secret}, ips: []string{" 2001:db8::1 "}, want: "2001:db8::1"},
		{name: "no secret sent", configured: secret, remote: "172.16.0.9:80",
			ips: []string{"6.6.6.6"}, xff: "6.6.6.6", want: "172.16.0.9"},
		{name: "wrong secret", configured: secret, remote: "172.16.0.9:80",
			sent: []string{secret + "x"}, ips: []string{"6.6.6.6"}, want: "172.16.0.9"},
		{name: "repeated secret", configured: secret, remote: "172.16.0.9:80",
			sent: []string{"guess", secret}, ips: []string{"6.6.6.6"}, want: "172.16.0.9"},
		{name: "repeated address", configured: secret, remote: "172.16.0.9:80",
			sent: []string{secret}, ips: []string{"6.6.6.6", "198.51.100.7"}, want: "172.16.0.9"},
		{name: "address list", configured: secret, remote: "172.16.0.9:80",
			sent: []string{secret}, ips: []string{"6.6.6.6, 198.51.100.7"}, want: "172.16.0.9"},
		{name: "zoned address", configured: secret, remote: "172.16.0.9:80",
			sent: []string{secret}, ips: []string{"fe80::1%eth0"}, want: "172.16.0.9"},
		{name: "no address", configured: secret, remote: "172.16.0.9:80",
			sent: []string{secret}, want: "172.16.0.9"},
		{name: "turned off, empty header", remote: "172.16.0.9:80",
			sent: []string{""}, ips: []string{"6.6.6.6"}, want: "172.16.0.9"},
		{name: "wrong secret falls back to trusted proxies", configured: secret, remote: "10.0.0.2:80",
			sent: []string{"nope"}, ips: []string{"6.6.6.6"}, xff: "198.51.100.7", want: "198.51.100.7"},
	}
	for _, c := range cases {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = c.remote
		for _, v := range c.sent {
			r.Header.Add(ProxySecretHeader, v)
		}
		for _, v := range c.ips {
			r.Header.Add(ProxyClientIPHeader, v)
		}
		if c.xff != "" {
			r.Header.Set("X-Forwarded-For", c.xff)
		}
		if got := ResolveClientIP(r, proxies, c.configured); got != c.want {
			t.Errorf("%s: got %s, want %s", c.name, got, c.want)
		}
	}
}

func TestAuthTokenRoutesHaveDefaults(t *testing.T) {
	for _, name := range []string{"reset_confirm_ip", "verify_email_ip", "logout_ip"} {
		r, ok := Defaults[name]
		if !ok || r.Limit <= 0 || r.Window <= 0 {
			t.Errorf("rule %q missing or empty", name)
		}
	}
}
