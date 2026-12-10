package siteinfo

import (
	"net/http"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Info is what a page says about its product. Empty strings mean "not found".
type Info struct {
	Name         string
	Tagline      string
	Description  string
	Category     string // a models.Category value, or ""
	BillingModel string // a models.BillingModel value, or ""
	TechStack    []string
}

// Limits match the Studio's validation so a suggestion is always accepted.
const (
	maxName        = 80
	maxTagline     = 160
	maxDescription = 2000
	maxTech        = 12
)

type head struct {
	title string
	meta  map[string]string // lower-case name/property → content
	text  strings.Builder   // visible body text, for keyword guesses
	srcs  []string          // script src and link href
}

// Extract reads Info from a fetched page.
func Extract(p Page) Info {
	h := parse(p.HTML)
	name, rest := splitTitle(h.title)
	if v := h.meta["og:site_name"]; v != "" {
		name = v
	} else if v := h.meta["application-name"]; v != "" {
		name = v
	}
	if name == "" && p.URL != nil {
		name = nameFromHost(p.URL.Hostname())
	}

	desc := firstNonEmpty(h.meta["description"], h.meta["og:description"], h.meta["twitter:description"])
	tagline := rest
	if tagline == "" || strings.EqualFold(tagline, name) {
		tagline = firstSentence(desc)
	}

	corpus := strings.ToLower(strings.Join([]string{h.title, desc, h.meta["keywords"], h.text.String()}, " "))
	return Info{
		Name:         clip(name, maxName),
		Tagline:      clip(tagline, maxTagline),
		Description:  clip(desc, maxDescription),
		Category:     guessCategory(strings.ToLower(h.title+" "+desc+" "+h.meta["keywords"]), corpus),
		BillingModel: guessBilling(corpus),
		TechStack:    detectStack(p.Header, h, strings.ToLower(p.HTML)),
	}
}

func parse(doc string) *head {
	h := &head{meta: map[string]string{}}
	z := html.NewTokenizer(strings.NewReader(doc))
	var inTitle, skip bool
	for {
		switch z.Next() {
		case html.ErrorToken:
			return h
		case html.StartTagToken, html.SelfClosingTagToken:
			tok := z.Token()
			switch tok.DataAtom {
			case atom.Title:
				inTitle = h.title == ""
			case atom.Script, atom.Style, atom.Noscript, atom.Template, atom.Svg:
				skip = true
				if src := attr(tok, "src"); src != "" {
					h.srcs = append(h.srcs, src)
				}
			case atom.Link:
				h.srcs = append(h.srcs, attr(tok, "href"))
			case atom.Meta:
				key := strings.ToLower(firstNonEmpty(attr(tok, "property"), attr(tok, "name")))
				if content := clean(attr(tok, "content")); key != "" && content != "" {
					if _, seen := h.meta[key]; !seen {
						h.meta[key] = content
					}
				}
			}
		case html.EndTagToken:
			switch z.Token().DataAtom {
			case atom.Title:
				inTitle = false
			case atom.Script, atom.Style, atom.Noscript, atom.Template, atom.Svg:
				skip = false
			}
		case html.TextToken:
			if inTitle {
				h.title = clean(string(z.Text()))
			} else if !skip && h.text.Len() < 40_000 {
				h.text.WriteString(" ")
				h.text.Write(z.Text())
			}
		}
	}
}

func attr(t html.Token, key string) string {
	for _, a := range t.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

var space = regexp.MustCompile(`\s+`)

func clean(s string) string {
	return strings.TrimSpace(space.ReplaceAllString(html.UnescapeString(s), " "))
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

// splitTitle turns "Acme — Invoicing for freelancers" into its two halves.
// The shorter side is taken as the name, since marketing titles put the brand
// first or last but keep it short.
func splitTitle(title string) (name, rest string) {
	for _, sep := range []string{" | ", " — ", " – ", " - ", " · ", ": "} {
		if i := strings.Index(title, sep); i > 0 {
			a, b := strings.TrimSpace(title[:i]), strings.TrimSpace(title[i+len(sep):])
			if utf8.RuneCountInString(b) < utf8.RuneCountInString(a) {
				a, b = b, a
			}
			return a, b
		}
	}
	if utf8.RuneCountInString(title) <= 30 {
		return title, ""
	}
	return "", title
}

func nameFromHost(host string) string {
	host = strings.TrimPrefix(strings.ToLower(host), "www.")
	label, _, _ := strings.Cut(host, ".")
	if label == "" {
		return ""
	}
	r := []rune(label)
	r[0] = unicode.ToUpper(r[0])
	return string(r)
}

func firstSentence(s string) string {
	if i := strings.IndexAny(s, ".!?"); i > 0 && i < len(s)-1 {
		return s[:i+1]
	}
	return s
}

// clip shortens s to max runes, at a word boundary where possible.
func clip(s string, maxRunes int) string {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	r := []rune(s)[:maxRunes-1]
	cut := string(r)
	if i := strings.LastIndex(cut, " "); i > maxRunes/2 {
		cut = cut[:i]
	}
	return strings.TrimRight(cut, " ,;:-—–") + "…"
}

type rule struct {
	value string
	words []string
}

// Ordered: when scores tie, the earlier, more specific category wins.
var categoryRules = []rule{
	{"education", []string{"school", "university", "classroom", "student", "teacher", "edtech", "curriculum", "tutoring"}},
	{"government", []string{"government", "govtech", "public sector", "municipal", "civic", "federal agency"}},
	{"healthcare", []string{"clinic", "hospital", "patient", "hipaa", "dental", "medical", "healthcare", "health care", "pharmacy", "therapist", "veterinar"}},
	{"legal", []string{"law firm", "attorney", "lawyer", "legal ", "courts", "court date"}},
	{"real_estate", []string{"real estate", "landlord", "tenant", "mortgage", "realtor", "property management"}},
	{"finance", []string{"invoice", "invoicing", "payments", "accounting", "bookkeeping", "payroll", "banking", "expense", "finance", "fintech", " tax ", "taxes"}},
	{"insurance", []string{"insurance", "underwriting", "policyholder"}},
	{"hospitality", []string{"restaurant", "hotel", "reservation", "hospitality"}},
	{"food_and_beverage", []string{"brewery", "grocery", "food and beverage", "cafe"}},
	{"construction", []string{"contractor", "construction", "job site"}},
	{"ecommerce", []string{"shopify", "ecommerce", "e-commerce", "online store"}},
	{"retail", []string{"point of sale", "retail store"}},
	{"human_resources", []string{"human resources", "recruiting", "hiring", "onboarding", " hr "}},
	{"marketing", []string{"marketing", "seo", "newsletter", "email campaign", "crm", "social media", "conversion"}},
	{"media", []string{"podcast", "creator", "streaming", "short-form"}},
	{"security", []string{"security", "secrets", "vulnerability", "encryption", "soc 2"}},
	{"logistics", []string{"shipping", "freight", "logistics", "warehouse"}},
	{"agriculture", []string{"farm", "agriculture", "crop"}},
	{"energy", []string{"solar", "utility grid", "energy"}},
	{"manufacturing", []string{"manufacturing", "factory"}},
	{"nonprofit", []string{"nonprofit", "non-profit", "charity", "church"}},
	{"developer_tools", []string{"developer", " api", "sdk", " cli", "devops", "deploy", "github", "open source", "monitoring", " logs", "cron", "webhook", "uptime"}},
	{"productivity", []string{"workflow", "project management", "collaboration", "productivity", "scheduling", "helpdesk"}},
	{"professional_services", []string{"agency", "consulting", "proposal"}},
}

func score(text string, words []string) int {
	n := 0
	for _, w := range words {
		n += strings.Count(text, w)
	}
	return n
}

// guessCategory scores the page's headline text first, and only falls back
// to the full body if the headline says nothing.
func guessCategory(headline, corpus string) string {
	for _, text := range []string{" " + headline + " ", corpus} {
		best, bestScore := "", 0
		for _, r := range categoryRules {
			if s := score(text, r.words); s > bestScore {
				best, bestScore = r.value, s
			}
		}
		if best != "" {
			return best
		}
	}
	return ""
}

func guessBilling(corpus string) string {
	switch {
	case score(corpus, []string{"per seat", "per user", "/user", "/seat", "per member", "/member"}) > 0:
		return "seat_based"
	case score(corpus, []string{"pay as you go", "pay-as-you-go", "usage-based", "usage based", "per request", "per 1,000", "per 1000", "credits"}) > 0:
		return "usage_based"
	case score(corpus, []string{"/mo", "per month", "monthly", "/year", "per year", "subscription", "annual plan"}) > 0:
		return "subscription"
	}
	return ""
}

// detectStack looks for the fingerprints frameworks, hosts and SaaS tools
// leave in headers and markup. Only clear signals count.
func detectStack(hdr http.Header, h *head, lowerHTML string) []string {
	var out []string
	add := func(name string) {
		if !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	header := func(k string) string { return strings.ToLower(hdr.Get(k)) }
	srcs := strings.ToLower(strings.Join(h.srcs, " "))
	has := func(s string) bool { return strings.Contains(lowerHTML, s) }
	generator := strings.ToLower(h.meta["generator"])

	// Frameworks
	switch {
	case has("__next_data__") || strings.Contains(srcs, "/_next/") || strings.Contains(header("x-powered-by"), "next.js"):
		add("Next.js")
		add("React")
	case has("__nuxt") || strings.Contains(srcs, "/_nuxt/"):
		add("Nuxt")
		add("Vue")
	case has("__sveltekit") || strings.Contains(srcs, "/_app/immutable/"):
		add("SvelteKit")
	case has("__remixcontext") || has("__remix"):
		add("Remix")
		add("React")
	case strings.Contains(generator, "astro") || has("astro-island"):
		add("Astro")
	case has("ng-version="):
		add("Angular")
	case has("data-reactroot") || has("__react"):
		add("React")
	case has("data-v-app") || has("data-server-rendered"):
		add("Vue")
	}
	if has(`name="csrf-param" content="authenticity_token"`) || has("data-turbo-track") {
		add("Ruby on Rails")
	}
	if has("wire:id") || has("livewire") || strings.Contains(header("set-cookie"), "laravel_session") {
		add("Laravel")
	}
	if has("csrfmiddlewaretoken") || strings.Contains(header("set-cookie"), "csrftoken") {
		add("Django")
	}
	if p := header("x-powered-by"); strings.Contains(p, "express") {
		add("Express")
	} else if strings.Contains(p, "php") {
		add("PHP")
	}
	for gen, name := range map[string]string{"wordpress": "WordPress", "webflow": "Webflow", "framer": "Framer", "gatsby": "Gatsby", "hugo": "Hugo", "ghost": "Ghost", "docusaurus": "Docusaurus"} {
		if strings.Contains(generator, gen) {
			add(name)
		}
	}
	if has("tailwindcss") || has("--tw-") {
		add("Tailwind CSS")
	}

	// Hosting
	switch {
	case hdr.Get("X-Vercel-Id") != "" || strings.Contains(header("server"), "vercel"):
		add("Vercel")
	case hdr.Get("X-Nf-Request-Id") != "" || strings.Contains(header("server"), "netlify"):
		add("Netlify")
	case hdr.Get("Fly-Request-Id") != "":
		add("Fly.io")
	case strings.Contains(header("via"), "vegur") || strings.Contains(header("server"), "heroku"):
		add("Heroku")
	case hdr.Get("X-Render-Origin-Server") != "" || strings.Contains(header("server"), "render"):
		add("Render")
	case strings.Contains(header("server"), "railway"):
		add("Railway")
	}
	if hdr.Get("Cf-Ray") != "" {
		add("Cloudflare")
	}

	// Payments, analytics, support
	for needle, name := range map[string]string{
		"js.stripe.com": "Stripe", "cdn.paddle.com": "Paddle", "lemonsqueezy.com": "Lemon Squeezy",
		"dodopayments.com": "Dodo Payments",
		"plausible.io/js":  "Plausible", "posthog.com": "PostHog", "googletagmanager.com": "Google Analytics",
		"widget.intercom.io": "Intercom", "client.crisp.chat": "Crisp", "js.sentry-cdn.com": "Sentry",
		"supabase.co": "Supabase", "clerk.accounts.dev": "Clerk", "firebaseapp.com": "Firebase",
	} {
		if strings.Contains(srcs, needle) || has(needle) {
			add(name)
		}
	}
	// Map iteration order is random; keep the result stable.
	slices.SortStableFunc(out, func(a, b string) int { return stackRank(a) - stackRank(b) })
	if len(out) > maxTech {
		out = out[:maxTech]
	}
	return out
}

var stackOrder = []string{
	"Next.js", "Nuxt", "SvelteKit", "Remix", "Astro", "Angular", "React", "Vue", "Ruby on Rails", "Laravel", "Django",
	"Express", "PHP", "Gatsby", "Hugo", "Docusaurus", "WordPress", "Webflow", "Framer", "Ghost", "Tailwind CSS",
	"Vercel", "Netlify", "Fly.io", "Heroku", "Render", "Railway", "Cloudflare",
	"Supabase", "Firebase", "Clerk", "Stripe", "Paddle", "Lemon Squeezy", "Dodo Payments", "Plausible", "PostHog", "Google Analytics",
	"Sentry", "Intercom", "Crisp",
}

func stackRank(name string) int {
	if i := slices.Index(stackOrder, name); i >= 0 {
		return i
	}
	return len(stackOrder)
}
