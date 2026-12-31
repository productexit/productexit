package emailtpl

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/productexit/productexit/server/internal/apierr"
)

// Block types.
const (
	BlockHeading = "heading"
	BlockText    = "text"
	BlockButton  = "button"
	BlockImage   = "image"
	BlockStats   = "stats"
	BlockBox     = "box"
	BlockApps    = "apps"
	BlockDivider = "divider"
	BlockSpacer  = "spacer"
)

const (
	maxBlocks = 50
	maxStats  = 4
	// contentWidth is the room inside the 600px column.
	contentWidth = 552
)

// Block is one piece of an email. Which fields count depends on Type; an empty
// color or a zero size means the design's own.
type Block struct {
	Type string `json:"type"`
	// Text is a heading's or a text block's words. A text block takes **bold**,
	// *italic*, [label](address) and lines that start with "- ".
	Text  string `json:"text,omitempty"`
	Label string `json:"label,omitempty"`
	// URL is a button's address, or where an image leads.
	URL string `json:"url,omitempty"`
	Src string `json:"src,omitempty"`
	Alt string `json:"alt,omitempty"`

	Align       string `json:"align,omitempty"`
	Color       string `json:"color,omitempty"` // text, or the fill of a button, box or divider
	TextColor   string `json:"textColor,omitempty"`
	BorderColor string `json:"borderColor,omitempty"`
	Size        int    `json:"size,omitempty"`
	Width       int    `json:"width,omitempty"`
	Height      int    `json:"height,omitempty"`
	SpaceAbove  int    `json:"spaceAbove,omitempty"`
	SpaceBelow  int    `json:"spaceBelow,omitempty"`
	Full        bool   `json:"full,omitempty"`
	// Paste adds the address below a button, for people whose button doesn't
	// work. On a text block it turns the email's own link into such a button.
	Paste bool `json:"paste,omitempty"`
	// ShowIf names a placeholder: the block is left out while it is empty.
	ShowIf string  `json:"showIf,omitempty"`
	Stats  []Stat  `json:"stats,omitempty"`
	Blocks []Block `json:"blocks,omitempty"`
}

// Stat is a figure with its name.
type Stat struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// Content is an email's words and layout. Without blocks Body is the text and
// the layout follows from it.
type Content struct {
	Subject, Body string
	Blocks        []Block
}

// Content is the built-in version of the email.
func (d Def) Content() Content {
	return Content{Subject: d.Subject, Body: d.Body, Blocks: d.Blocks}
}

const (
	actionLink   = "{{.URL}}"
	actionLabel  = "Open on Product Exit"
	defaultSpace = 16
)

// templateLogic matches template code that can span paragraphs.
var templateLogic = regexp.MustCompile(`\{\{-?\s*(if|else|end|range|with|define|block|template|break|continue)\b`)

// BlocksFromText lays out a text body: a paragraph is a text block, and the
// email's link becomes a button, alone or after a line that leads up to it.
// Text with template logic stays in one block, because its parts wouldn't
// stand on their own.
func BlocksFromText(body string) []Block {
	if templateLogic.MatchString(body) {
		return []Block{{Type: BlockText, Text: strings.TrimSpace(normalize(body)), Paste: true, SpaceBelow: defaultSpace}}
	}
	var out []Block
	text := func(s string) { out = append(out, Block{Type: BlockText, Text: s, SpaceBelow: defaultSpace}) }
	linked := false
	for _, p := range splitParagraphs(body) {
		lead, isLink := "", p == actionLink
		if !isLink {
			lead, isLink = strings.CutSuffix(p, "\n"+actionLink)
		}
		if linked || !isLink {
			text(p)
			continue
		}
		linked = true
		if lead != "" {
			text(lead)
		}
		out = append(out, Block{Type: BlockButton, Label: actionLabel, URL: actionLink, Paste: true, SpaceAbove: 8, SpaceBelow: defaultSpace})
	}
	return out
}

func normalize(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
}

func splitParagraphs(body string) []string {
	var out []string
	for _, p := range strings.Split(strings.TrimSpace(normalize(body)), "\n\n") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

var (
	boldMark   = regexp.MustCompile(`\*\*([^*\n]+)\*\*`)
	italicMark = regexp.MustCompile(`\*([^*\s](?:[^*\n]*[^*\s])?)\*`)
	linkMark   = regexp.MustCompile(`\[([^\]\n]+)\]\((\{\{[^}]*\}\}|[^)\s]+)\)`)
	// placeholder is an address that is nothing but one placeholder.
	placeholder = regexp.MustCompile(`^\{\{\s*\.(\w+)\s*\}\}$`)
)

// TextTemplate is the plain-text version of the blocks, with its placeholders
// still in place. It is what the body column holds for an email made of blocks.
func TextTemplate(blocks []Block) string {
	parts := make([]string, 0, len(blocks))
	for _, b := range blocks {
		s := blockText(b)
		if s == "" {
			continue
		}
		if b.ShowIf != "" {
			s = "{{if ." + b.ShowIf + "}}" + s + "{{end}}"
		}
		parts = append(parts, s)
	}
	return strings.Join(parts, "\n\n") + "\n"
}

func blockText(b Block) string {
	switch b.Type {
	case BlockHeading:
		return b.Text
	case BlockText:
		s := linkMark.ReplaceAllString(b.Text, "$1 ($2)")
		return italicMark.ReplaceAllString(boldMark.ReplaceAllString(s, "$1"), "$1")
	case BlockButton:
		s := b.Label + ":\n" + b.URL
		if b.Paste && b.Label == actionLabel {
			s = b.URL
		}
		if m := placeholder.FindStringSubmatch(b.URL); m != nil && m[1] != "URL" {
			return "{{if ." + m[1] + "}}" + s + "{{end}}"
		}
		return s
	case BlockImage:
		if b.URL != "" && b.Alt != "" {
			return b.Alt + ":\n" + b.URL
		}
		return b.Alt
	case BlockStats:
		lines := make([]string, len(b.Stats))
		for i, s := range b.Stats {
			lines[i] = s.Label + ": " + s.Value
		}
		return strings.Join(lines, "\n")
	case BlockBox:
		return strings.TrimSpace(TextTemplate(b.Blocks))
	case BlockApps:
		return "iPhone: " + AppStoreURL + "\nAndroid: " + GooglePlayURL
	default:
		return ""
	}
}

// ValidateContent checks an edited email: its text, its blocks, and that it
// renders with sample data.
func (d Def) ValidateContent(c Content, origin string) error {
	if c.Blocks == nil {
		return d.Validate(c.Subject, c.Body)
	}
	if len(c.Blocks) == 0 {
		return apierr.Validation("Add at least one block.")
	}
	n := 0
	for i, b := range c.Blocks {
		n += 1 + len(b.Blocks)
		if n > maxBlocks {
			return apierr.Validation(fmt.Sprintf("An email can have up to %d blocks.", maxBlocks))
		}
		if problem := d.checkBlock(b, origin, false); problem != "" {
			return apierr.Validation(fmt.Sprintf("Block %d: %s", i+1, problem))
		}
	}
	return d.Validate(c.Subject, TextTemplate(c.Blocks))
}

// checkBlock returns what is wrong with a block, or "".
func (d Def) checkBlock(b Block, origin string, inBox bool) string {
	for _, c := range []string{b.Color, b.TextColor, b.BorderColor} {
		if c != "" && !hexColor.MatchString(c) {
			return "colors must look like #1f3a5f."
		}
	}
	outside := func(v, lo, hi int) bool { return v != 0 && (v < lo || v > hi) }
	switch {
	case b.Align != "" && !validAlign(b.Align):
		return "it can be aligned left, center or right."
	case outside(b.Size, 10, 48):
		return "text can be 10 to 48 pixels high."
	case outside(b.Width, 16, contentWidth):
		return fmt.Sprintf("an image can be 16 to %d pixels wide.", contentWidth)
	case outside(b.Height, 1, 120), outside(b.SpaceAbove, 1, 120), outside(b.SpaceBelow, 1, 120):
		return "space goes from 0 to 120 pixels."
	case b.ShowIf != "" && !d.has(b.ShowIf):
		return fmt.Sprintf("there is no placeholder called %q to show it for.", b.ShowIf)
	}
	fields := []string{b.Text, b.Label, b.URL, b.Alt}
	for _, s := range b.Stats {
		fields = append(fields, s.Value, s.Label)
	}
	for _, f := range fields {
		if utf8.RuneCountInString(f) > MaxBodyLen {
			return "the text is too long."
		}
		if _, err := execute("block", f, d.Samples()); err != nil {
			return explain(err, d)
		}
	}
	switch b.Type {
	case BlockHeading, BlockText:
		if strings.TrimSpace(b.Text) == "" {
			return "write some text."
		}
	case BlockButton:
		if strings.TrimSpace(b.Label) == "" {
			return "give the button a label."
		}
		return d.checkAddress(b.URL)
	case BlockImage:
		if !uploadedImage(b.Src, origin) {
			return "upload an image. Images from other sites can't be used."
		}
		if b.URL != "" {
			return d.checkAddress(b.URL)
		}
	case BlockStats:
		if len(b.Stats) < 1 || len(b.Stats) > maxStats {
			return fmt.Sprintf("it can show 1 to %d figures.", maxStats)
		}
	case BlockBox:
		if inBox {
			return "a box can't hold another box."
		}
		if len(b.Blocks) == 0 {
			return "put something in the box."
		}
		for _, c := range b.Blocks {
			switch c.Type {
			case BlockHeading, BlockText, BlockButton, BlockImage:
			case BlockBox:
				return "a box can't hold another box."
			default:
				return "a box holds headings, text, buttons and images."
			}
			if problem := d.checkBlock(c, origin, true); problem != "" {
				return problem
			}
		}
	case BlockApps, BlockDivider, BlockSpacer:
	default:
		return fmt.Sprintf("there is no block type %q.", b.Type)
	}
	return ""
}

func (d Def) checkAddress(u string) string {
	if m := placeholder.FindStringSubmatch(u); m != nil {
		if !webAddress(d.Samples()[m[1]]) {
			return "{{." + m[1] + "}} doesn't hold a link."
		}
		return ""
	}
	if !webAddress(u) {
		return "the address must start with https:// or be a placeholder that holds a link."
	}
	return ""
}

func (d Def) has(name string) bool {
	for _, v := range d.Variables {
		if v.Name == name {
			return true
		}
	}
	return false
}

// KnownBlocks reports whether this release can draw every block. A newer
// release may have stored a type this one doesn't have.
func KnownBlocks(blocks []Block) bool {
	for _, b := range blocks {
		switch b.Type {
		case BlockHeading, BlockText, BlockButton, BlockImage, BlockStats, BlockApps, BlockDivider, BlockSpacer:
		case BlockBox:
			if !KnownBlocks(b.Blocks) {
				return false
			}
		default:
			return false
		}
	}
	return true
}
