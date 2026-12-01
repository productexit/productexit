package service

import (
	"context"
	"sort"
	"time"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/repos"
)

// KPIs is the admin dashboard. Money is per currency and never summed across currencies.
type KPIs struct {
	Window           string           `json:"window"`
	Since            time.Time        `json:"since"`
	GeneratedAt      time.Time        `json:"generatedAt"`
	Users            repos.KPIUsers   `json:"users"`
	ListingsByStatus []repos.KPICount `json:"listingsByStatus"`
	DealsByStatus    []repos.KPICount `json:"dealsByStatus"`
	GMV              []repos.KPIMoney `json:"gmv"`
	EscrowSecured    []repos.KPIMoney `json:"escrowSecured"`
	BillingRevenue   []repos.KPIMoney `json:"billingRevenue"`
	SuccessFees      []repos.KPIMoney `json:"successFees"`
	Outbox           repos.KPIOutbox  `json:"outbox"`
	Queues           QueueCounts      `json:"queues"`
}

// kpiWindows maps the window parameter to days.
var kpiWindows = map[string]int{"7d": 7, "30d": 30, "90d": 90}

// ParseKPIWindow returns the window name and its length; empty means 30d.
func ParseKPIWindow(s string) (string, time.Duration, error) {
	if s == "" {
		s = "30d"
	}
	days, ok := kpiWindows[s]
	if !ok {
		return "", 0, apierr.BadRequest("Window must be 7d, 30d or 90d.")
	}
	return s, time.Duration(days) * 24 * time.Hour, nil
}

// successFeeTotals applies each deal's fee rate to its price, rounded per deal
// exactly as the deal itself does, and totals per currency.
func successFeeTotals(groups []repos.KPIFeeGroup) []repos.KPIMoney {
	byCur := map[string]*repos.KPIMoney{}
	for _, g := range groups {
		m := byCur[g.Currency]
		if m == nil {
			m = &repos.KPIMoney{Currency: g.Currency}
			byCur[g.Currency] = m
		}
		m.Count += g.Count
		m.AmountCents += feeCents(g.AmountCents, g.FeeBps) * int64(g.Count)
	}
	out := make([]repos.KPIMoney, 0, len(byCur))
	for _, m := range byCur {
		out = append(out, *m)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Currency < out[j].Currency })
	return out
}

// KPIs builds the dashboard for admins. It only reads.
func (s *AdminService) KPIs(ctx context.Context, actorID uuid.UUID, window string) (KPIs, error) {
	var k KPIs
	role, err := s.AuthorizeStaff(ctx, actorID)
	if err != nil {
		return k, err
	}
	if role != "admin" {
		return k, apierr.Forbidden("Admins only.")
	}
	name, d, err := ParseKPIWindow(window)
	if err != nil {
		return k, err
	}
	now := time.Now().UTC()
	k.Window, k.Since, k.GeneratedAt = name, now.Add(-d), now
	if k.Users, err = repos.KPIUserCounts(ctx, s.pool, k.Since); err != nil {
		return k, err
	}
	if k.ListingsByStatus, err = repos.KPIListingsByStatus(ctx, s.pool); err != nil {
		return k, err
	}
	if k.DealsByStatus, err = repos.KPIDealsByStatus(ctx, s.pool); err != nil {
		return k, err
	}
	if k.GMV, err = repos.KPIGMV(ctx, s.pool, k.Since); err != nil {
		return k, err
	}
	if k.EscrowSecured, err = repos.KPIEscrowSecured(ctx, s.pool, k.Since); err != nil {
		return k, err
	}
	if k.BillingRevenue, err = repos.KPIBillingPaid(ctx, s.pool, k.Since); err != nil {
		return k, err
	}
	groups, err := repos.KPIFeeGroups(ctx, s.pool, k.Since)
	if err != nil {
		return k, err
	}
	k.SuccessFees = successFeeTotals(groups)
	if k.Outbox, err = repos.KPIOutboxHealth(ctx, s.pool); err != nil {
		return k, err
	}
	k.Queues, err = s.Queues(ctx, actorID)
	return k, err
}
