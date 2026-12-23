package service

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"image/draw"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/image/font"
	"golang.org/x/text/unicode/norm"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/models"
)

// Boost ad creatives (epic 32.B3). Everything here is built from the
// anonymous masked view of a listing (ListingService.Detail(ctx, id, nil)):
// the copy templates and the images never see unmasked rows, and revenue
// appears only when it is connector-verified and the NDA doesn't hide
// financials (rule 3). Templates live in code so the rules stay testable.

// boostTemplateVersion is part of content_hash; bump it when the templates or
// the drawn fields change.
const boostTemplateVersion = "boost-1"

const (
	boostFallbackDescription = "For sale on Product Exit"
	boostVerifiedDescription = "Verified revenue"
	boostBandText            = "Featured on Product Exit"
)

// revenueClaimAllowed is rule 3: revenue may be claimed in an ad only when a
// connector verified it and the NDA doesn't hide financials, so never for a
// channel, whose revenue staff only check by hand.
func revenueClaimAllowed(d models.ListingDetail) bool {
	if d.NDASettings.Hides(models.NDASectionFinancials) {
		return false
	}
	for _, v := range d.Verifications {
		if v.Kind == models.VerificationRevenue && badgeShown(d, v) {
			return true
		}
	}
	return false
}

// connectorRevenueSource reports whether revenue figures came from a revenue
// connector rather than from the seller.
func connectorRevenueSource(source string) bool {
	switch source {
	case "stripe", "paddle", "lemon_squeezy", "dodo_payments":
		return true
	}
	return false
}

// boostInputs takes the fields a creative uses from the masked view, and
// lists the NDA sections whose content they show.
func boostInputs(d models.ListingDetail) (models.BoostCreativeInputs, []string) {
	in := models.BoostCreativeInputs{
		Name:          socialName(d),
		Tagline:       strings.Join(strings.Fields(d.Tagline), " "),
		CategoryLabel: models.CategoryLabel(d.Category),
		StageLabel:    kindText(d),
		PriceLabel:    "Asking price",
		PriceText:     moneyText(d.AskingPriceCents, d.Currency),
		ShowLogo:      d.LogoURL != "",
		Path:          d.Path,
	}
	if d.ListingType == models.ListingTypeAuction {
		in.PriceLabel = "Starting bid"
	}
	in.VerifiedRevenue = revenueClaimAllowed(d)
	in.RevenueSource = d.Metrics.RevenueSource
	// "Verified MRR" only when the newest month's figure came from a
	// connector: a seller-typed month can be newer than the last import.
	if in.VerifiedRevenue && connectorRevenueSource(in.RevenueSource) && d.Metrics.MRRCents != nil && *d.Metrics.MRRCents > 0 {
		in.MRRText = moneyText(*d.Metrics.MRRCents, d.Currency)
	}
	shown := []string{}
	if !d.NDASettings.Hides(models.NDASectionIdentity) && in.Name != "" && in.Name == d.Name {
		shown = append(shown, models.NDASectionIdentity)
	}
	if in.VerifiedRevenue {
		shown = append(shown, models.NDASectionFinancials)
	}
	return in, shown
}

// boostContentHash hashes what a creative is drawn from.
func boostContentHash(in models.BoostCreativeInputs) string {
	b, _ := json.Marshal(in)
	sum := sha256.Sum256(append([]byte(boostTemplateVersion+"|"), b...))
	return hex.EncodeToString(sum[:])
}

// truncateRunes cuts s to at most n characters, ending with an ellipsis when cut.
func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	if n <= 1 {
		return string(r[:n])
	}
	return strings.TrimSpace(string(r[:n-1])) + "…"
}

// boostCopyFor writes the ad's text from the inputs, within Meta's limits.
func boostCopyFor(in models.BoostCreativeInputs) models.BoostCopy {
	ask := "Asking"
	if in.PriceLabel == "Starting bid" {
		ask = "Starting bid"
	}
	suffix := in.CategoryLabel + " · " + ask + " " + in.PriceText
	if in.MRRText != "" {
		if withMRR := suffix + " · Verified MRR " + in.MRRText; utf8.RuneCountInString(withMRR) <= models.BoostPrimaryTextMax {
			suffix = withMRR
		}
	}
	primary := suffix
	if in.Tagline != "" {
		// The tagline gives way first; the price never does.
		if room := models.BoostPrimaryTextMax - utf8.RuneCountInString(suffix) - len(" · "); room >= 12 {
			primary = truncateRunes(in.Tagline, room) + " · " + suffix
		}
	}
	desc := boostFallbackDescription
	if in.VerifiedRevenue {
		desc = boostVerifiedDescription
	}
	return models.BoostCopy{
		Headline:    truncateRunes(in.Name, models.BoostHeadlineMax),
		PrimaryText: truncateRunes(primary, models.BoostPrimaryTextMax),
		Description: truncateRunes(desc, models.BoostDescriptionMax),
	}
}

// newBoostCreative builds a creative snapshot from the masked view.
func newBoostCreative(d models.ListingDetail, version int) models.BoostCreative {
	in, shown := boostInputs(d)
	text := boostCopyFor(in)
	return models.BoostCreative{
		Version: version, TemplateVersion: boostTemplateVersion, ContentHash: boostContentHash(in), Shown: shown,
		Inputs: in, Copy: text, Generated: text, Images: map[string]string{},
	}
}

var (
	// Contact details may not appear in ad copy. The text is normalized first
	// (adTextFold), so look-alike characters and spelled-out "at"/"dot" are
	// caught. Matching a little too much only refuses an edit; the writer can
	// rephrase.
	adEmailRE = regexp.MustCompile(`[a-z0-9._%+-]+@[a-z0-9-]+(?:\.[a-z0-9-]+)+`)
	adPhoneRE = regexp.MustCompile(`\+?\(?\d[\d\s().-]{5,}\d`)
	// Bracketed (at) and (dot) are never ordinary prose.
	adBracketAtRE  = regexp.MustCompile(`\s*[(\[{]\s*at\s*[)\]}]\s*`)
	adBracketDotRE = regexp.MustCompile(`\s*[(\[{]\s*dot\s*[)\]}]\s*`)
	// The word "dot" before a common top-level domain: "example dot com".
	adWordDotRE = regexp.MustCompile(`([a-z0-9-])\s+dot\s+(` + adTLDs + `)\b`)
	// A dot with spaces around it before .com, .org or .io: "example . com".
	// (Only these: "Net", "App" or "Me" can start a sentence.)
	adSpacedDotRE = regexp.MustCompile(`([a-z0-9-])\s*\.\s+(com|org|io)([^a-z0-9-]|$)|([a-z0-9-])\s+\.\s*(com|org|io)([^a-z0-9-]|$)`)
	adSpacedAtRE  = regexp.MustCompile(`\s*@\s*`)
	// "john at gmail.com" once the dots are folded.
	adWordAtRE = regexp.MustCompile(`([a-z0-9._%+-]+)\s+at\s+([a-z0-9-]+(?:\.[a-z0-9-]+)*\.[a-z]{2,})`)
	// Revenue claims: a figure's name, or a currency amount (checked against the price).
	adRevenueWordRE = regexp.MustCompile(`\b(?:mrr|arr|revenues?|profits?|profitable|income|earnings|ebitda|turnover|cash ?flow)\b`)
	adMoneyRE       = regexp.MustCompile(`(?:[$€£¥₹]|\b(?:us\$|usd|eur|gbp|chf|cad|aud)\s?)\s?\d[\d,.]*(?:\s?(?:k|m|mm|bn|million|thousand)\b)?|\b\d[\d,.]*\s?(?:k|m|million|thousand)?\s?(?:usd|eur|gbp|dollars|euros|pounds)\b`)
)

// adTLDs are the top-level domains a spelled-out "dot" is checked against.
const adTLDs = `com|net|org|io|co|ai|app|dev|me|xyz|info|biz|us|uk|ca|de|fr|eu|au|so|sh|tv|gg|ly|to|cc|site|online|store|tech|page|link|email`

// cleanAdText tidies one line of ad copy: control and direction characters
// become spaces, invisible format characters (zero-width spaces and the
// like, but not the joiner inside emoji) are dropped, and runs of whitespace
// become one space, as agreement fields do.
func cleanAdText(raw string) string {
	raw = strings.Map(func(r rune) rune {
		switch {
		case unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r):
			return ' '
		case unicode.Is(unicode.Cf, r) && r != '\u200d':
			return -1
		}
		return r
	}, raw)
	return strings.Join(strings.Fields(raw), " ")
}

// adTextFold is the text the checks read: NFKC (full-width letters, digits
// and dots become ASCII), format characters such as zero-width spaces
// removed, ideographic full stops as dots, every decimal digit as an ASCII
// digit, lower case, and spelled-out or spaced "at" and "dot" folded into @
// and ".". The stored text is the cleaned original, never this.
func adTextFold(text string) string {
	text = norm.NFKC.String(text)
	text = strings.Map(func(r rune) rune {
		switch {
		case unicode.Is(unicode.Cf, r):
			return -1
		case r == '。' || r == '｡':
			return '.'
		case r > unicode.MaxASCII && unicode.IsDigit(r):
			return '0' // the value doesn't matter, only that it is a digit
		}
		return unicode.ToLower(r)
	}, text)
	text = adBracketAtRE.ReplaceAllString(text, "@")
	text = adBracketDotRE.ReplaceAllString(text, ".")
	text = adWordDotRE.ReplaceAllString(text, "$1.$2")
	text = adSpacedDotRE.ReplaceAllString(text, "$1$4.$2$5$3$6")
	text = adSpacedAtRE.ReplaceAllString(text, "@")
	return adWordAtRE.ReplaceAllString(text, "$1@$2")
}

// adTextRules is what an edit is checked against beyond contact details.
type adTextRules struct {
	// generated is the text the templates wrote; it is always accepted.
	generated string
	// priceText is the listing's price as the ad shows it, the one amount
	// allowed without a revenue claim.
	priceText string
	// revenueAllowed is rule 3 at snapshot time (VerifiedRevenue).
	revenueAllowed bool
	// hiddenName is the real product name while the NDA hides it, else "".
	hiddenName string
}

// checkAdText validates edited copy: plain text within the limit, and no
// URLs, emails or phone numbers (rule 6). Text equal to the generated copy is
// always allowed (a product name can look like a domain).
func checkAdText(label, raw, generated string, maxLen int) (string, error) {
	return checkAdTextWith(label, raw, maxLen, adTextRules{generated: generated, revenueAllowed: true})
}

// checkAdTextWith also refuses revenue claims the listing can't make (rule
// 3) and the real name while the NDA hides it (rule 1).
func checkAdTextWith(label, raw string, maxLen int, rules adTextRules) (string, error) {
	text := cleanAdText(raw)
	if err := checkLen(label, text, 1, maxLen); err != nil {
		return "", err
	}
	if text == rules.generated {
		return text, nil
	}
	if strings.ContainsAny(text, "<>[]{}") {
		return "", apierr.Validation(label + " must be plain text.")
	}
	if problem := adContactProblem(text); problem != "" {
		return "", apierr.Validation(label + problem)
	}
	if problem := adClaimProblem(text, rules); problem != "" {
		return "", apierr.Validation(label + problem)
	}
	return text, nil
}

// adContactProblem says what contact detail the text holds, or "".
func adContactProblem(text string) string {
	folded := adTextFold(text)
	if adEmailRE.MatchString(folded) {
		return " can't contain an email address."
	}
	if linkLike.MatchString(folded) || strings.Contains(folded, "www") {
		return " can't contain a link or web address. The ad already links to your listing."
	}
	for _, m := range adPhoneRE.FindAllString(folded, -1) {
		digits := 0
		for _, r := range m {
			if r >= '0' && r <= '9' {
				digits++
			}
		}
		if digits >= 7 {
			return " can't contain a phone number."
		}
	}
	return ""
}

// adClaimProblem says what the text claims that the listing can't, or "".
func adClaimProblem(text string, rules adTextRules) string {
	folded := adTextFold(text)
	if !rules.revenueAllowed {
		if adRevenueWordRE.MatchString(folded) {
			return " can't mention revenue or profit: this listing's revenue isn't verified for ads."
		}
		price := strings.ReplaceAll(adTextFold(rules.priceText), " ", "")
		for _, m := range adMoneyRE.FindAllString(folded, -1) {
			if strings.ReplaceAll(m, " ", "") != price {
				return " can't contain amounts other than the asking price: this listing's revenue isn't verified for ads."
			}
		}
	}
	if name := adNameFold(rules.hiddenName); name != "" && adContainsWord(folded, name) {
		return " can't contain the product's name: your NDA hides it."
	}
	return ""
}

// adNameFold is a product name as adTextFold sees it, or "" when it is too
// short to look for.
func adNameFold(name string) string {
	name = strings.Join(strings.Fields(adTextFold(name)), " ")
	if utf8.RuneCountInString(name) < 2 {
		return ""
	}
	return name
}

// adContainsWord reports whether text holds word, not as part of a longer word.
func adContainsWord(text, word string) bool {
	re, err := regexp.Compile(`(?:^|[^\p{L}\p{N}])` + regexp.QuoteMeta(word) + `(?:[^\p{L}\p{N}]|$)`)
	return err == nil && re.MatchString(text)
}

// adCopyWarnings lists what staff should look at in a creative's copy: the
// same claims a seller's edit is refused for.
func adCopyWarnings(c models.BoostCreative, hiddenName string) []string {
	out := []string{}
	rules := adTextRules{priceText: c.Inputs.PriceText, revenueAllowed: c.Inputs.VerifiedRevenue, hiddenName: hiddenName}
	for _, f := range []struct{ label, text, generated string }{
		{"The headline", c.Copy.Headline, c.Generated.Headline},
		{"The primary text", c.Copy.PrimaryText, c.Generated.PrimaryText},
	} {
		if f.text == f.generated {
			continue
		}
		if p := adClaimProblem(f.text, rules); p != "" {
			out = append(out, f.label+p)
		}
	}
	return out
}

// adSize is a format's pixel size.
func adSize(format string) (int, int, bool) {
	switch format {
	case models.BoostFormatSquare:
		return 1080, 1080, true
	case models.BoostFormatVertical:
		return 1080, 1920, true
	case models.BoostFormatLandscape:
		return 1200, 628, true
	}
	return 0, 0, false
}

// adLayout is one format's type scale and spacing.
type adLayout struct {
	margin, top, logo, band, nameLines, taglineLines int
	title, body, small, big, bold                    float64
}

func adLayoutFor(format string) adLayout {
	switch format {
	case models.BoostFormatVertical:
		return adLayout{margin: 84, top: 300, logo: 200, band: 200, nameLines: 3, taglineLines: 4, title: 92, body: 46, small: 36, big: 84, bold: 44}
	case models.BoostFormatLandscape:
		return adLayout{margin: 64, top: 134, logo: 104, band: 84, nameLines: 2, taglineLines: 2, title: 56, body: 30, small: 24, big: 48, bold: 30}
	}
	return adLayout{margin: 80, top: 170, logo: 160, band: 140, nameLines: 2, taglineLines: 3, title: 76, body: 40, small: 30, big: 68, bold: 40}
}

// renderAdCreative draws one format of the ad from the snapshot's inputs.
// logo is drawn only when the snapshot showed the identity; nil draws a monogram.
func renderAdCreative(in models.BoostCreativeInputs, logo image.Image, format string) ([]byte, error) {
	w, h, ok := adSize(format)
	if !ok {
		return nil, fmt.Errorf("unknown ad format %q", format)
	}
	l := adLayoutFor(format)
	faces, err := newCardFaces(l.title, l.body, l.small, l.big, l.bold)
	if err != nil {
		return nil, err
	}
	if !in.ShowLogo {
		logo = nil
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	fillRect(img, img.Bounds(), ogBg)
	fillRect(img, image.Rect(0, 0, w, 10), ogBar)

	// Header: the mark and wordmark, the category on the right.
	headY := l.margin + int(l.bold)
	wordX := l.margin
	if mark := ogMark(); mark != nil {
		mb := mark.Bounds()
		at := image.Rect(l.margin, headY-mb.Dy()+6, l.margin+mb.Dx(), headY+6)
		draw.Draw(img, at, mark, mb.Min, draw.Over)
		wordX = at.Max.X + 16
	}
	drawText(img, faces.bold, ogText, wordX, headY, "Product Exit")
	label := in.CategoryLabel + " · " + in.StageLabel
	if lw := font.MeasureString(faces.small, label).Ceil(); wordX+font.MeasureString(faces.bold, "Product Exit").Ceil()+40+lw <= w-l.margin {
		drawText(img, faces.small, ogMuted, w-l.margin-lw, headY, label)
	}

	// Logo (or monogram) and name.
	y := l.top
	if format == models.BoostFormatVertical {
		y = h/2 - 520
	}
	box := image.Rect(l.margin, y, l.margin+l.logo, y+l.logo)
	drawLogoBox(img, faces.title, box, logo, in.Name)
	nameX, nameY, nameW := box.Max.X+36, y+int(l.title), w-box.Max.X-36-l.margin
	if format != models.BoostFormatLandscape {
		nameX, nameY, nameW = l.margin, box.Max.Y+40+int(l.title), w-2*l.margin
	}
	lineH := int(l.title * 1.15)
	for _, line := range wrap(faces.title, in.Name, nameW, l.nameLines) {
		drawText(img, faces.title, ogText, nameX, nameY, line)
		nameY += lineH
	}
	y = max(nameY, box.Max.Y+int(l.body)+12)
	if format == models.BoostFormatLandscape {
		y = max(nameY, box.Max.Y+int(l.body)+20)
	} else {
		y += 8
	}
	if in.Tagline != "" {
		for _, line := range wrap(faces.body, in.Tagline, w-2*l.margin, l.taglineLines) {
			drawText(img, faces.body, ogMuted, l.margin, y, line)
			y += int(l.body * 1.35)
		}
	}

	// Figures, above the band.
	bandTop := h - l.band
	figY := bandTop - int(l.big) - int(l.small) - 56
	if format == models.BoostFormatLandscape {
		figY = bandTop - int(l.big) - int(l.small) - 30
	}
	fillRect(img, image.Rect(l.margin, figY-int(l.small)-22, w-l.margin, figY-int(l.small)-20), ogPanel)
	x := l.margin
	if in.MRRText != "" {
		drawText(img, faces.small, ogMuted, x, figY, "Verified MRR")
		drawText(img, faces.big, ogText, x, figY+int(l.big)+8, in.MRRText)
		x += max(font.MeasureString(faces.big, in.MRRText).Ceil(), font.MeasureString(faces.small, "Verified MRR").Ceil()) + 72
	}
	drawText(img, faces.small, ogMuted, x, figY, in.PriceLabel)
	drawText(img, faces.big, ogAccent, x, figY+int(l.big)+8, in.PriceText)

	// The band: "Featured on Product Exit".
	fillRect(img, image.Rect(0, bandTop, w, h), ogBar)
	bw := font.MeasureString(faces.bold, boostBandText).Ceil()
	drawText(img, faces.bold, ogText, (w-bw)/2, bandTop+(l.band+int(l.bold)*7/10)/2, boostBandText)
	return encodePNG(img)
}
