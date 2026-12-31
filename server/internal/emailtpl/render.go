package emailtpl

import (
	"bytes"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// Rendered is an email ready to send.
type Rendered struct{ Subject, Text, HTML string }

// Compose makes both versions of an email. footer is the sender's plain-text
// footer with the preference links (it may be empty) and origin the site's
// address, which the images are served from.
func Compose(def Def, c Content, design Design, data map[string]string, footer, origin string) (Rendered, error) {
	if def.Key == AdminSecurityAlert { // no edit or color may hide it
		c, design = def.Content(), DefaultDesign()
	}
	data = plainNames(def.Fill(data))
	body := c.Body
	if c.Blocks != nil {
		body = TextTemplate(c.Blocks)
	}
	subject, text, err := Render(c.Subject, body, data)
	if err != nil {
		return Rendered{}, err
	}
	blocks := c.Blocks
	if blocks == nil {
		blocks = BlocksFromText(c.Body)
	} else {
		text = strings.TrimSpace(blankLines.ReplaceAllString(text, "\n\n")) + "\n"
	}
	if extra := strings.TrimSpace(design.FooterText); extra != "" {
		footer = "\n" + extra + "\n" + footer
	}
	if footer != "" {
		text = strings.TrimRight(text, "\n") + "\n" + footer
	}
	r := renderer{design: design, data: data, origin: origin}
	inner, err := r.blocks(blocks)
	if err != nil {
		return Rendered{}, err
	}
	return Rendered{Subject: subject, Text: text, HTML: r.page(subject, inner, footer)}, nil
}

var blankLines = regexp.MustCompile(`\n{3,}`)

// renderer makes the HTML version. Mail programs drop style sheets, scripts and
// modern layout, so it is nested tables with inline styles. Sizes and
// backgrounds are attributes too, for Outlook.
type renderer struct {
	design Design
	data   map[string]string
	origin string
}

const (
	tableOpen = `<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0"`
	// Private characters. The first pair wraps a placeholder's value while its
	// field is filled in; the second wraps the number of a piece set aside.
	valueOpen, valueClose = "\ue000", "\ue001"
	pieceOpen, pieceClose = "\ue002", "\ue003"
)

// mark is a value inside a template. As a string kind it still works in
// comparisons and truth tests; only printing it adds the wrapping.
type mark string

func (m mark) String() string { return valueOpen + string(m) + valueClose }

var (
	wrapped    = regexp.MustCompile(`(?s)` + valueOpen + `(.*?)` + valueClose)
	pieceMark  = regexp.MustCompile(pieceOpen + `(\d+)` + pieceClose)
	private    = strings.NewReplacer(valueOpen, "", valueClose, "", pieceOpen, "", pieceClose, "")
	filledLink = regexp.MustCompile(`\[([^\]\n]+)\]\(([^)\s]+)\)`)
	urlPattern = regexp.MustCompile(`https?://[^\s<>"']+`)
	footerLink = regexp.MustCompile(`^(.+?): (https?://\S+)$`)
)

// filled is a field with its values set aside, so that what people typed is
// never read as markup: s holds the template's own words and a number for each
// piece, raw the text behind a number and html how it looks.
type filled struct {
	s         string
	raw, html []string
}

func (f *filled) keep(raw, h string) string {
	f.raw, f.html = append(f.raw, raw), append(f.html, h)
	return pieceOpen + strconv.Itoa(len(f.raw)-1) + pieceClose
}

// swap replaces each numbered piece in s with what get returns for it.
func (f *filled) swap(s string, get func(i int) string) string {
	return pieceMark.ReplaceAllStringFunc(s, func(m string) string {
		i, err := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(m, pieceOpen), pieceClose))
		if err != nil || i >= len(f.raw) {
			return ""
		}
		return get(i)
	})
}

func (f *filled) text(s string) string { return f.swap(s, func(i int) string { return f.raw[i] }) }

func (r renderer) fill(field string) (*filled, error) {
	t, err := parse("block", private.Replace(field))
	if err != nil {
		return nil, err
	}
	marked := make(map[string]mark, len(r.data))
	for k, v := range r.data {
		marked[k] = mark(private.Replace(v))
	}
	var buf bytes.Buffer
	if err := t.Execute(&buf, marked); err != nil {
		return nil, err
	}
	f := &filled{}
	f.s = wrapped.ReplaceAllStringFunc(buf.String(), func(m string) string {
		v := strings.TrimSuffix(strings.TrimPrefix(m, valueOpen), valueClose)
		return f.keep(v, linkify(v, r.design.LinkColor))
	})
	return f, nil
}

// plain is a field without markup or links, escaped.
func (r renderer) plain(field string) (string, error) {
	f, err := r.fill(field)
	if err != nil {
		return "", err
	}
	return escapeLines(strings.TrimSpace(f.text(f.s))), nil
}

// address is a field used as a link, or "" when it isn't a web address.
func (r renderer) address(field string) (string, error) {
	f, err := r.fill(field)
	if err != nil {
		return "", err
	}
	if u := strings.TrimSpace(f.text(f.s)); webAddress(u) {
		return u, nil
	}
	return "", nil
}

func webAddress(s string) bool {
	if strings.ContainsAny(s, " \t\r\n\"'<>") {
		return false
	}
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Host != ""
}

func anchor(href, label, color string) string {
	return `<a href="` + html.EscapeString(href) + `" style="color:` + color + `;word-break:break-word;">` + label + `</a>`
}

// inline is one line of a text block: its markup, and links for the addresses in it.
func (r renderer) inline(f *filled, s string) string {
	s = filledLink.ReplaceAllStringFunc(s, func(m string) string {
		g := filledLink.FindStringSubmatch(m)
		to := f.text(g[2])
		if !webAddress(to) {
			return g[1]
		}
		label := f.swap(emphasis(html.EscapeString(g[1])), func(i int) string { return escapeLines(f.raw[i]) })
		return f.keep(to, anchor(to, label, r.design.LinkColor))
	})
	s = urlPattern.ReplaceAllStringFunc(s, func(m string) string {
		u := f.text(m)
		return f.keep(u, linkify(u, r.design.LinkColor))
	})
	return f.swap(emphasis(html.EscapeString(s)), func(i int) string { return f.html[i] })
}

func emphasis(escaped string) string {
	return italicMark.ReplaceAllString(boldMark.ReplaceAllString(escaped, "<strong>$1</strong>"), "<em>$1</em>")
}

// paragraph is a run of lines; the ones that start with "- " make a list.
func (r renderer) paragraph(f *filled, p string) string {
	var b strings.Builder
	inList, first := false, true
	for _, line := range strings.Split(p, "\n") {
		item, isItem := strings.CutPrefix(line, "- ")
		switch {
		case isItem && !inList:
			b.WriteString(`<ul style="margin:8px 0 0;padding:0 0 0 22px;">`)
		case !isItem && inList:
			b.WriteString(`</ul>`)
		case !isItem && !first:
			b.WriteString(`<br>`)
		}
		inList, first = isItem, false
		if isItem {
			b.WriteString(`<li style="margin:0 0 4px;">` + r.inline(f, item) + `</li>`)
		} else {
			b.WriteString(r.inline(f, line))
		}
	}
	if inList {
		b.WriteString(`</ul>`)
	}
	return b.String()
}

func (r renderer) blocks(blocks []Block) (string, error) {
	var b strings.Builder
	for _, block := range blocks {
		if block.ShowIf != "" && strings.TrimSpace(r.data[block.ShowIf]) == "" {
			continue
		}
		inner, err := r.block(block)
		if err != nil {
			return "", err
		}
		if inner == "" {
			continue
		}
		b.WriteString(`<tr><td align="` + align(block) + `" style="padding:` + px(block.SpaceAbove) + ` 0 ` + px(block.SpaceBelow) + `;text-align:` + align(block) +
			`;font-family:` + r.design.fontStack() + `;font-size:16px;line-height:1.5;color:` + r.design.TextColor + `;">` + inner + `</td></tr>`)
	}
	return b.String(), nil
}

func align(b Block) string {
	if validAlign(b.Align) {
		return b.Align
	}
	return "left"
}

func px(n int) string { return strconv.Itoa(max(n, 0)) + "px" }

func colorOr(c, fallback string) string {
	if hexColor.MatchString(c) {
		return c
	}
	return fallback
}

func sizeOr(n, fallback int) int {
	if n > 0 {
		return n
	}
	return fallback
}

func (r renderer) block(b Block) (string, error) {
	switch b.Type {
	case BlockHeading:
		s, err := r.plain(b.Text)
		return `<h2 style="margin:0;font-size:` + px(sizeOr(b.Size, 22)) + `;line-height:1.3;font-weight:700;color:` + colorOr(b.Color, r.design.TextColor) + `;">` + s + `</h2>`, err
	case BlockText:
		return r.textBlock(b)
	case BlockButton:
		return r.button(b)
	case BlockImage:
		return r.image(b)
	case BlockStats:
		return r.stats(b)
	case BlockBox:
		bg, radius := colorOr(b.Color, r.design.PageColor), px(r.design.ContentRadius)
		// The design's colors are chosen for the email's background, not the box's.
		in := r
		in.design.ContentColor = bg
		in.design.TextColor, in.design.LinkColor = readable(r.design.TextColor, bg), readable(r.design.LinkColor, bg)
		inner, err := in.blocks(b.Blocks)
		if err != nil || inner == "" {
			return "", err
		}
		return tableOpen + ` bgcolor="` + bg + `" style="background:` + bg + `;border:1px solid ` + colorOr(b.BorderColor, bg) + `;border-radius:` + radius +
			`;border-collapse:separate;"><tr><td style="padding:20px;">` + tableOpen + `>` + inner + `</table></td></tr></table>`, nil
	case BlockApps:
		badge := func(href, file, alt string, width int) string {
			return `<a href="` + html.EscapeString(href) + `" style="text-decoration:none;"><img src="` + html.EscapeString(r.origin+"/badges/"+file) + `" alt="` + alt +
				`" width="` + strconv.Itoa(width) + `" height="44" style="border:0;height:44px;width:` + px(width) + `;margin:0 8px 8px 0;"></a>`
		}
		return badge(AppStoreURL, "app-store.png", "Download on the App Store", 132) + badge(GooglePlayURL, "google-play.png", "Get it on Google Play", 148), nil
	case BlockDivider:
		return tableOpen + `><tr><td style="border-top:1px solid ` + colorOr(b.Color, "#e5e7eb") + `;font-size:0;line-height:0;">&nbsp;</td></tr></table>`, nil
	case BlockSpacer:
		h := sizeOr(b.Height, 24)
		return `<div style="height:` + px(h) + `;line-height:` + px(h) + `;font-size:0;">&nbsp;</div>`, nil
	default:
		return "", fmt.Errorf("unknown block type %q", b.Type)
	}
}

func (r renderer) textBlock(b Block) (string, error) {
	f, err := r.fill(b.Text)
	if err != nil {
		return "", err
	}
	color, size := colorOr(b.Color, r.design.TextColor), px(sizeOr(b.Size, 16))
	paras := splitParagraphs(f.s)
	var out strings.Builder
	for i, p := range paras {
		margin := px(defaultSpace)
		if i == len(paras)-1 {
			margin = "0"
		}
		var button string
		if b.Paste {
			lead, last := "", p
			if at := strings.LastIndex(p, "\n"); at >= 0 {
				lead, last = p[:at], p[at+1:]
			}
			// The address alone on a line, as BlocksFromText looks for it.
			if to := f.text(last); pieceMark.FindString(last) == last && last != "" && to == r.data["URL"] && webAddress(to) {
				p, b.Paste = lead, false
				if button, err = r.button(Block{Label: actionLabel, URL: actionLink, Paste: true}); err != nil {
					return "", err
				}
			}
		}
		if p != "" {
			out.WriteString(`<div style="margin:0 0 ` + margin + `;font-size:` + size + `;color:` + color + `;">` + r.paragraph(f, p) + `</div>`)
		}
		if button != "" {
			out.WriteString(`<div style="margin:0 0 ` + margin + `;">` + button + `</div>`)
		}
	}
	return out.String(), nil
}

func (r renderer) button(b Block) (string, error) {
	to, err := r.address(b.URL)
	if err != nil || to == "" {
		return "", err // a button that leads nowhere is left out
	}
	label, err := r.plain(b.Label)
	if err != nil {
		return "", err
	}
	bg, width, display := colorOr(b.Color, r.design.ButtonColor), "", "inline-block"
	if b.Full {
		width, display = ` width="100%"`, "block"
	}
	radius := px(r.design.ButtonRadius)
	out := `<table role="presentation" cellpadding="0" cellspacing="0" border="0"` + width + ` align="` + align(b) + `"><tr><td align="center" bgcolor="` + bg +
		`" style="background:` + bg + `;border-radius:` + radius + `;mso-padding-alt:12px 24px;"><a href="` + html.EscapeString(to) + `" style="display:` + display +
		`;padding:12px 24px;font-family:` + r.design.fontStack() + `;font-size:` + px(sizeOr(b.Size, 16)) + `;font-weight:600;line-height:1.25;color:` +
		colorOr(b.TextColor, r.design.ButtonTextColor) + `;text-decoration:none;border-radius:` + radius + `;">` + label + `</a></td></tr></table><div style="clear:both;font-size:0;line-height:0;">&nbsp;</div>`
	if b.Paste {
		out += `<div style="margin:10px 0 0;font-size:13px;color:` + footerColor(r.design.ContentColor) + `;word-break:break-all;">Or paste this link into your browser: ` + html.EscapeString(to) + `</div>`
	}
	return out, nil
}

func (r renderer) image(b Block) (string, error) {
	alt, err := r.plain(b.Alt)
	if err != nil {
		return "", err
	}
	if !uploadedImage(b.Src, "") {
		return "", fmt.Errorf("image from another site")
	}
	w := strconv.Itoa(sizeOr(b.Width, contentWidth))
	img := `<img src="` + html.EscapeString(b.Src) + `" alt="` + strings.ReplaceAll(alt, "<br>", " ") + `" width="` + w + `" style="border:0;width:` + w + `px;max-width:100%;height:auto;">`
	to, err := r.address(b.URL)
	if err != nil || to == "" {
		return img, err
	}
	return `<a href="` + html.EscapeString(to) + `">` + img + `</a>`, nil
}

func (r renderer) stats(b Block) (string, error) {
	var cells strings.Builder
	width := strconv.Itoa(100 / max(len(b.Stats), 1))
	for _, s := range b.Stats {
		value, err := r.plain(s.Value)
		if err != nil {
			return "", err
		}
		label, err := r.plain(s.Label)
		if err != nil {
			return "", err
		}
		cells.WriteString(`<td width="` + width + `%" valign="top" align="center" style="padding:12px 4px;font-family:` + r.design.fontStack() + `;text-align:center;"><div style="font-size:` +
			px(sizeOr(b.Size, 24)) + `;line-height:1.2;font-weight:700;color:` + colorOr(b.TextColor, r.design.TextColor) + `;">` + value +
			`</div><div style="font-size:13px;line-height:1.4;color:` + footerColor(colorOr(b.Color, r.design.ContentColor)) + `;">` + label + `</div></td>`)
	}
	fill := ""
	if hexColor.MatchString(b.Color) {
		fill = ` bgcolor="` + b.Color + `"`
	}
	bg := colorOr(b.Color, r.design.ContentColor)
	return tableOpen + fill + ` style="background:` + bg + `;border:1px solid ` + colorOr(b.BorderColor, "#e5e7eb") + `;border-radius:` + px(r.design.ContentRadius) +
		`;border-collapse:separate;"><tr>` + cells.String() + `</tr></table>`, nil
}

// page puts the blocks into the shared design.
func (r renderer) page(subject, inner, footer string) string {
	d, font := r.design, r.design.fontStack()
	logo := html.EscapeString(orDefault(d.LogoAlt, "Product Exit"))
	if d.LogoURL != "" && uploadedImage(d.LogoURL, "") {
		w := strconv.Itoa(d.LogoWidth)
		logo = `<img src="` + html.EscapeString(d.LogoURL) + `" alt="` + logo + `" width="` + w + `" style="border:0;display:inline-block;width:` + w + `px;max-width:100%;height:auto;">`
	}
	var b strings.Builder
	b.WriteString(`<!DOCTYPE html><html lang="en"><head><meta charset="utf-8">` +
		`<meta name="viewport" content="width=device-width, initial-scale=1">` +
		`<title>` + html.EscapeString(subject) + `</title></head>` +
		`<body style="margin:0;padding:0;background:` + d.PageColor + `;">` +
		tableOpen + ` bgcolor="` + d.PageColor + `" style="background:` + d.PageColor + `;"><tr><td align="center" style="padding:16px 8px;">` +
		tableOpen + ` bgcolor="` + d.ContentColor + `" style="max-width:600px;background:` + d.ContentColor + `;border-radius:` + px(d.ContentRadius) + `;overflow:hidden;">` +
		`<tr><td align="` + d.HeaderAlign + `" bgcolor="` + d.HeaderColor + `" style="background:` + d.HeaderColor + `;padding:18px 24px;text-align:` + d.HeaderAlign +
		`;font-family:` + font + `;font-size:20px;font-weight:700;color:` + d.HeaderTextColor + `;">` + logo + `</td></tr>` +
		`<tr><td style="padding:24px 24px 8px;">` + tableOpen + `>` + inner + `</table></td></tr>`)
	if lines := footerLines(footer); len(lines) > 0 {
		color := footerColor(d.ContentColor)
		b.WriteString(`<tr><td style="padding:16px 24px 24px;border-top:1px solid #e5e7eb;font-family:` + font + `;font-size:12px;line-height:1.5;color:` + color + `;">`)
		for _, l := range lines {
			if m := footerLink.FindStringSubmatch(l); m != nil {
				b.WriteString(`<a href="` + html.EscapeString(m[2]) + `" style="color:` + color + `;text-decoration:underline;">` + html.EscapeString(m[1]) + `</a><br>`)
				continue
			}
			b.WriteString(linkify(l, color) + `<br>`)
		}
		b.WriteString(`</td></tr>`)
	}
	b.WriteString(`</table></td></tr></table></body></html>`)
	return b.String()
}

func orDefault(s, fallback string) string {
	if strings.TrimSpace(s) == "" {
		return fallback
	}
	return s
}

func footerLines(footer string) []string {
	var out []string
	for _, l := range strings.Split(normalize(footer), "\n") {
		if l = strings.TrimSpace(l); l != "" && l != "--" {
			out = append(out, l)
		}
	}
	return out
}

// linkify escapes text, keeps its line breaks and turns http(s) addresses into
// links that show the address itself. Text is escaped piece by piece, so
// nothing from the input reaches the output as markup.
func linkify(text, color string) string {
	var b strings.Builder
	last := 0
	for _, loc := range urlPattern.FindAllStringIndex(text, -1) {
		u := text[loc[0]:loc[1]]
		trail := ""
		for u != "" && strings.ContainsRune(".,;:!?)]}", rune(u[len(u)-1])) {
			trail = u[len(u)-1:] + trail
			u = u[:len(u)-1]
		}
		b.WriteString(escapeLines(text[last:loc[0]]) + anchor(u, html.EscapeString(u), color) + escapeLines(trail))
		last = loc[1]
	}
	b.WriteString(escapeLines(text[last:]))
	return b.String()
}

func escapeLines(s string) string {
	return strings.ReplaceAll(html.EscapeString(s), "\n", "<br>")
}
