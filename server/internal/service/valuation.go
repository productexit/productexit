package service

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"net/mail"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/emailtpl"
	"github.com/productexit/productexit/server/internal/mailer"
	"github.com/productexit/productexit/server/internal/metrics"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/saasmetrics"
	"github.com/productexit/productexit/server/internal/safego"
	"github.com/productexit/productexit/server/internal/valuation"
)

const coefficientsTTL = time.Minute

// ValuationService runs the valuation model and captures leads.
type ValuationService struct {
	pool   *pgxpool.Pool
	mailer *mailer.Mailer
	origin string

	mu       sync.Mutex
	coeffs   valuation.Coefficients
	loadedAt time.Time
	mailWG   sync.WaitGroup // in-flight report emails (tests wait on it)
}

// NewValuationService creates a ValuationService. m may be nil: reports are then not emailed.
func NewValuationService(pool *pgxpool.Pool, m *mailer.Mailer, publicOrigin string) *ValuationService {
	return &ValuationService{pool: pool, mailer: m, origin: strings.TrimRight(publicOrigin, "/")}
}

// coefficients reads platform_settings.valuation_model, cached for a minute.
// A missing or unreadable setting falls back to the defaults.
func (s *ValuationService) coefficients(ctx context.Context) valuation.Coefficients {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.loadedAt.IsZero() && time.Since(s.loadedAt) < coefficientsTTL {
		return s.coeffs
	}
	var raw []byte
	c := valuation.DefaultCoefficients()
	if err := s.pool.QueryRow(ctx, `SELECT value FROM platform_settings WHERE key = 'valuation_model'`).Scan(&raw); err == nil {
		parsed, perr := valuation.ParseCoefficients(raw)
		if perr != nil {
			slog.ErrorContext(ctx, "platform_settings.valuation_model is not valid; using defaults", "err", perr)
		} else {
			c = parsed
		}
	}
	s.coeffs, s.loadedAt = c, time.Now()
	return c
}

// Calculate validates the inputs and values the business.
func (s *ValuationService) Calculate(ctx context.Context, in valuation.Inputs) (valuation.Result, error) {
	in.Category = strings.TrimSpace(in.Category)
	if in.Category != "" && !models.Valid(in.Category, models.Categories) {
		return valuation.Result{}, apierr.Validation("Choose one of the listed categories.")
	}
	if err := in.Validate(); err != nil {
		return valuation.Result{}, apierr.Validation(err.Error() + ".")
	}
	return valuation.ModelV1(s.coefficientsFor(ctx, in.Category), in), nil
}

// CaptureLead stores the visitor's email with what they entered and emails the
// report. The calculation is repeated here so a lead can't carry a made-up result.
func (s *ValuationService) CaptureLead(ctx context.Context, email string, in valuation.Inputs, consentMarketing bool) (valuation.Result, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if _, err := mail.ParseAddress(email); err != nil || !strings.Contains(email, "@") || len(email) > 254 {
		return valuation.Result{}, apierr.Validation("Enter a valid email address.")
	}
	res, err := s.Calculate(ctx, in)
	if err != nil {
		return res, err
	}
	if err := repos.InsertValuationLead(ctx, s.pool, email, in, res, consentMarketing); err != nil {
		return res, err
	}
	s.sendReport(ctx, email, in, res)
	return res, nil
}

func (s *ValuationService) sendReport(ctx context.Context, email string, in valuation.Inputs, res valuation.Result) {
	if s.mailer == nil {
		return
	}
	ctx = context.WithoutCancel(ctx)
	data := ReportData(in, res, s.origin+"/valuation")
	s.mailWG.Add(1)
	safego.Go(ctx, "valuation report email", func() {
		defer s.mailWG.Done()
		if skip, err := skipSuppressed(ctx, s.pool, email, emailtpl.ValuationReport); err != nil {
			metrics.Fail(ctx, fmt.Errorf("valuation report email: %w", err))
			slog.ErrorContext(ctx, "valuation report email failed", "err", err)
			return
		} else if skip {
			logSkippedSuppressed(ctx, emailtpl.ValuationReport, uuid.Nil)
			return
		}
		subject, body, err := renderEmail(ctx, s.pool, emailtpl.ValuationReport, data)
		if err == nil {
			err = s.mailer.Send(ctx, email, subject, body)
		}
		if err != nil {
			metrics.Fail(ctx, fmt.Errorf("valuation report email: %w", err))
			slog.ErrorContext(ctx, "valuation report email failed", "err", err)
		}
	})
}

// Leads lists captured leads, newest first. Admin only: the handler checks.
func (s *ValuationService) Leads(ctx context.Context, limit, offset int) ([]models.ValuationLead, int, error) {
	if limit < 1 || limit > 200 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	return repos.ValuationLeads(ctx, s.pool, limit, offset)
}

// ReportData fills the valuation_report email.
func ReportData(in valuation.Inputs, res valuation.Result, url string) map[string]string {
	usd := func(c int64) string { return moneyText(c, "USD") }
	pct := func(bps int) string { return trimFloat(float64(bps)/100) + "%" }
	var inputs []string
	if in.MRRCents > 0 {
		inputs = append(inputs, "• Monthly recurring revenue: "+usd(in.MRRCents))
	}
	if in.TTMRevenueCents > 0 {
		inputs = append(inputs, "• Trailing 12-month revenue: "+usd(in.TTMRevenueCents))
	}
	inputs = append(inputs,
		"• 12-month growth: "+pct(in.GrowthBps),
		"• Monthly churn: "+pct(in.MonthlyChurnBps),
		"• Profit margin: "+pct(in.ProfitMarginBps),
		fmt.Sprintf("• Business age: %d months", in.AgeMonths),
		fmt.Sprintf("• Owner hours per week: %d", in.OwnerHours),
		"• Largest customer: "+pct(in.TopCustomerBps)+" of revenue",
	)
	if in.Category != "" {
		inputs = append(inputs, "• Category: "+models.CategoryLabel(in.Category))
	}
	if in.RevenueVerified {
		inputs = append(inputs, "• Revenue verified at the source: yes")
	}
	factors := make([]string, 0, len(res.Factors))
	for _, f := range res.Factors {
		sign := "+"
		if f.Delta < 0 {
			sign = "-"
		}
		factors = append(factors, fmt.Sprintf("• %s: %s%sx", f.Label, sign, trimFloat(math.Abs(f.Delta))))
	}
	if len(factors) == 0 {
		factors = append(factors, "• Nothing stood out: your figures sit at the typical multiple.")
	}
	profit := "n/a"
	if res.MultipleProfit != nil {
		profit = trimFloat(*res.MultipleProfit) + "x"
	}
	return map[string]string{
		"Inputs": strings.Join(inputs, "\n"), "Low": usd(res.LowCents), "Mid": usd(res.MidCents), "High": usd(res.HighCents),
		"Multiple": trimFloat(res.MultipleRevenue) + "x", "ProfitMultiple": profit,
		"Factors": strings.Join(factors, "\n"), "URL": url,
	}
}

// InputsFromMetrics maps a product's stored metrics to valuation inputs.
// Figures the product doesn't have are set to values that earn neither a
// bonus nor a penalty, so unknowns don't move the price. ok is false without
// any revenue.
func InputsFromMetrics(in saasmetrics.Input, category string, ageMonths int) (valuation.Inputs, bool) {
	last := in.Months
	if len(last) == 0 {
		return valuation.Inputs{}, false
	}
	cur := last[len(last)-1]
	v := valuation.Inputs{
		MRRCents: cur.MRRCents, AgeMonths: ageMonths, Category: category, RevenueVerified: cur.Connector,
		// Neutral defaults: inside the no-adjustment band of the default model.
		MonthlyChurnBps: 300, ProfitMarginBps: 2500, OwnerHours: 20, TopCustomerBps: 1500,
	}
	if ttm, _, ok := saasmetrics.TTMRevenue(in); ok {
		v.TTMRevenueCents = ttm
	}
	if v.MRRCents <= 0 && v.TTMRevenueCents <= 0 {
		return valuation.Inputs{}, false
	}
	for _, n := range []int{12, 6, 3} {
		if g, _, ok := saasmetrics.Growth(in, n); ok {
			// Annualise the compounded monthly rate.
			v.GrowthBps = int(math.Round((math.Pow(1+float64(g)/10000, 12) - 1) * 10000))
			break
		}
	}
	if c, _, ok := saasmetrics.GrossChurn(in); ok {
		v.MonthlyChurnBps = int(c)
	}
	if _, m, _, ok, okM := saasmetrics.AnnualProfit(in); ok && okM {
		v.ProfitMarginBps = int(m)
	}
	if top, _, _, ok := saasmetrics.Concentration(in); ok {
		v.TopCustomerBps = int(top)
	}
	return v, true
}

// SuggestedRange values a product from its stored metrics, verified figures
// first. It returns nil when the product has no revenue to value.
func (s *ValuationService) SuggestedRange(ctx context.Context, productID uuid.UUID) (*models.SuggestedRange, error) {
	series, err := repos.MetricSeries(ctx, s.pool, productID, time.Time{})
	if err != nil {
		return nil, err
	}
	category, age, err := repos.ProductValuationFacts(ctx, s.pool, productID)
	if err != nil {
		return nil, err
	}
	in, ok := InputsFromMetrics(series, category, age)
	if !ok {
		return nil, nil
	}
	res := valuation.ModelV1(s.coefficientsFor(ctx, in.Category), in)
	out := &models.SuggestedRange{LowCents: res.LowCents, MidCents: res.MidCents, HighCents: res.HighCents,
		Verified: in.RevenueVerified, Factors: make([]models.ValuationFactor, 0, len(res.Factors))}
	for _, f := range res.Factors {
		out.Factors = append(out.Factors, models.ValuationFactor{Label: f.Label, Delta: f.Delta})
	}
	return out, nil
}
