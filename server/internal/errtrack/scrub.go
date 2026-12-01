package errtrack

import (
	"net/url"
	"regexp"
	"strings"
	"unicode"
)

// Nothing leaves the process without passing through Scrub. It removes email
// addresses, credentials, signed and single-use tokens, query strings, IP
// addresses and quoted user input from free text. It errs towards removing too
// much: an error report is for finding the failing code, not reading the data.

const (
	redacted      = "[redacted]"
	maxMessageLen = 1000
	// A quoted string longer than this, or one holding spaces or address
	// characters, is treated as user input.
	maxQuotedLen = 40
)

type rule struct {
	re   *regexp.Regexp
	repl string
}

var urlPattern = regexp.MustCompile(`[a-zA-Z][a-zA-Z0-9+.\-]*://[^\s"'<>` + "`" + `]+`)

// secretPaths are path segments that are credentials in themselves.
var secretPaths = []rule{
	{regexp.MustCompile(`(/webhooks/escrowcom/)[^/\s"'?#]+`), "${1}{token}"},
	{regexp.MustCompile(`(^|[\s"'=(]|://[^/\s"']+)(/r/)[A-Za-z0-9]{8}\b`), "${1}${2}{code}"},
}

var textRules = []rule{
	// The query string or fragment of a path that isn't a full URL.
	{regexp.MustCompile(`(/[^\s"'?#]*)[?#][^\s"']*`), "${1}"},
	// A bare query string ("token=…&share=…").
	{regexp.MustCompile(`\?[A-Za-z0-9_\-]+=[^\s"']*`), ""},
	{regexp.MustCompile(`(?i)\b(authorization|set-cookie|cookie|x-proxy-secret)(["']?\s*[:=]\s*)[^\r\n]+`), "${1}${2}" + redacted},
	{regexp.MustCompile(`(?i)\b(bearer|basic)\s+[A-Za-z0-9._~+/=\-]{6,}`), "${1} " + redacted},
	{regexp.MustCompile(`(?i)\b([A-Za-z0-9_\-]*(?:token|secret|password|passwd|api[_\-]?key|signature|share|session[_\-]?id)[A-Za-z0-9_\-]*)(["']?\s*[:=]\s*["']?)[^\s"'&,;)}\]]+`),
		"${1}${2}" + redacted},
	// PostgreSQL quotes the offending values: Key (email)=(someone) already exists.
	{regexp.MustCompile(`\)=\([^)]*\)`), ")=(" + redacted + ")"},
	{regexp.MustCompile(`[A-Za-z0-9._%+\-']+(?:@|%40)[A-Za-z0-9\-]+(?:\.[A-Za-z0-9\-]+)+`), "[email]"},
	// JSON Web Tokens.
	{regexp.MustCompile(`eyJ[A-Za-z0-9_\-]+\.[A-Za-z0-9_\-]+\.[A-Za-z0-9_\-]*`), "[token]"},
	// Provider keys by their prefixes.
	{regexp.MustCompile(`\b(?:sk|rk|pk|whsec|ghp|gho|ghu|ghs|ghr|github_pat|pdl)_[A-Za-z0-9_]{8,}`), redacted},
	{regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}\b`), "[ip]"},
	{regexp.MustCompile(`\b(?:[0-9a-fA-F]{1,4}:){3,7}[0-9a-fA-F]{1,4}\b|\b(?:[0-9a-fA-F]{1,4}:){1,6}:(?:[0-9a-fA-F]{1,4}(?::[0-9a-fA-F]{1,4}){0,5})?`), "[ip]"},
}

var (
	quotedPattern = regexp.MustCompile(`"[^"\n]*"`)
	uuidPattern   = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	opaquePattern = regexp.MustCompile(`[A-Za-z0-9_\-]{24,}`)
)

// Scrub returns s without personal data or secrets, cut to a bounded length.
func Scrub(s string) string {
	if s == "" {
		return ""
	}
	// Bound the work on a huge message before running the patterns over it.
	if len(s) > 4*maxMessageLen {
		s = s[:4*maxMessageLen]
	}
	for _, r := range secretPaths {
		s = r.re.ReplaceAllString(s, r.repl)
	}
	s = urlPattern.ReplaceAllStringFunc(s, scrubURL)
	for _, r := range textRules {
		s = r.re.ReplaceAllString(s, r.repl)
	}
	s = quotedPattern.ReplaceAllStringFunc(s, func(q string) string {
		inner := q[1 : len(q)-1]
		// net/url quotes the address in its errors; it was scrubbed above.
		if strings.Contains(inner, "://") && !strings.ContainsAny(inner, " \t@<>{}") {
			return q
		}
		if len(inner) > maxQuotedLen || strings.ContainsAny(inner, " \t@<>{}") {
			return `"[quoted]"`
		}
		return q
	})
	s = opaquePattern.ReplaceAllStringFunc(s, func(v string) string {
		if looksSecret(v) {
			return redacted
		}
		return v
	})
	if len(s) > maxMessageLen {
		s = strings.ToValidUTF8(s[:maxMessageLen], "") + "…"
	}
	return s
}

// scrubURL keeps the scheme, host and path: no user, query or fragment.
func scrubURL(raw string) string {
	trail := ""
	for raw != "" && strings.ContainsRune(`.,:;)]}`, rune(raw[len(raw)-1])) {
		trail = raw[len(raw)-1:] + trail
		raw = raw[:len(raw)-1]
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "[url]" + trail
	}
	path, err := url.PathUnescape(u.EscapedPath())
	if err != nil {
		path = ""
	}
	return u.Scheme + "://" + u.Host + path + trail
}

// looksSecret says whether a long run of token characters is a credential
// rather than an identifier. UUIDs are record ids and are kept.
func looksSecret(v string) bool {
	if uuidPattern.MatchString(v) {
		return false
	}
	var digit, upper, lower bool
	for _, r := range v {
		switch {
		case unicode.IsDigit(r):
			digit = true
		case unicode.IsUpper(r):
			upper = true
		case unicode.IsLower(r):
			lower = true
		}
	}
	return digit || (len(v) >= 32 && upper && lower)
}
