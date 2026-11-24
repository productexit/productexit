// Package valuation is Product Exit's "what is my SaaS worth?" model. ModelV1
// is a pure function: the same inputs and coefficients always give the same
// answer. Coefficients live in platform_settings.valuation_model so they can
// be tuned without a deploy.
//
// The model prices a business as a multiple of annual recurring revenue. A base
// multiple per category, taken from public small-business SaaS benchmarks
// (until enough Product Exit sales exist to replace them), is moved up or down
// by growth, churn, margin, age, owner workload, customer concentration and
// whether revenue is verified. The low and high figures are a fixed spread
// around the middle. It is an estimate, not financial advice.
package valuation

import (
	"encoding/json"
	"errors"
	"math"
	"sort"
)

// Version names the model that produced a result.
const Version = "v1"

// Inputs describe the business. Money is in cents.
type Inputs struct {
	TTMRevenueCents int64  `json:"ttmRevenueCents"`
	MRRCents        int64  `json:"mrrCents"`
	GrowthBps       int    `json:"growthBps"`       // year-over-year MRR growth; may be negative
	MonthlyChurnBps int    `json:"monthlyChurnBps"` // 0-10000
	ProfitMarginBps int    `json:"profitMarginBps"` // may be negative, at most 10000
	AgeMonths       int    `json:"ageMonths"`
	OwnerHours      int    `json:"ownerHoursPerWeek"`
	TopCustomerBps  int    `json:"topCustomerShareBps"` // 0-10000
	Category        string `json:"category"`
	RevenueVerified bool   `json:"revenueVerified"`
}

// Validate rejects inputs outside sane bounds.
// InvalidInput is a validation message written for the person who typed the
// inputs, so it reads as a sentence.
type InvalidInput string

func (e InvalidInput) Error() string { return string(e) }

func (in Inputs) Validate() error {
	const maxCents = 100_000_000_000_00 // $100 billion
	switch {
	case in.TTMRevenueCents < 0 || in.TTMRevenueCents > maxCents:
		return InvalidInput("Trailing 12-month revenue is out of range")
	case in.MRRCents < 0 || in.MRRCents > maxCents:
		return InvalidInput("Monthly recurring revenue is out of range")
	case in.MRRCents == 0 && in.TTMRevenueCents == 0:
		return InvalidInput("Enter your monthly recurring revenue or your trailing 12-month revenue")
	case in.GrowthBps < -10000 || in.GrowthBps > 1_000_000:
		return InvalidInput("Growth must be between -100% and 10,000%")
	case in.MonthlyChurnBps < 0 || in.MonthlyChurnBps > 10000:
		return InvalidInput("Monthly churn must be between 0% and 100%")
	case in.ProfitMarginBps < -100000 || in.ProfitMarginBps > 10000:
		return InvalidInput("Profit margin can't be above 100%")
	case in.AgeMonths < 0 || in.AgeMonths > 1200:
		return InvalidInput("Business age is out of range")
	case in.OwnerHours < 0 || in.OwnerHours > 168:
		return InvalidInput("Owner hours per week must be between 0 and 168")
	case in.TopCustomerBps < 0 || in.TopCustomerBps > 10000:
		return InvalidInput("Customer concentration must be between 0% and 100%")
	}
	return nil
}

// Coefficients tune ModelV1. Zero values in a stored override fall back to the defaults.
type Coefficients struct {
	// BaseMultiple is the multiple of annual revenue for a category without its own.
	BaseMultiple float64 `json:"baseMultiple"`
	// CategoryBase overrides BaseMultiple by category slug.
	CategoryBase map[string]float64 `json:"categoryBase"`
	// MinMultiple floors the final multiple.
	MinMultiple float64 `json:"minMultiple"`
	// SpreadLow and SpreadHigh set the low and high figure relative to the middle.
	SpreadLow  float64 `json:"spreadLow"`
	SpreadHigh float64 `json:"spreadHigh"`

	// GrowthPer100Pct is the multiple added per 100% of yearly growth,
	// bounded by GrowthMin and GrowthMax.
	GrowthPer100Pct float64 `json:"growthPer100Pct"`
	GrowthMin       float64 `json:"growthMin"`
	GrowthMax       float64 `json:"growthMax"`

	ChurnLowBps   int     `json:"churnLowBps"` // at or below: bonus
	ChurnLowBonus float64 `json:"churnLowBonus"`
	ChurnMidBps   int     `json:"churnMidBps"` // above: penalty
	ChurnMidPen   float64 `json:"churnMidPenalty"`
	ChurnHighBps  int     `json:"churnHighBps"` // above: larger penalty
	ChurnHighPen  float64 `json:"churnHighPenalty"`

	MarginHighBps  int     `json:"marginHighBps"`
	MarginHighBon  float64 `json:"marginHighBonus"`
	MarginLowBps   int     `json:"marginLowBps"`
	MarginLowPen   float64 `json:"marginLowPenalty"`
	AgeOldMonths   int     `json:"ageOldMonths"`
	AgeOldBonus    float64 `json:"ageOldBonus"`
	AgeYoungMonths int     `json:"ageYoungMonths"`
	AgeYoungPen    float64 `json:"ageYoungPenalty"`

	HoursLow      int     `json:"hoursLow"`
	HoursLowBonus float64 `json:"hoursLowBonus"`
	HoursHigh     int     `json:"hoursHigh"`
	HoursHighPen  float64 `json:"hoursHighPenalty"`

	ConcHighBps int     `json:"concentrationHighBps"`
	ConcHighPen float64 `json:"concentrationHighPenalty"`
	ConcMidBps  int     `json:"concentrationMidBps"`
	ConcMidPen  float64 `json:"concentrationMidPenalty"`
	ConcLowBps  int     `json:"concentrationLowBps"`
	ConcLowBon  float64 `json:"concentrationLowBonus"`

	VerifiedBonus float64 `json:"verifiedBonus"`
}

// DefaultCoefficients are the benchmark-based starting point: small SaaS
// businesses typically trade between about 2x and 5x annual revenue.
func DefaultCoefficients() Coefficients {
	return Coefficients{
		BaseMultiple: 3.0,
		CategoryBase: map[string]float64{
			"developer_tools": 3.4, "security": 3.6, "finance": 3.4, "healthcare": 3.3,
			"productivity": 3.1, "marketing": 2.9, "ecommerce": 2.7, "education": 2.6,
			"media": 2.3, "other": 2.8,
		},
		MinMultiple: 0.5, SpreadLow: 0.8, SpreadHigh: 1.25,
		GrowthPer100Pct: 0.6, GrowthMin: -0.6, GrowthMax: 1.2,
		ChurnLowBps: 200, ChurnLowBonus: 0.4, ChurnMidBps: 500, ChurnMidPen: 0.4, ChurnHighBps: 800, ChurnHighPen: 0.9,
		MarginHighBps: 4000, MarginHighBon: 0.4, MarginLowBps: 1000, MarginLowPen: 0.4,
		AgeOldMonths: 36, AgeOldBonus: 0.3, AgeYoungMonths: 12, AgeYoungPen: 0.3,
		HoursLow: 10, HoursLowBonus: 0.3, HoursHigh: 40, HoursHighPen: 0.4,
		ConcHighBps: 4000, ConcHighPen: 0.6, ConcMidBps: 2000, ConcMidPen: 0.25, ConcLowBps: 1000, ConcLowBon: 0.1,
		VerifiedBonus: 0.2,
	}
}

// ParseCoefficients overlays a stored JSON override on the defaults. Empty or
// "{}" keeps the defaults; fields left out keep their default.
func ParseCoefficients(raw []byte) (Coefficients, error) {
	c := DefaultCoefficients()
	if len(raw) == 0 {
		return c, nil
	}
	if err := json.Unmarshal(raw, &c); err != nil {
		return DefaultCoefficients(), err
	}
	if c.BaseMultiple <= 0 || c.SpreadLow <= 0 || c.SpreadHigh < c.SpreadLow {
		return DefaultCoefficients(), errors.New("valuation_model has an invalid multiple or spread")
	}
	return c, nil
}

// Factor is one adjustment to the multiple.
type Factor struct {
	Label string  `json:"label"`
	Delta float64 `json:"delta"` // added to the multiple of annual revenue
}

// Result is a valuation.
type Result struct {
	Version   string `json:"version"`
	LowCents  int64  `json:"lowCents"`
	MidCents  int64  `json:"midCents"`
	HighCents int64  `json:"highCents"`
	// MultipleRevenue and MultipleProfit are the middle value over annual
	// revenue and annual profit. MultipleProfit is nil when profit isn't positive.
	MultipleRevenue float64  `json:"multipleRevenue"`
	MultipleProfit  *float64 `json:"multipleProfit"`
	BaseMultiple    float64  `json:"baseMultiple"`
	// Factors are the adjustments that moved the multiple most, largest first.
	Factors []Factor `json:"factors"`
}

const maxFactors = 5

func round2(f float64) float64 { return math.Round(f*100) / 100 }

// ModelV1 values a business. Inputs should be validated first.
func ModelV1(c Coefficients, in Inputs) Result {
	annual := in.MRRCents * 12
	if annual <= 0 {
		annual = in.TTMRevenueCents
	}
	base := c.BaseMultiple
	if b, ok := c.CategoryBase[in.Category]; ok && b > 0 {
		base = b
	}

	var factors []Factor
	add := func(label string, delta float64) {
		if delta = round2(delta); delta != 0 {
			factors = append(factors, Factor{Label: label, Delta: delta})
		}
	}

	growth := float64(in.GrowthBps) / 10000 * c.GrowthPer100Pct
	growth = math.Min(math.Max(growth, c.GrowthMin), c.GrowthMax)
	switch {
	case growth > 0:
		add("Strong growth", growth)
	case growth < 0:
		add("Shrinking revenue", growth)
	}

	switch {
	case in.MonthlyChurnBps <= c.ChurnLowBps:
		add("Low churn", c.ChurnLowBonus)
	case in.MonthlyChurnBps > c.ChurnHighBps:
		add("High churn", -c.ChurnHighPen)
	case in.MonthlyChurnBps > c.ChurnMidBps:
		add("Elevated churn", -c.ChurnMidPen)
	}

	switch {
	case in.ProfitMarginBps >= c.MarginHighBps:
		add("High profit margin", c.MarginHighBon)
	case in.ProfitMarginBps < c.MarginLowBps:
		add("Thin or negative margin", -c.MarginLowPen)
	}

	switch {
	case in.AgeMonths >= c.AgeOldMonths:
		add("Established business", c.AgeOldBonus)
	case in.AgeMonths < c.AgeYoungMonths:
		add("Young business", -c.AgeYoungPen)
	}

	switch {
	case in.OwnerHours <= c.HoursLow:
		add("Little owner time needed", c.HoursLowBonus)
	case in.OwnerHours > c.HoursHigh:
		add("Heavy owner workload", -c.HoursHighPen)
	}

	switch {
	case in.TopCustomerBps >= c.ConcHighBps:
		add("One customer is a large share of revenue", -c.ConcHighPen)
	case in.TopCustomerBps >= c.ConcMidBps:
		add("Some customer concentration", -c.ConcMidPen)
	case in.TopCustomerBps < c.ConcLowBps:
		add("Spread-out customers", c.ConcLowBon)
	}

	if in.RevenueVerified {
		add("Revenue verified at the source", c.VerifiedBonus)
	}

	multiple := base
	for _, f := range factors {
		multiple += f.Delta
	}
	if multiple < c.MinMultiple {
		multiple = c.MinMultiple
	}

	sort.SliceStable(factors, func(i, j int) bool { return math.Abs(factors[i].Delta) > math.Abs(factors[j].Delta) })
	if len(factors) > maxFactors {
		factors = factors[:maxFactors]
	}
	if factors == nil {
		factors = []Factor{}
	}

	mid := int64(math.Round(float64(annual) * multiple))
	res := Result{
		Version: Version, MidCents: mid,
		LowCents:        int64(math.Round(float64(mid) * c.SpreadLow)),
		HighCents:       int64(math.Round(float64(mid) * c.SpreadHigh)),
		MultipleRevenue: round2(multiple), BaseMultiple: round2(base), Factors: factors,
	}
	if profit := float64(in.TTMRevenueCents) * float64(in.ProfitMarginBps) / 10000; in.TTMRevenueCents > 0 && profit > 0 {
		m := round2(float64(mid) / profit)
		res.MultipleProfit = &m
	}
	return res
}
