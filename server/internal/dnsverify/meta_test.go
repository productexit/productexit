package dnsverify

import (
	"net/url"
	"testing"
)

func TestMatchMeta(t *testing.T) {
	const token = "0123456789abcdef0123456789abcdef"
	tag := MetaTag(token)
	match := map[string]string{
		"head":              "<!doctype html><html><head><title>x</title>" + tag + "</head><body></body></html>",
		"no head element":   "<!doctype html>" + tag + "<p>hi",
		"self-closed, case": `<html><head><META CONTENT=" ` + token + ` " NAME='ProductExit-Verify' /></head></html>`,
		"second tag":        "<head>" + MetaTag("other") + tag + "</head>",
	}
	for name, doc := range match {
		if !MatchMeta(doc, token) {
			t.Errorf("%s: no match", name)
		}
	}
	noMatch := map[string]string{
		"empty":         "",
		"body":          "<html><head></head><body><div>" + tag + "</div></body></html>",
		"start of body": "<html><head></head><body>" + tag + "</body></html>",
		"after text":    "hello " + tag,
		"comment":       "<head><!-- " + tag + " --></head>",
		"script":        "<head><script>'" + tag + "'</script></head>",
		"noscript":      "<head><noscript>" + tag + "</noscript></head>",
		"template":      "<head><template>" + tag + "</template></head>",
		"title":         "<head><title>" + tag + "</title></head>",
		"wrong token":   "<head>" + MetaTag(token+"0") + "</head>",
		"wrong name":    `<head><meta name="description" content="` + token + `"></head>`,
		"property":      `<head><meta property="productexit-verify" content="` + token + `"></head>`,
	}
	for name, doc := range noMatch {
		if MatchMeta(doc, token) {
			t.Errorf("%s: matched", name)
		}
	}
}

func TestSameSite(t *testing.T) {
	cases := []struct {
		page, domain string
		want         bool
	}{
		{"https://example.com/", "example.com", true},
		{"https://www.example.com/en", "example.com", true},
		{"https://EXAMPLE.com:443/", "www.example.com", true},
		{"https://münchen.de/", "xn--mnchen-3ya.de", true},
		{"http://example.com/", "example.com", false},
		{"https://example.com:8443/", "example.com", false},
		{"https://app.example.com/", "example.com", false},
		{"https://example.com/", "app.example.com", false},
		{"https://example.com.evil.test/", "example.com", false},
		{"https://127.0.0.1/", "example.com", false},
	}
	for _, c := range cases {
		u, err := url.Parse(c.page)
		if err != nil {
			t.Fatal(err)
		}
		if got := SameSite(u, c.domain); got != c.want {
			t.Errorf("SameSite(%s, %s) = %v", c.page, c.domain, got)
		}
	}
	if HomePage("example.com").String() != "https://example.com/" {
		t.Fatal("home page")
	}
}
