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
// connector verified it and the NDA doesn't hide financials.
func revenueClaimAllowed(d models.ListingDetail) bool {
	if d.NDASettings.Hides(models.NDASectionFinancials) {
		return false
	}
	for _, v := range d.Verifications {
		if v.Kind == models.VerificationRevenue && v.Status == "passed" {
			return true
		}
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
		StageLabel:    stageText(d.Stage),
		PriceLabel:    "Asking price",
		PriceText:     moneyText(d.AskingPriceCents, d.Currency),
		ShowLogo:      d.LogoURL != "",
		Path:          d.Path,
	}
	if d.ListingType == models.ListingTypeAuction {
		in.PriceLabel = "Starting bid"
	}
	in.VerifiedRevenue = revenueClaimAllowed(d)
	if in.VerifiedRevenue && d.Metrics.MRRCents != nil && *d.Metrics.MRRCents > 0 {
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
	// Contact details a seller may not put in ad copy. Matching a little too
	// much only refuses an edit; the seller can rephrase.
	adEmailRE = regexp.MustCompile(`(?i)[a-z0-9._%+-]+\s*(?:@|\(at\)|\[at\])\s*[a-z0-9-]+(?:\.[a-z0-9-]+)+`)
	adPhoneRE = regexp.MustCompile(`\+?\(?\d[\d\s().-]{6,}\d`)
)

// cleanAdText tidies one line of ad copy: control and direction characters
// become spaces and runs of whitespace one space, as agreement fields do.
func cleanAdText(raw string) string {
	raw = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) {
			return ' '
		}
		return r
	}, raw)
	return strings.Join(strings.Fields(raw), " ")
}

// checkAdText validates edited copy: plain text within the limit, and no
// URLs, emails or phone numbers (rule 6). Text equal to the generated copy is
// always allowed (a product name can look like a domain).
func checkAdText(label, raw, generated string, maxLen int) (string, error) {
	text := cleanAdText(raw)
	if err := checkLen(label, text, 1, maxLen); err != nil {
		return "", err
	}
	if text == generated {
		return text, nil
	}
	if strings.ContainsAny(text, "<>[]{}") {
		return "", apierr.Validation(label + " must be plain text.")
	}
	if adEmailRE.MatchString(text) {
		return "", apierr.Validation(label + " can't contain an email address.")
	}
	if linkLike.MatchString(text) || strings.Contains(strings.ToLower(text), "www") {
		return "", apierr.Validation(label + " can't contain a link or web address. The ad already links to your listing.")
	}
	for _, m := range adPhoneRE.FindAllString(text, -1) {
		digits := 0
		for _, r := range m {
			if r >= '0' && r <= '9' {
				digits++
			}
		}
		if digits >= 7 {
			return "", apierr.Validation(label + " can't contain a phone number.")
		}
	}
	return text, nil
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
