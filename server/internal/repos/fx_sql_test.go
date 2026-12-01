package repos

import (
	"strings"
	"testing"
)

func TestPriceRangesSQLFiltersPerCurrency(t *testing.T) {
	var args []any
	arg := func(v any) string {
		args = append(args, v)
		return "$" + string(rune('0'+len(args)))
	}
	lo := int64(100)
	sql := priceRangesSQL(map[string]PriceBounds{"EUR": {Min: &lo}, "USD": {}}, arg)
	// Currencies are sorted, so the same filter always produces the same SQL.
	if !strings.HasPrefix(sql, "((l.currency = $1 AND") || !strings.Contains(sql, " OR (l.currency = $") {
		t.Errorf("unexpected SQL: %s", sql)
	}
	if len(args) != 3 || args[0] != "EUR" || args[1] != lo || args[2] != "USD" {
		t.Errorf("args = %v", args)
	}
	if got := priceRangesSQL(map[string]PriceBounds{}, arg); got != "FALSE" {
		t.Errorf("no ranges must match nothing, got %s", got)
	}
}
