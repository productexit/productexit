package fx

import (
	"strings"
	"testing"
	"time"
)

var day = time.Date(2026, 11, 24, 0, 0, 0, 0, time.UTC)

func rates(t *testing.T) Rates {
	t.Helper()
	r, err := New(day, map[string]string{"USD": "1.0800", "GBP": "0.8600", "AUD": "1.6500"})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestConvertIsExactAndRoundsHalfUp(t *testing.T) {
	r := rates(t)
	cases := []struct {
		cents    int64
		from, to string
		want     int64
	}{
		{10_000, "EUR", "USD", 10_800}, // $100.00 → 108.00 USD
		{10_000, "USD", "EUR", 9_259},  // 100 / 1.08 = 92.5925… → 9259
		{50_000_000, "EUR", "GBP", 43_000_000},
		{1, "USD", "EUR", 1}, // 0.0092… rounds to 0.01
		{0, "USD", "GBP", 0},
		{10_000, "USD", "USD", 10_000}, // identity
	}
	for _, c := range cases {
		got, ok := r.Convert(c.cents, c.from, c.to)
		if !ok || got != c.want {
			t.Errorf("Convert(%d, %s→%s) = %d, %v; want %d", c.cents, c.from, c.to, got, ok, c.want)
		}
	}
}

func TestBoundsRoundInTheListingsFavour(t *testing.T) {
	r := rates(t)
	// $100 in EUR is 92.5925…: a lower bound rounds up, an upper bound rounds down.
	if got, _ := r.ConvertCeil(10_000, "EUR", "USD"); got != 10_800 {
		t.Errorf("ceil = %d", got)
	}
	if got, _ := r.ConvertCeil(10_000, "USD", "EUR"); got != 9_260 {
		t.Errorf("ceil USD→EUR = %d, want 9260", got)
	}
	if got, _ := r.ConvertFloor(10_000, "USD", "EUR"); got != 9_259 {
		t.Errorf("floor USD→EUR = %d, want 9259", got)
	}
}

func TestMissingOrNegativeIsNotConverted(t *testing.T) {
	r := rates(t)
	if _, ok := r.Convert(100, "USD", "JPY"); ok {
		t.Error("JPY is not loaded, so it must not convert")
	}
	if _, ok := r.Convert(-1, "EUR", "USD"); ok {
		t.Error("negative amounts must not convert")
	}
	var zero Rates
	if zero.Has("EUR") {
		t.Error("the zero snapshot has no rates")
	}
}

func TestNewNormalisesCodeCase(t *testing.T) {
	r, err := New(day, map[string]string{"usd": "1.08"})
	if err != nil || !r.Has("USD") {
		t.Fatalf("lower-case code: has USD = %v, err = %v", r.Has("USD"), err)
	}
}

func TestNewRejectsBadRates(t *testing.T) {
	for _, q := range []map[string]string{
		{"USDX": "1"},    // not three letters
		{"EUR": "1"},     // the base cannot be quoted
		{"GBP": "0"},     // not positive
		{"GBP": "NaN"},   // not a number
		{"GBP": "1.2.3"}, // not a number
	} {
		if _, err := New(day, q); err == nil {
			t.Errorf("New(%v) should fail", q)
		}
	}
}

const feed = `<?xml version="1.0" encoding="UTF-8"?>
<gesmes:Envelope xmlns:gesmes="http://www.gesmes.org/xml/2002-08-01" xmlns="http://www.ecb.int/vocabulary/2002-08-01/eurofxref">
<gesmes:subject>Reference rates</gesmes:subject>
<Cube>
<Cube time='2026-11-24'>
<Cube currency='USD' rate='1.0800'/>
<Cube currency='GBP' rate='0.8600'/>
<Cube currency='AUD' rate='1.6500'/>
</Cube>
</Cube>
</gesmes:Envelope>`

func TestParseECB(t *testing.T) {
	feedOut, err := ParseECB(strings.NewReader(feed))
	if err != nil {
		t.Fatal(err)
	}
	if !feedOut.AsOf.Equal(day) {
		t.Errorf("as of = %v", feedOut.AsOf)
	}
	if feedOut.Quotes["USD"] != "1.0800" || len(feedOut.Quotes) != 3 {
		t.Errorf("quotes = %v", feedOut.Quotes)
	}
}

func TestParseECBRejectsEmptyAndBadFeeds(t *testing.T) {
	for name, body := range map[string]string{
		"empty":    `<Envelope></Envelope>`,
		"bad date": `<Envelope><Cube><Cube time="yesterday"><Cube currency="USD" rate="1"/></Cube></Cube></Envelope>`,
		"bad rate": `<Envelope><Cube><Cube time="2026-11-24"><Cube currency="USD" rate="x"/></Cube></Cube></Envelope>`,
		"not xml":  `<<`,
	} {
		if _, err := ParseECB(strings.NewReader(body)); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}
