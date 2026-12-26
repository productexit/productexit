package ratelimit

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Rule is how many hits a key may make in a window.
type Rule struct {
	Limit  int
	Window time.Duration
}

// Defaults are the limits in force unless platform_settings.rate_limits
// overrides them by name.
var Defaults = map[string]Rule{
	"login_ip":             {20, 15 * time.Minute},
	"login_email":          {10, 15 * time.Minute},
	"signup_ip":            {5, time.Hour},
	"reset_ip":             {20, time.Hour},
	"reset_email":          {5, time.Hour},
	"reset_confirm_ip":     {30, 15 * time.Minute},
	"verify_email_ip":      {30, 15 * time.Minute},
	"logout_ip":            {60, 15 * time.Minute},
	"refresh_ip":           {120, time.Minute},
	"offers_user":          {20, 24 * time.Hour},
	"bids_user":            {60, time.Hour},
	"messages_user_hour":   {30, time.Hour},
	"messages_user_day":    {300, 24 * time.Hour},
	"report_user":          {20, 24 * time.Hour},
	"revenue_connect_user": {10, time.Hour},
	"autofill_user":        {20, time.Hour},
	"domain_check_user":    {30, time.Hour},
	"upload_user":          {60, time.Hour},
	"push_device_user":     {30, time.Hour},
	// Removing a device is signing out of the app: never tighter than registering.
	"push_device_remove_user": {120, time.Hour},
	"dataroom_user":           {60, time.Hour},
	"listing_report":          {20, 24 * time.Hour},
	// Opening a file reads it from storage, and stamps a PDF.
	"dataroom_read_user":  {600, time.Hour},
	"create_product_user": {30, time.Hour},
	// Pages, cards and sitemaps drawn for anyone. nginx shows the plain page
	// when a visitor goes over (clients/web/nginx.conf).
	"public_page_ip":          {300, time.Minute},
	"valuation_ip":            {30, time.Hour},
	"valuation_report_ip":     {10, time.Hour},
	"github_user":             {60, time.Hour},
	"checkout_user":           {30, time.Hour},
	"review_user":             {30, time.Hour},
	"csp_report_ip":           {300, time.Hour},
	"totp_challenge_user":     {20, time.Hour},
	"totp_challenge_token":    {5, 5 * time.Minute},
	"referral_user":           {60, time.Hour},
	"export_user":             {1, 24 * time.Hour},
	"delete_user":             {5, time.Hour},
	"newsletter_ip":           {10, time.Hour},
	"newsletter_email":        {3, 24 * time.Hour},
	"newsletter_token_ip":     {60, time.Hour},
	"waitlist_ip":             {10, time.Hour},
	"waitlist_email":          {3, 24 * time.Hour},
	"invite_user":             {10, time.Hour},
	"team_invite_user":        {20, 24 * time.Hour},
	"team_accept_user":        {20, time.Hour},
	"boost_survey_ip":         {30, time.Hour},
	"mfa_reset_identity_user": {20, time.Hour},

	// Wrong second-factor codes and wrong current passwords from a signed-in
	// session (Policy.Reserve: only failures use these up). Every endpoint that
	// takes a code shares the first two, and every one that takes the password
	// shares the third. Three TOTP codes in a million are right at any moment, so
	// 10 an hour and 30 a day gives a stolen session about 1 in 11,000 a day.
	"second_factor_user":     {10, time.Hour},
	"second_factor_user_day": {30, 24 * time.Hour},
	"password_check_user":    {10, time.Hour},
}

type override struct {
	Limit         int `json:"limit"`
	WindowSeconds int `json:"windowSeconds"`
}

// Policy applies named rules through a Limiter. A nil *Policy allows everything.
type Policy struct {
	limiter Limiter
	pool    *pgxpool.Pool // for platform_settings.rate_limits; nil keeps the defaults

	mu       sync.Mutex
	cached   map[string]Rule
	cachedAt time.Time
}

// NewPolicy creates a Policy. pool may be nil.
func NewPolicy(l Limiter, pool *pgxpool.Pool) *Policy { return &Policy{limiter: l, pool: pool} }

const overrideTTL = 30 * time.Second

func (p *Policy) rule(ctx context.Context, name string) (Rule, bool) {
	r, ok := Defaults[name]
	if !ok {
		return Rule{}, false
	}
	if o, found := p.overrides(ctx)[name]; found {
		return o, true
	}
	return r, true
}

func (p *Policy) overrides(ctx context.Context) map[string]Rule {
	if p.pool == nil {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.cached != nil && time.Since(p.cachedAt) < overrideTTL {
		return p.cached
	}
	out := map[string]Rule{}
	var raw []byte
	if err := p.pool.QueryRow(ctx, `SELECT value FROM platform_settings WHERE key = 'rate_limits'`).Scan(&raw); err == nil {
		var parsed map[string]override
		if err := json.Unmarshal(raw, &parsed); err != nil {
			slog.ErrorContext(ctx, "platform_settings.rate_limits is not valid", "err", err)
		}
		for name, o := range parsed {
			if o.Limit > 0 && o.WindowSeconds > 0 {
				out[name] = Rule{Limit: o.Limit, Window: time.Duration(o.WindowSeconds) * time.Second}
			}
		}
	}
	p.cached, p.cachedAt = out, time.Now()
	return out
}

// Allow records a hit for key against a limit the caller holds, such as an API
// key's own rate limit.
func (p *Policy) Allow(ctx context.Context, key string, limit int, window time.Duration) (ok bool, retryAfter time.Duration) {
	if p == nil || p.limiter == nil {
		return true, 0
	}
	return p.limiter.Allow(ctx, key, limit, window)
}

// Check records a hit for key under the named rule. Unknown names are allowed.
func (p *Policy) Check(ctx context.Context, name, key string) (ok bool, retryAfter time.Duration) {
	if p == nil || p.limiter == nil {
		return true, 0
	}
	r, found := p.rule(ctx, name)
	if !found {
		return true, 0
	}
	return p.limiter.Allow(ctx, name+":"+key, r.Limit, r.Window)
}

// Reserve records a hit for key under each named rule, for an attempt about to
// be made. Call refund when the attempt turns out not to be a failure, so only
// failures count. A limiter that can't refund counts every attempt.
func (p *Policy) Reserve(ctx context.Context, key string, names ...string) (ok bool, retryAfter time.Duration, refund func()) {
	var refunds []func()
	refund = func() {
		for _, f := range refunds {
			f()
		}
	}
	for _, name := range names {
		if p == nil || p.limiter == nil {
			break
		}
		rv, can := p.limiter.(Reserver)
		r, found := p.rule(ctx, name)
		if !can || !found {
			if ok, retryAfter = p.Check(ctx, name, key); !ok {
				return false, retryAfter, refund
			}
			continue
		}
		ok, retryAfter, f := rv.Reserve(ctx, name+":"+key, r.Limit, r.Window)
		if !ok {
			return false, retryAfter, refund
		}
		refunds = append(refunds, f)
	}
	return true, 0, refund
}
