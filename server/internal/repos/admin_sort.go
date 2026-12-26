package repos

import (
	"encoding/base64"
	"strconv"
	"strings"
)

// AdminSort orders a staff table by one of its columns. The zero value keeps
// the table's own order.
type AdminSort struct {
	Column string
	Desc   bool
}

// The SQL each sortable column orders by. Only these fixed expressions reach a
// query, never the name from the request.
var (
	adminUserSorts = map[string]string{
		"name":     "lower(display_name)",
		"email":    "lower(email)",
		"joined":   "created_at",
		"identity": "array_position(ARRAY['verified', 'pending', 'rejected', 'unverified'], kyc_status)",
		"status":   "(suspended_at IS NOT NULL)",
	}
	adminListingSorts = map[string]string{
		"name":   "lower(p.name)",
		"seller": "lower(u.display_name)",
		// The order a listing moves through them, as in the status filter.
		"status": `array_position(ARRAY['draft', 'pending_review', 'published', 'under_offer', 'ended', 'sold',
			'withdrawn', 'removed'], l.status)`,
		// The asking price the table shows, in euros so currencies compare. No rate is NULL.
		"price": `(l.asking_price_cents::numeric / CASE WHEN l.currency = 'EUR' THEN 1::numeric
			ELSE (SELECT fr.rate_numeric FROM fx_rates fr WHERE fr.base = 'EUR' AND fr.quote = l.currency) END)`,
		"offers": "(SELECT count(*) FROM offers o WHERE o.listing_id = l.id)",
		"flags":  "(SELECT count(*) FROM listing_flags f WHERE f.listing_id = l.id AND f.status = 'open')",
	}
)

// ValidAdminUserSort reports whether the accounts table can sort by column.
func ValidAdminUserSort(column string) bool { return adminUserSorts[column] != "" }

// ValidAdminListingSort reports whether the listings table can sort by column.
func ValidAdminListingSort(column string) bool { return adminListingSorts[column] != "" }

// orderBy is the ORDER BY list for s: its column, blanks last either way, then
// the tiebreaker. Without a known column it is the tiebreaker alone.
func (s AdminSort) orderBy(columns map[string]string, tiebreaker string) string {
	expr := columns[s.Column]
	if expr == "" {
		return tiebreaker
	}
	dir := "ASC"
	if s.Desc {
		dir = "DESC"
	}
	return expr + " " + dir + " NULLS LAST, " + tiebreaker
}

const offsetCursorPrefix = "offset|"

// A sorted table pages by position: counts and statuses change while someone
// reads, so there is no stable key to continue from.
func encodeOffsetCursor(offset int) string {
	return base64.RawURLEncoding.EncodeToString([]byte(offsetCursorPrefix + strconv.Itoa(offset)))
}

// decodeOffsetCursor returns 0, the first page, for anything it didn't make.
func decodeOffsetCursor(c string) int {
	raw, err := base64.RawURLEncoding.DecodeString(c)
	if err != nil {
		return 0
	}
	digits, ok := strings.CutPrefix(string(raw), offsetCursorPrefix)
	if !ok {
		return 0
	}
	n, err := strconv.ParseInt(digits, 10, 32)
	if err != nil || n < 0 {
		return 0
	}
	return int(n)
}
