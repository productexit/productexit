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
		"several spaces":   func(s string) string { return strings.ReplaceAll(s, " ", " \n\t ") },
		"dashes":           func(s string) string { return strings.ReplaceAll(s, " ", "-") },
		"full-width":       fullWidth,
		"zero-width space": func(s string) string { return insideWords(s, "\u200b") },
		"zero-width join":  func(s string) string { return insideWords(s, "\u200d") },
		"soft hyphen":      func(s string) string { return insideWords(s, "\u00ad") },
		"variation":        func(s string) string { return insideWords(s, "\ufe0f") },
		"struck through":   func(s string) string { return insideWords(s, "\u0336") },
		"Hangul filler":    func(s string) string { return insideWords(s, "\u3164") },
		"bold":             func(s string) string { return "**" + s + "**" },
		"emphasis around":  func(s string) string { return "really_" + s + "_really" },
		"emphasis inside":  func(s string) string { return insideWords(s, "**") },
		"escape inside":    func(s string) string { return insideWords(s, `\_`) },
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
