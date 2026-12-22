// Package textfilter recognises text nobody may send to another member or
// publish: slurs, sexual solicitation and threats. It is a first line only;
// reporting, blocking and staff removal handle the rest.
package textfilter

import (
	_ "embed"
	"html"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

//go:embed terms.txt
var termList string

// terms are the listed words and phrases as words returns them.
var terms = parseTerms(termList)

// markup removes the characters markdown puts inside a word to format or
// escape it.
var markup = strings.NewReplacer("*", "", "_", "", "~", "", "`", "", `\`, "")

// Objectionable reports whether text holds a listed word or phrase. Only whole
// words count, so a listed word inside a longer one is fine, and a phrase
// doesn't run over the end of a sentence. A word split by markdown formatting
// counts too.
func Objectionable(text string) bool {
	folded := fold(text)
	return holdsTerm(words(folded)) || holdsTerm(words(markup.Replace(folded)))
}

func holdsTerm(text string) bool {
	for _, term := range terms {
		if strings.Contains(text, term) {
			return true
		}
	}
	return false
}

// fold undoes the disguises that leave text readable. HTML entities become the
// characters markdown shows for them, NFKD turns full-width and styled letters
// into plain ones and separates accents from their letters, and then accents,
// characters that show nothing and capitals go.
func fold(text string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case unicode.In(r, unicode.Cf, unicode.Mn, unicode.Me):
			return -1
		case r == '\u115F' || r == '\u1160': // Hangul fillers: blank, but letters to Unicode
			return -1
		}
		return unicode.ToLower(r)
	}, norm.NFKD.String(html.UnescapeString(text)))
}

// words returns the runs of letters in folded text with one space before,
// between and after them, so a whole word or phrase is a plain substring.
// Sentences are kept apart with a dot, which no term holds.
func words(folded string) string {
	sentences := strings.FieldsFunc(folded, endsSentence)
	for i, s := range sentences {
		sentences[i] = " " + strings.Join(strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) }), " ") + " "
	}
	return strings.Join(sentences, ".")
}

// endsSentence reports whether r ends a sentence or a line.
func endsSentence(r rune) bool {
	return strings.ContainsRune(".!?。\n\r\v\f\u0085\u2028\u2029", r)
}

// parseTerms reads one term per line, without blank lines and # comments.
func parseTerms(list string) []string {
	var out []string
	for line := range strings.Lines(list) {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		out = append(out, words(fold(line)))
	}
	return out
}
