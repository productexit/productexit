package dnsverify

import (
	"net/url"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Method is a way to prove control of a domain. Every method publishes the
// same token.
type Method string

// The supported methods.
const (
	MethodDNS  Method = "dns"  // a TXT record at RecordHost
	MethodMeta Method = "meta" // a <meta> tag on the site's home page
)

// MetaName is the name attribute of the verification tag.
const MetaName = "productexit-verify"

// MetaTag is the exact tag a seller adds to their home page.
func MetaTag(token string) string {
	return `<meta name="` + MetaName + `" content="` + token + `">`
}

// HomePage is the page the meta tag is looked for on. It is always https, so
// nobody between us and the site can add the tag.
func HomePage(domain string) *url.URL {
	return &url.URL{Scheme: "https", Host: domain, Path: "/"}
}

// SameSite reports whether a page (after redirects) is still domain's own
// site: https, the standard port, and the same host give or take "www.".
// A redirect elsewhere proves control of the other site, not of domain.
func SameSite(page *url.URL, domain string) bool {
	if page == nil || page.Scheme != "https" || (page.Port() != "" && page.Port() != "443") {
		return false
	}
	host, err := NormalizeDomain(page.Hostname())
	if err != nil {
		return false
	}
	return strings.TrimPrefix(host, "www.") == strings.TrimPrefix(domain, "www.")
}

// MatchMeta reports whether doc's <head> holds the verification tag for token.
// The page is parsed as a browser would, and only direct children of <head>
// count: a tag in the body could have been posted by a visitor (a comment, a
// forum post), and one in a comment, script, template or noscript isn't a tag.
func MatchMeta(doc, token string) bool {
	root, err := html.Parse(strings.NewReader(doc))
	if err != nil {
		return false
	}
	head := child(child(root, atom.Html), atom.Head)
	if head == nil {
		return false
	}
	for n := head.FirstChild; n != nil; n = n.NextSibling {
		if n.Type != html.ElementNode || n.DataAtom != atom.Meta {
			continue
		}
		var name, content string
		for _, a := range n.Attr {
			switch a.Key {
			case "name":
				name = a.Val
			case "content":
				content = a.Val
			}
		}
		if strings.EqualFold(strings.TrimSpace(name), MetaName) && strings.TrimSpace(content) == token {
			return true
		}
	}
	return false
}

func child(n *html.Node, tag atom.Atom) *html.Node {
	if n == nil {
		return nil
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode && c.DataAtom == tag {
			return c
		}
	}
	return nil
}
