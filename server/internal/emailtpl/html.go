package emailtpl

import (
	"html"
	"regexp"
	"strings"
)

// The HTML version of an email is generated from its plain-text body, so a
// template has one wording and two renderings. Everything is escaped before any
// markup is added, and only http(s) links in the text become anchors. The
// styles are inline, there are no images or scripts, and the layout is one
// 600px column that shrinks on a phone.

var urlPattern = regexp.MustCompile(`https?://[^\s<>"']+`)

var footerLink = regexp.MustCompile(`^(.+?): (https?://\S+)$`)

const (
	fontStack  = "-apple-system,BlinkMacSystemFont,'Segoe UI',Helvetica,Arial,sans-serif"
	brandColor = "#1f3a5f"
)

// HTML renders a text email as one HTML document. body is the rendered
// template, footer the plain-text footer added by the sender (it may be empty)
// and actionURL the template's URL variable: a paragraph that is only that
// link becomes a button.
func HTML(subject, body, footer, actionURL string) string {
	var b strings.Builder
	b.WriteString(`<!DOCTYPE html><html lang="en"><head><meta charset="utf-8">` +
		`<meta name="viewport" content="width=device-width, initial-scale=1">` +
		`<title>` + html.EscapeString(subject) + `</title></head>` +
		`<body style="margin:0;padding:0;background:#f4f5f7;">` +
		`<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="background:#f4f5f7;"><tr><td align="center" style="padding:16px 8px;">` +
		`<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="max-width:600px;background:#ffffff;border-radius:8px;overflow:hidden;">` +
		`<tr><td style="background:` + brandColor + `;padding:18px 24px;font-family:` + fontStack + `;font-size:20px;font-weight:700;color:#ffffff;">Product Exit</td></tr>` +
		`<tr><td style="padding:24px;font-family:` + fontStack + `;font-size:16px;line-height:1.5;color:#1a1a1a;">`)

	buttonDone := false
	for _, para := range splitParagraphs(body) {
		trimmed := strings.TrimSpace(para)
		if !buttonDone && actionURL != "" && trimmed == actionURL && safeURL(trimmed) {
			buttonDone = true
			b.WriteString(`<p style="margin:24px 0;"><a href="` + html.EscapeString(trimmed) + `" style="display:inline-block;background:` + brandColor +
				`;color:#ffffff;text-decoration:none;font-weight:600;padding:12px 24px;border-radius:6px;">Open on Product Exit</a></p>` +
				`<p style="margin:0 0 16px;font-size:13px;color:#6b7280;word-break:break-all;">Or paste this link into your browser: ` + html.EscapeString(trimmed) + `</p>`)
			continue
		}
		b.WriteString(`<p style="margin:0 0 16px;">` + linkify(para, "color:"+brandColor+";") + `</p>`)
	}
	b.WriteString(`</td></tr>`)

	if lines := footerLines(footer); len(lines) > 0 {
		b.WriteString(`<tr><td style="padding:16px 24px 24px;border-top:1px solid #e5e7eb;font-family:` + fontStack + `;font-size:12px;line-height:1.5;color:#6b7280;">`)
		for _, l := range lines {
			if m := footerLink.FindStringSubmatch(l); m != nil {
				b.WriteString(`<a href="` + html.EscapeString(m[2]) + `" style="color:#6b7280;text-decoration:underline;">` + html.EscapeString(m[1]) + `</a><br>`)
				continue
			}
			b.WriteString(linkify(l, "color:#6b7280;") + `<br>`)
		}
		b.WriteString(`</td></tr>`)
	}
	b.WriteString(`</table></td></tr></table></body></html>`)
	return b.String()
}

func splitParagraphs(body string) []string {
	body = strings.ReplaceAll(strings.ReplaceAll(body, "\r\n", "\n"), "\r", "\n")
	var out []string
	for _, p := range strings.Split(strings.TrimSpace(body), "\n\n") {
		if strings.TrimSpace(p) != "" {
			out = append(out, strings.Trim(p, "\n"))
		}
	}
	return out
}

func footerLines(footer string) []string {
	var out []string
	for _, l := range strings.Split(strings.ReplaceAll(footer, "\r\n", "\n"), "\n") {
		l = strings.TrimSpace(l)
		if l != "" && l != "--" {
			out = append(out, l)
		}
	}
	return out
}

func safeURL(u string) bool {
	return strings.HasPrefix(u, "https://") || strings.HasPrefix(u, "http://")
}

// linkify escapes text, keeps its line breaks and turns http(s) URLs into
// anchors. Text is escaped piece by piece, so nothing from the input reaches
// the output as markup.
func linkify(text, style string) string {
	var b strings.Builder
	last := 0
	for _, loc := range urlPattern.FindAllStringIndex(text, -1) {
		u := text[loc[0]:loc[1]]
		trail := ""
		for u != "" && strings.ContainsRune(".,;:!?)]}", rune(u[len(u)-1])) {
			trail = u[len(u)-1:] + trail
			u = u[:len(u)-1]
		}
		b.WriteString(escapeLines(text[last:loc[0]]))
		b.WriteString(`<a href="` + html.EscapeString(u) + `" style="` + style + `word-break:break-all;">` + html.EscapeString(u) + `</a>`)
		b.WriteString(escapeLines(trail))
		last = loc[1]
	}
	b.WriteString(escapeLines(text[last:]))
	return b.String()
}

func escapeLines(s string) string {
	return strings.ReplaceAll(html.EscapeString(s), "\n", "<br>")
}
