package dnsverify

import "testing"

func TestNormalizeDomain(t *testing.T) {
	ok := map[string]string{
		"Example.COM":                 "example.com",
		"example.com.":                "example.com",
		"https://Example.com/pricing": "example.com",
		"http://www.example.com":      "www.example.com",
		"example.com/path":            "example.com",
		"münchen.de":                  "xn--mnchen-3ya.de",
	}
	for in, want := range ok {
		got, err := NormalizeDomain(in)
		if err != nil || got != want {
			t.Errorf("NormalizeDomain(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	bad := []string{"", "localhost", "example", "127.0.0.1", "app.local", "printer.internal", "not a domain", "https://user:pass@example.com", "ftp://example.com"}
	for _, in := range bad {
		if _, err := NormalizeDomain(in); err == nil {
			t.Errorf("NormalizeDomain(%q) accepted", in)
		}
	}
}

func TestMatch(t *testing.T) {
	token := "0123456789abcdef0123456789abcdef"
	want := RecordValue(token)
	if !Match([]string{"v=spf1", " " + want + " "}, token) {
		t.Fatal("expected a match")
	}
	if Match([]string{want + "-extra", ValuePrefix + "other"}, token) {
		t.Fatal("partial values must not match")
	}
	if RecordHost("example.com") != "_productexit.example.com" {
		t.Fatalf("host = %s", RecordHost("example.com"))
	}
}
