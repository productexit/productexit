package models

import (
	"fmt"
	"strconv"
	"time"

	"github.com/google/uuid"
)

// Sale visibility, chosen by the seller when a deal completes. Hidden sales
// appear nowhere public and their pages are noindex.
const (
	SaleFull      = "full"      // name and exact price
	SaleAnonymous = "anonymous" // category, price band and multiple only
	SaleHidden    = "hidden"
)

// SaleVisibilities lists every choice.
var SaleVisibilities = []string{SaleFull, SaleAnonymous, SaleHidden}

// SoldMinSample is how many public sales a category needs before its medians
// are shown on /sold and used by the valuation model.
const SoldMinSample = 5

// SoldBadgeKinds are the verifications shown on a sold listing.
var SoldBadgeKinds = []string{"revenue", "code_scan", "domain"}

// SoldSale is a completed sale as the public sees it.
type SoldSale struct {
	ID         uuid.UUID `json:"id"`
	Visibility string    `json:"visibility"` // full | anonymous
	// Name and PriceCents are set only for a full sale.
	Name       *string `json:"name"`
	PriceCents *int64  `json:"priceCents"`
	Currency   string  `json:"currency"`
	// AssetType words the sale on the server; it is not part of the response.
	AssetType     string `json:"-"`
	Category      string `json:"category"`
	CategoryLabel string `json:"categoryLabel"`
	BusinessModel string `json:"businessModel"`
	MRRBand       string `json:"mrrBand"`
	PriceBand     string `json:"priceBand"`
	// MultipleX100 is the price over annual revenue, in hundredths: 320 is 3.20x.
	// Null when the business had no revenue at completion.
	MultipleX100 *int      `json:"multipleX100"`
	DaysToSell   *int      `json:"daysToSell"`
	CompletedOn  time.Time `json:"completedOn"`
	Badges       []string  `json:"badges"`
}

// SoldCategoryStats are one category's public aggregates. The medians are
// null until the category has SoldMinSample sales.
type SoldCategoryStats struct {
	Category           string `json:"category"`
	Label              string `json:"label"`
	SampleSize         int    `json:"sampleSize"`
	MedianMultipleX100 *int   `json:"medianMultipleX100"`
	MedianDaysToSell   *int   `json:"medianDaysToSell"`
}

// CaseStudyQuote is a quote from one party, shown on a success story.
type CaseStudyQuote struct {
	Text   string `json:"text"`
	Author string `json:"author"`
	Role   string `json:"role"`
}

// CaseStudyEvent is one milestone in a success story's timeline.
type CaseStudyEvent struct {
	At    time.Time `json:"at"`
	Label string    `json:"label"`
}

// CaseStudy is a success story about one completed deal.
type CaseStudy struct {
	ID           uuid.UUID        `json:"id"`
	DealID       uuid.UUID        `json:"dealId"`
	DealRef      string           `json:"dealRef"`
	Headline     string           `json:"headline"`
	Summary      string           `json:"summary"`
	Quotes       []CaseStudyQuote `json:"quotes"`
	Timeline     []CaseStudyEvent `json:"timeline"`
	MultipleX100 *int             `json:"multipleX100"`
	PublishedAt  *time.Time       `json:"publishedAt"`
	// Sale is the public view of the deal. Its visibility rules apply here too.
	Sale SoldSale `json:"sale"`
	// Consent is each party's consent, as recorded on the deal.
	SellerConsent bool `json:"sellerConsent"`
	BuyerConsent  bool `json:"buyerConsent"`
}

// caseStudyEventLabels maps the deal events a success story shows.
var caseStudyEventLabels = map[string]string{
	EventDealOpened:         "Deal opened",
	EventAgreementsComplete: "Agreements signed",
	EventFunded:             "Funds secured in escrow",
	EventInspectionStarted:  "Handover and inspection started",
	EventEscrowReleased:     "Sale completed",
}

// CaseStudyEventKinds are the deal event kinds copied into a timeline.
func CaseStudyEventKinds() []string {
	out := make([]string, 0, len(caseStudyEventLabels))
	for k := range caseStudyEventLabels {
		out = append(out, k)
	}
	return out
}

// CaseStudyEventLabel is the timeline text for a deal event kind, or "" when
// the kind is not part of a timeline.
func CaseStudyEventLabel(kind string) string { return caseStudyEventLabels[kind] }

// MRRBandNotShown stands in for the band of a sale with no MRR to report (a
// social channel), which is not the same as pre-revenue.
const MRRBandNotShown = "Not shown"

// MRRBand describes a monthly recurring revenue figure, in currency, as a range.
func MRRBand(mrrCents *int64, currency string) string {
	if mrrCents == nil || *mrrCents <= 0 {
		return "Pre-revenue"
	}
	return bandLabel(*mrrCents, mrrBands, currency, "/month")
}

// PriceBand describes a sale price, in currency, as a range.
func PriceBand(priceCents int64, currency string) string {
	return bandLabel(priceCents, priceBands, currency, "")
}

// MultipleX100 is price over annual revenue (MRR x 12), in hundredths. It
// returns nil without revenue.
func MultipleX100(priceCents int64, mrrCents *int64) *int {
	if mrrCents == nil || *mrrCents <= 0 || priceCents <= 0 {
		return nil
	}
	annual := float64(*mrrCents) * 12
	v := int(float64(priceCents)*100/annual + 0.5)
	return &v
}

var (
	mrrBands   = []int64{100_000, 500_000, 1_000_000, 2_500_000, 5_000_000} // $1k, $5k, $10k, $25k, $50k
	priceBands = []int64{5_000_000, 10_000_000, 25_000_000, 50_000_000, 100_000_000}
)

// bandLabel names the range v falls in: "$50k–$100k", "EUR 50k–EUR 100k".
func bandLabel(v int64, bounds []int64, currency, suffix string) string {
	prefix := "$"
	if currency != "USD" {
		prefix = currency + " "
	}
	money := func(cents int64) string { return prefix + shortMoney(cents) }
	lo := int64(0)
	for _, hi := range bounds {
		if v < hi {
			if lo == 0 {
				return "Under " + money(hi) + suffix
			}
			return money(lo) + "–" + money(hi) + suffix
		}
		lo = hi
	}
	return money(lo) + "+" + suffix
}

// shortMoney formats cents as a short whole figure: 50k, 1M.
func shortMoney(cents int64) string {
	d := cents / 100
	switch {
	case d >= 1_000_000 && d%1_000_000 == 0:
		return fmt.Sprintf("%dM", d/1_000_000)
	case d >= 1_000 && d%1_000 == 0:
		return fmt.Sprintf("%dk", d/1_000)
	default:
		return strconv.FormatInt(d, 10)
	}
}
