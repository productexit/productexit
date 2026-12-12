package httpserver

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"time"
)

// noStore keeps authenticated JSON out of shared and browser caches (epic 27.2).
// Put it on the RequireAuth group.
func noStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

// setImageHeaders is the common header set for user-uploaded images served
// inline (avatars, logos, gallery images). Their type comes from sniffing the
// bytes, never from the file name, and nosniff stops the browser second-guessing it.
func setImageHeaders(w http.ResponseWriter, contentType, cacheControl, filename string) {
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", cacheControl)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Disposition", "inline; filename=\""+filename+"\"")
}

// serveImage writes a public image loaded from object storage. modtime is
// zero, so conditional requests follow Cache-Control rather than a file clock.
func serveImage(w http.ResponseWriter, r *http.Request, body []byte, contentType, cacheControl, filename string) {
	setImageHeaders(w, contentType, cacheControl, filename)
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(body))
}

// cspLogEvery samples violation reports: one in this many is logged in full.
// Every report still counts against the rate limit.
const cspLogEvery = 10

var cspSeen atomic.Uint64

const maxCSPReport = 16 << 10

// cspReport receives Content-Security-Policy-Report-Only violations
// (epic 27.1). It accepts the legacy application/csp-report body and the
// Reporting API's application/reports+json array, answers 204 either way,
// and logs a sample. URLs are reduced to origin and path, so query strings
// (reset and verification tokens) never reach the logs.
func (h *handlers) cspReport(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxCSPReport))
	if err != nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	n := cspSeen.Add(1)
	if n%cspLogEvery != 1 {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	for _, rep := range parseCSPReports(body) {
		h.deps.Logger.InfoContext(r.Context(), "csp violation",
			"directive", rep.directive,
			"blocked", rep.blocked,
			"document", rep.document,
			"disposition", rep.disposition,
		)
	}
	w.WriteHeader(http.StatusNoContent)
}

type cspViolation struct {
	directive, blocked, document, disposition string
}

func parseCSPReports(body []byte) []cspViolation {
	// Values are any: line-number, column-number and status-code are numbers.
	var legacy struct {
		Report map[string]any `json:"csp-report"`
	}
	var modern []struct {
		Type string         `json:"type"`
		URL  string         `json:"url"`
		Body map[string]any `json:"body"`
	}
	var out []cspViolation
	if json.Unmarshal(body, &legacy) == nil && legacy.Report != nil {
		directive := asString(legacy.Report["effective-directive"])
		if directive == "" {
			// Older browsers send only this one, followed by the whole source
			// list. Keep the name: the sources can hold URLs.
			directive, _, _ = strings.Cut(strings.TrimSpace(asString(legacy.Report["violated-directive"])), " ")
		}
		out = append(out, cspViolation{
			directive:   directive,
			blocked:     scrubURL(asString(legacy.Report["blocked-uri"])),
			document:    scrubURL(asString(legacy.Report["document-uri"])),
			disposition: asString(legacy.Report["disposition"]),
		})
		return out
	}
	if json.Unmarshal(body, &modern) == nil {
		for _, m := range modern {
			if m.Type != "csp-violation" {
				continue
			}
			out = append(out, cspViolation{
				directive:   asString(m.Body["effectiveDirective"]),
				blocked:     scrubURL(asString(m.Body["blockedURL"])),
				document:    scrubURL(m.URL),
				disposition: asString(m.Body["disposition"]),
			})
		}
	}
	return out
}

func asString(v any) string {
	s, _ := v.(string)
	return s
}

// scrubURL keeps scheme, host and path for web URLs. Query and fragment are
// dropped. Browser keywords and inert schemes (data:, blob:) are kept as the
// scheme alone. Anything else is dropped, so a report never carries a URL the
// browser tried to run.
func scrubURL(raw string) string {
	switch raw {
	case "":
		return ""
	case "inline", "eval", "self":
		return raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" {
		return ""
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https", "ws", "wss":
		return strings.ToLower(u.Scheme) + "://" + u.Host + strings.TrimSuffix(u.Path, "/")
	case "data", "blob":
		return strings.ToLower(u.Scheme) + ":"
	default:
		return ""
	}
}
