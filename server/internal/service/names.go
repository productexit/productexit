package service

import (
	"regexp"
	"strings"
	"unicode"

	"github.com/productexit/productexit/server/internal/apierr"
)

// webAddress finds what mail apps turn into a link. A name goes into emails to
// other people, and at signup to an address nobody has confirmed yet, so a link
// in one would be somebody else's message sent in our name. The list of endings
// is short on purpose: "Dr.Smith" is a name.
var webAddress = regexp.MustCompile(`(?i)(://|\bwww\.|[\p{L}\d-]{2,}\.(com|net|org|io|co|app|dev|ai|xyz|info|biz|ru|cn|top|site|online|shop|store|link|click|live|me|ly|gg|to|cc|tk)\b)`)

// requirePlainName refuses a person's name with a line break, another control
// or invisible direction character, or a web address in it.
func requirePlainName(name string) error {
	if strings.ContainsFunc(name, func(r rune) bool {
		return unicode.IsControl(r) || r == '\u2028' || r == '\u2029' || unicode.Is(unicode.Bidi_Control, r)
	}) {
		return apierr.Validation("Names must be on one line, without special characters.")
	}
	if webAddress.MatchString(name) {
		return apierr.Validation("Names can't contain a web address.")
	}
	return nil
}
