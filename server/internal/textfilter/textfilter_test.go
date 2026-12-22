package textfilter

import (
	"fmt"
	"strings"
	"testing"

	"github.com/productexit/productexit/server/seeds"
)

// Failures name a term by its position in the list, so logs don't repeat it.

// fullWidth writes ASCII letters in their full-width forms.
func fullWidth(s string) string {
	return strings.Map(func(r rune) rune {
		if r > ' ' && r <= '~' {
			return r - '!' + '！'
		}
		return r
	}, s)
}

// insideWords puts s after the first letter of every word.
func insideWords(term, s string) string {
	fields := strings.Fields(term)
	for i, w := range fields {
		fields[i] = w[:1] + s + w[1:]
	}
	return strings.Join(fields, " ")
}

func TestListedTermsAreRefused(t *testing.T) {
	if len(terms) == 0 {
		t.Fatal("the list is empty")
	}
	disguises := map[string]func(string) string{
		"alone":            func(s string) string { return s },
		"upper case":       strings.ToUpper,
		"title case":       func(s string) string { return strings.ToUpper(s[:1]) + s[1:] },
		"in a sentence":    func(s string) string { return "Well then " + s + " and goodbye" },
		"punctuation":      func(s string) string { return "(\"" + s + "\")!" },
		"digits beside it": func(s string) string { return "1" + s + "2" },
		"several spaces":   func(s string) string { return strings.ReplaceAll(s, " ", " \t ") },
		"dashes":           func(s string) string { return strings.ReplaceAll(s, " ", "-") },
		"full-width":       fullWidth,
		"zero-width space": func(s string) string { return insideWords(s, "\u200b") },
		"zero-width join":  func(s string) string { return insideWords(s, "\u200d") },
		"soft hyphen":      func(s string) string { return insideWords(s, "\u00ad") },
		"variation":        func(s string) string { return insideWords(s, "\ufe0f") },
		"struck through":   func(s string) string { return insideWords(s, "\u0336") },
		"accented": func(s string) string {
			return strings.NewReplacer("a", "á", "e", "ë", "i", "ì", "o", "õ", "u", "û", "n", "ñ").Replace(s)
		},
		"loose accents":     func(s string) string { return insideWords(s, "\u0301") },
		"invisible entity":  func(s string) string { return insideWords(s, "&#8203;") },
		"named entity":      func(s string) string { return insideWords(s, "&shy;") },
		"letters as entity": func(s string) string { return fmt.Sprintf("&#%d;%s", s[0], s[1:]) },
		"space entity":      func(s string) string { return strings.ReplaceAll(s, " ", "&nbsp;") },
		"Hangul filler":     func(s string) string { return insideWords(s, "\u3164") },
		"bold":              func(s string) string { return "**" + s + "**" },
		"emphasis around":   func(s string) string { return "really_" + s + "_really" },
		"emphasis inside":   func(s string) string { return insideWords(s, "**") },
		"escape inside":     func(s string) string { return insideWords(s, `\_`) },
	}
	for name, disguise := range disguises {
		t.Run(name, func(t *testing.T) {
			for i, term := range terms {
				if !Objectionable(disguise(strings.TrimSpace(term))) {
					t.Errorf("term %d passes", i+1)
				}
			}
		})
	}
}

func TestPhrasesStopAtSentenceEnds(t *testing.T) {
	phrases := 0
	for i, term := range terms {
		term = strings.TrimSpace(term)
		first, rest, phrase := strings.Cut(term, " ")
		for _, end := range []string{". ", "! ", "? ", "… ", "\n", "\r\n", "\n\n", "．"} {
			if phrase && Objectionable(first+end+rest) {
				t.Errorf("term %d matches across %q", i+1, end)
			}
			if !Objectionable("Hello" + end + term + end + "Bye") {
				t.Errorf("term %d passes between %q", i+1, end)
			}
		}
		if phrase {
			phrases++
		}
	}
	if phrases == 0 {
		t.Fatal("no phrases were checked")
	}
}

func TestTermsInsideLongerWordsPass(t *testing.T) {
	for i, term := range terms {
		term = strings.TrimSpace(term)
		for _, text := range []string{"x" + term, term + "x"} {
			if Objectionable(text) {
				t.Errorf("term %d is matched inside a longer word", i+1)
			}
		}
	}
}

func TestTermsAreListedOnce(t *testing.T) {
	seen := map[string]int{}
	for i, term := range terms {
		if strings.TrimSpace(term) == "" {
			t.Errorf("term %d has no letters", i+1)
		}
		if first, ok := seen[term]; ok {
			t.Errorf("term %d repeats term %d", i+1, first)
		}
		seen[term] = i + 1
	}
}

func TestInnocentTextPasses(t *testing.T) {
	for _, text := range []string{
		"", "   ", "123 !!! 🎉",
		"Scunthorpe", "class", "assassin", "Dickens", "analysis", "Penistone", "Essex", "cocktail", "therapist",
		"Niger and Nigeria", "spick and span", "a chink in the armour", "kaffir lime", "Maine Coon", "Van Dyke",
		"Kike Fernández", "Paki nga", "Doo-wop", "retard the ignition", "transmission and tranny fluid",
		// Ordinary swearing is allowed.
		"This is fucking bullshit, you bastard.", "Damn, what a shit offer.", "Piss off, arsehole.",
		// Business talk close to a listed phrase.
		"This bug will kill your conversion rate.", "We kill the process and you restart it.",
		"Don't kill yourself over the deadline.", "I'll send you the pictures and photos tonight.",
		"The plan is to beat you to market.", "Pay me for support, pay you for hosting.",
		// Phrases that were listed once, or nearly, in ordinary use.
		"It was started by a camel jockey from Dubai.", "Camel jockeys use the booking app.",
		"We block strangers who ask teens to send nudes.",
		"Nobody will pay you for sex-toy ads on that network.", "They pay me for sex education courses.",
		"Our recipes cover faggots and peas.", "Support tickets will beat you to death in the first month.",
		"In this game the zombies find you and kill you.", "At level nine they are going to come and kill you.",
		"Competitors will slit your throat on price.", "One wrong turn and you get a bullet in your head, so save often.",
		"Losing that licence would kill All Blacks merchandise.",
		"Don't go kill yourself over the launch.", "You will just kill yourself working weekends.",
		"I will. Kill you later, old server!",
		// Accents are ignored, so names and words from other languages matter.
		"Kiké Hernández", "Zoë Müller", "José Núñez", "Søren Kierkegård", "Nguyễn Thị Hồng", "Łukasz Żółć", "Çağlar Şahin",
		"négligé", "Négrier", "el niño pequeño", "Fagottkonzert", "fågel", "Niğde", "nigiri", "Gökçe", "résumé & café", "AT&T &amp; R&D",
		"same-sex wedding planner", "**Strong** _growth_, `code` and snake_case_names",
		"Продам бизнес", "売上は好調です", "사업을 팝니다", "مرحبا", "नमस्ते",
	} {
		if Objectionable(text) {
			t.Errorf("refused: %q", text)
		}
	}
}

func TestDevSeedPasses(t *testing.T) {
	for i, line := range strings.Split(seeds.DevSQL, "\n") {
		if Objectionable(line) {
			t.Errorf("dev.sql line %d is refused", i+1)
		}
	}
	if Objectionable(seeds.DevSQL) {
		t.Error("dev.sql is refused")
	}
	for _, u := range seeds.DemoUsers {
		if Objectionable(fmt.Sprintf("%s\n%s", u.Name, u.Headline)) {
			t.Errorf("demo user %s is refused", u.ID)
		}
	}
}
