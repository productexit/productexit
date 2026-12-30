package emailtpl

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/productexit/productexit/server/internal/apierr"
)

// ImagePath is where uploaded email images are served, below the site's origin.
const ImagePath = "/api/v1/email-images/"

// Design is how every email looks: one logo, one set of colors, one font.
type Design struct {
	// LogoURL is an uploaded image. Empty shows the name as text.
	LogoURL         string `json:"logoUrl"`
	LogoAlt         string `json:"logoAlt"`
	LogoWidth       int    `json:"logoWidth"`
	HeaderAlign     string `json:"headerAlign"`
	PageColor       string `json:"pageColor"`
	ContentColor    string `json:"contentColor"`
	HeaderColor     string `json:"headerColor"`
	HeaderTextColor string `json:"headerTextColor"`
	TextColor       string `json:"textColor"`
	LinkColor       string `json:"linkColor"`
	ButtonColor     string `json:"buttonColor"`
	ButtonTextColor string `json:"buttonTextColor"`
	Font            string `json:"font"`
	ButtonRadius    int    `json:"buttonRadius"`
	ContentRadius   int    `json:"contentRadius"`
	// FooterText stands above the preference links, which the sender adds.
	FooterText string `json:"footerText"`
}

// Font is a typeface that mail programs have. Web fonts don't load in most.
type Font struct{ Key, Label, Stack string }

// Fonts are the typefaces a design can use.
var Fonts = []Font{
	{"system", "System", "-apple-system,BlinkMacSystemFont,'Segoe UI',Helvetica,Arial,sans-serif"},
	{"arial", "Arial", "Arial,Helvetica,sans-serif"},
	{"verdana", "Verdana", "Verdana,Geneva,sans-serif"},
	{"trebuchet", "Trebuchet", "'Trebuchet MS',Helvetica,sans-serif"},
	{"georgia", "Georgia", "Georgia,'Times New Roman',serif"},
	{"times", "Times", "'Times New Roman',Times,serif"},
	{"courier", "Courier", "'Courier New',Courier,monospace"},
}

// DefaultDesign is the built-in look.
func DefaultDesign() Design {
	const brand = "#1f3a5f"
	return Design{
		LogoAlt: "Product Exit", LogoWidth: 160, HeaderAlign: "left",
		PageColor: "#f4f5f7", ContentColor: "#ffffff", HeaderColor: brand, HeaderTextColor: "#ffffff",
		TextColor: "#1a1a1a", LinkColor: brand, ButtonColor: brand, ButtonTextColor: "#ffffff",
		Font: "system", ButtonRadius: 6, ContentRadius: 8,
	}
}

func (d Design) fontStack() string {
	for _, f := range Fonts {
		if f.Key == d.Font {
			return f.Stack
		}
	}
	return Fonts[0].Stack
}

var hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func validAlign(a string) bool { return a == "left" || a == "center" || a == "right" }

// uploadedImage reports whether src is an image uploaded for emails, on the
// site at origin. An empty origin takes any site: the address may have changed
// since the image was checked and saved.
func uploadedImage(src, origin string) bool {
	host, name, ok := strings.Cut(src, ImagePath)
	return ok && (host == origin || origin == "") && webAddress(src) && imageName.MatchString(name)
}

var imageName = regexp.MustCompile(`^[0-9a-zA-Z-]+\.(png|jpg|gif)$`)

// Validate checks a design before it is saved or previewed.
func (d Design) Validate(origin string) error {
	for _, c := range []struct{ name, value string }{
		{"page background", d.PageColor}, {"content background", d.ContentColor}, {"header background", d.HeaderColor},
		{"header text", d.HeaderTextColor}, {"text", d.TextColor}, {"link", d.LinkColor},
		{"button", d.ButtonColor}, {"button text", d.ButtonTextColor},
	} {
		if !hexColor.MatchString(c.value) {
			return apierr.Validation(fmt.Sprintf("The %s color must look like #1f3a5f.", c.name))
		}
	}
	known := false
	for _, f := range Fonts {
		known = known || f.Key == d.Font
	}
	switch {
	case !known:
		return apierr.Validation("Choose a font from the list.")
	case !validAlign(d.HeaderAlign):
		return apierr.Validation("The header can be aligned left, center or right.")
	case d.ButtonRadius < 0 || d.ButtonRadius > 40 || d.ContentRadius < 0 || d.ContentRadius > 40:
		return apierr.Validation("Rounded corners go from 0 to 40.")
	case d.LogoURL != "" && !uploadedImage(d.LogoURL, origin):
		return apierr.Validation("Upload the logo here. Images from other sites can't be used.")
	case d.LogoWidth < 40 || d.LogoWidth > 552:
		return apierr.Validation("The logo can be 40 to 552 pixels wide.")
	case utf8.RuneCountInString(d.LogoAlt) > 200:
		return apierr.Validation("The logo's description must be 200 characters or fewer.")
	case utf8.RuneCountInString(d.FooterText) > 1000:
		return apierr.Validation("The footer text must be 1000 characters or fewer.")
	}
	return nil
}

// contrast is the WCAG contrast ratio of two #rrggbb colors.
func contrast(a, b string) float64 {
	la, lb := luminance(a), luminance(b)
	return (max(la, lb) + 0.05) / (min(la, lb) + 0.05)
}

func luminance(hex string) float64 {
	n, err := strconv.ParseUint(strings.TrimPrefix(hex, "#"), 16, 32)
	if err != nil {
		return 0
	}
	channel := func(v uint64) float64 {
		c := float64(v&0xff) / 255
		if c <= 0.04045 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	return 0.2126*channel(n>>16) + 0.7152*channel(n>>8) + 0.0722*channel(n)
}

// footerColor is the footer's text color on bg. It isn't part of the design, so
// no choice of colors can hide the unsubscribe link.
func footerColor(bg string) string {
	for _, c := range []string{"#6b7280", "#111111", "#ffffff"} {
		if contrast(c, bg) >= 4.5 {
			return c
		}
	}
	return "#000000"
}

// readable is c, or dark or white text when c can't be read on bg.
func readable(c, bg string) string {
	const dark, light = "#1a1a1a", "#ffffff"
	switch {
	case contrast(c, bg) >= 4.5:
		return c
	case contrast(dark, bg) >= contrast(light, bg):
		return dark
	default:
		return light
	}
}
