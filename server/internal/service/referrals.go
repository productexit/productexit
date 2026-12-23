package service

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/filetype"
	"github.com/productexit/productexit/server/internal/metrics"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/safego"
)

const (
	referralWindow = 24 * time.Hour
	maxW9Bytes     = 2 << 20

	CodeTaxFormRequired  = "TAX_FORM_REQUIRED"
	CodeRewardNotPayable = "REWARD_NOT_PAYABLE"
)

var referralCodeRE = regexp.MustCompile(`^[A-Za-z0-9]{8}$`)

// publicMailDomains are shared providers: two people on the same one are not
// evidence of anything, so the domain check skips them.
var publicMailDomains = map[string]bool{
	"gmail.com": true, "googlemail.com": true, "outlook.com": true, "hotmail.com": true,
	"live.com": true, "yahoo.com": true, "icloud.com": true, "me.com": true, "mac.com": true,
	"aol.com": true, "proton.me": true, "protonmail.com": true, "gmx.com": true, "fastmail.com": true,
}

// ValidReferralCode reports whether a value has the shape of a referral code.
func ValidReferralCode(code string) bool { return referralCodeRE.MatchString(code) }

// signupIPHash keeps the signup address as an HMAC-SHA256 under a server key
// (derived from JWT_SECRET, purposekey.SignupSignals), so the database never
// holds the raw value and a leaked hash can't be reversed by trying every IPv4
// address. With no key or no address it returns blank, which never matches.
func signupIPHash(key []byte, ip string) string {
	ip = strings.TrimSpace(ip)
	if ip == "" || len(key) == 0 {
		return ""
	}
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte("referral/ip/v2:" + ip))
	return hex.EncodeToString(mac.Sum(nil))
}

// attributeSignup records the signup's fingerprint and, when the visitor came
// through a referral link, the referral. It runs inside the signup transaction.
func attributeSignup(ctx context.Context, tx pgx.Tx, signalKey []byte, userID uuid.UUID, in SignupInput) error {
	ipHash := signupIPHash(signalKey, in.IP)
	if err := repos.SetSignupFingerprint(ctx, tx, userID, ipHash); err != nil {
		return err
	}
	if in.Referral == "" || !ValidReferralCode(in.Referral) {
		return nil
	}
	referrerID, found, err := repos.ReferrerByCode(ctx, tx, in.Referral)
	if err != nil || !found || referrerID == userID {
		return err
	}
	referrer, err := repos.GetSignupFingerprint(ctx, tx, referrerID)
	if err != nil {
		return err
	}
	newcomer, err := repos.GetSignupFingerprint(ctx, tx, userID)
	if err != nil {
		return err
	}
	flags := referralFlags(referrer, newcomer, ipHash)
	status := "active"
	if len(flags) > 0 {
		status = "flagged"
	}
	if err := repos.InsertReferral(ctx, tx, referrerID, userID, status, flags); err != nil {
		return err
	}
	if err := repos.SetReferredBy(ctx, tx, userID, referrerID); err != nil {
		return err
	}
	if status == "flagged" {
		return repos.AddAudit(ctx, tx, userID, "referral.flagged", "user", userID, map[string]any{"flags": flags})
	}
	return nil
}

// referralFlags lists the reasons a referral needs an admin's look: the same
// company email domain or the same address within a day. The domain check is
// linkedAccounts. A shared address counts only when the referrer signed up
// within a day, and is recorded as same_ip_24h; shill checks keep the
// stored-hash match (same_ip). There is no browser/device signal: a
// User-Agent is shared by everyone on the same browser and OS (B-20).
func referralFlags(referrer, newcomer repos.SignupFingerprint, ipHash string) []string {
	compared := newcomer
	compared.IPHash = ipHash
	var flags []string
	for _, f := range linkedAccounts(referrer, compared) {
		if f != "same_ip" {
			flags = append(flags, f)
			continue
		}
		if withinWindow(referrer.CreatedAt, time.Now()) {
			flags = append(flags, "same_ip_24h")
		}
	}
	return flags
}

func withinWindow(a, b time.Time) bool {
	d := b.Sub(a)
	if d < 0 {
		d = -d
	}
	return d <= referralWindow
}

func emailDomain(email string) string {
	at := strings.LastIndex(email, "@")
	if at < 0 {
		return ""
	}
	return strings.ToLower(email[at+1:])
}

// grantReferralPerk gives a referred seller one free featured week on their
// first live listing. It runs in the transaction that makes the listing live.
func grantReferralPerk(ctx context.Context, tx repos.DBTX, listingID uuid.UUID, now time.Time) error {
	// Check the catalog first: without the featured product the perk stays unused
	// for a later listing, rather than being spent on nothing.
	product, err := repos.GetBillingProduct(ctx, tx, "featured_7d")
	if errors.Is(err, repos.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	sellerID, productID, due, err := repos.GrantReferralPerk(ctx, tx, listingID)
	if err != nil || !due {
		return err
	}
	ent := models.Entitlement{
		UserID: sellerID, ProductKey: product.Key, SubjectType: models.SubjectListing, SubjectID: productID,
		StartsAt: now, Source: models.EntitlementReferral,
	}
	if err := scheduleFeatured(ctx, tx, &ent, product, now); err != nil {
		return err
	}
	id, err := repos.InsertEntitlement(ctx, tx, ent, "")
	if err != nil {
		return err
	}
	return repos.AddAudit(ctx, tx, sellerID, "referral.perk_granted", "entitlement", id, map[string]any{"productKey": product.Key})
}

// ReferralService runs the referral program for users and admins.
type ReferralService struct {
	pool      *pgxpool.Pool
	webOrigin string
	now       func() time.Time
}

// NewReferralService creates the service.
func NewReferralService(pool *pgxpool.Pool, webOrigin string) *ReferralService {
	return &ReferralService{pool: pool, webOrigin: strings.TrimRight(webOrigin, "/"), now: time.Now}
}

// ReferralSummary is the /account/referrals page.
type ReferralSummary struct {
	Code             string                 `json:"code"`
	Link             string                 `json:"link"`
	Signups          int                    `json:"signups"`
	ListingsReferred int                    `json:"listingsReferred"`
	ClosedDeals      int                    `json:"closedDeals"`
	Rewards          []repos.ReferralReward `json:"rewards"`
	PendingCents     int64                  `json:"pendingCents"`
	ApprovedCents    int64                  `json:"approvedCents"`
	PaidCents        int64                  `json:"paidCents"`
	TaxFormOnFile    bool                   `json:"taxFormOnFile"`
	W9ThresholdCents int64                  `json:"w9ThresholdCents"`
	Terms            ReferralTerms          `json:"terms"`
	// Totals holds the sums per currency. PendingCents, ApprovedCents and
	// PaidCents above are the US dollar ones only.
	Totals []ReferralTotal `json:"totals"`
}

// ReferralTotal is what a referrer has earned in one currency, by status.
type ReferralTotal struct {
	Currency      string `json:"currency"`
	PendingCents  int64  `json:"pendingCents"`
	ApprovedCents int64  `json:"approvedCents"`
	PaidCents     int64  `json:"paidCents"`
}

// referralExampleSaleCents is the sale price the referral page works through
// ($100,000), so the rates are shown as money as well as percentages.
const referralExampleSaleCents int64 = 10_000_000

// ReferralTerms is what a referrer earns, read from the same values that
// CreateRewardForDeal uses (the referrer's own rate, else the platform's), so
// the page can't promise a different share.
type ReferralTerms struct {
	// RewardBps is the referrer's share of the success fee (2000 = 20%).
	RewardBps        int            `json:"rewardBps"`
	HoldDays         int            `json:"holdDays"`
	ExampleSaleCents int64          `json:"exampleSaleCents"`
	Rates            []ReferralRate `json:"rates"`
}

// ReferralRate is one success-fee rate a referred seller can pay: the
// standard one, then each listing plan that sets its own.
type ReferralRate struct {
	Plan   string `json:"plan"`
	FeeBps int    `json:"feeBps"`
	// On a sale at ExampleSaleCents: the seller's fee, the referrer's share of
	// it (rounded as CreateRewardForDeal rounds) and what Product Exit keeps.
	ExampleFeeCents    int64 `json:"exampleFeeCents"`
	ExampleRewardCents int64 `json:"exampleRewardCents"`
	ExampleKeptCents   int64 `json:"exampleKeptCents"`
}

// roundDiv divides non-negative integers, rounding half up like SQL ROUND.
func roundDiv(n, d int64) int64 { return (n + d/2) / d }

func referralRate(plan string, feeBps, rewardBps int) ReferralRate {
	fee := roundDiv(referralExampleSaleCents*int64(feeBps), 10_000)
	reward := roundDiv(referralExampleSaleCents*int64(feeBps)*int64(rewardBps), 100_000_000)
	return ReferralRate{Plan: plan, FeeBps: feeBps, ExampleFeeCents: fee, ExampleRewardCents: reward, ExampleKeptCents: fee - reward}
}

// referralTerms are the terms for one referrer: their negotiated share when
// an admin set one, else the platform's.
func referralTerms(ctx context.Context, db repos.DBTX, referrerID uuid.UUID) (ReferralTerms, error) {
	reward, err := freeLimit(ctx, db, "referral_reward_bps", defaultRewardBps)
	if err != nil {
		return ReferralTerms{}, err
	}
	own, err := repos.GetReferralRewardBps(ctx, db, referrerID)
	if err != nil {
		return ReferralTerms{}, err
	}
	if own != nil {
		reward = *own
	}
	hold, err := freeLimit(ctx, db, "referral_hold_days", defaultHoldDays)
	if err != nil {
		return ReferralTerms{}, err
	}
	var base int
	if err := repos.GetSetting(ctx, db, "success_fee_bps", &base); err != nil {
		return ReferralTerms{}, fmt.Errorf("success_fee_bps: %w", err)
	}
	plans, err := loadPlans(ctx, db)
	if err != nil {
		return ReferralTerms{}, err
	}
	rates := []ReferralRate{referralRate(models.PlanBasic, base, reward)}
	for _, plan := range models.PaidPlans {
		if cfg, ok := plans[plan]; ok && cfg.FeeBps != nil && *cfg.FeeBps != base {
			rates = append(rates, referralRate(plan, *cfg.FeeBps, reward))
		}
	}
	return ReferralTerms{RewardBps: reward, HoldDays: hold, ExampleSaleCents: referralExampleSaleCents, Rates: rates}, nil
}

// Summary builds the referral page for one user.
func (s *ReferralService) Summary(ctx context.Context, userID uuid.UUID) (ReferralSummary, error) {
	code, err := repos.EnsureReferralCode(ctx, s.pool, userID)
	if err != nil {
		return ReferralSummary{}, err
	}
	stats, err := repos.ReferrerSummary(ctx, s.pool, userID)
	if err != nil {
		return ReferralSummary{}, err
	}
	rewards, err := repos.RewardsForReferrer(ctx, s.pool, userID)
	if err != nil {
		return ReferralSummary{}, err
	}
	totals, err := repos.RewardTotals(ctx, s.pool, userID)
	if err != nil {
		return ReferralSummary{}, err
	}
	onFile, err := repos.HasTaxForm(ctx, s.pool, userID)
	if err != nil {
		return ReferralSummary{}, err
	}
	threshold, err := w9Threshold(ctx, s.pool)
	if err != nil {
		return ReferralSummary{}, err
	}
	terms, err := referralTerms(ctx, s.pool, userID)
	if err != nil {
		return ReferralSummary{}, err
	}
	if rewards == nil {
		rewards = []repos.ReferralReward{}
	}
	return ReferralSummary{
		Terms: terms,
		Code:  code, Link: s.webOrigin + "/r/" + code,
		Signups: stats.Signups, ListingsReferred: stats.ListingsReferred, ClosedDeals: stats.ClosedDeals,
		Rewards: rewards, Totals: referralTotals(totals),
		PendingCents: totals["USD"]["pending"], ApprovedCents: totals["USD"]["approved"], PaidCents: totals["USD"]["paid"],
		TaxFormOnFile: onFile, W9ThresholdCents: threshold,
	}, nil
}

// referralTotals lists the currencies a referrer has earned in, by code. One
// with only cancelled rewards is left out.
func referralTotals(byCurrency map[string]map[string]int64) []ReferralTotal {
	out := []ReferralTotal{}
	for _, currency := range slices.Sorted(maps.Keys(byCurrency)) {
		t := byCurrency[currency]
		r := ReferralTotal{Currency: currency, PendingCents: t["pending"], ApprovedCents: t["approved"], PaidCents: t["paid"]}
		if r.PendingCents != 0 || r.ApprovedCents != 0 || r.PaidCents != 0 {
			out = append(out, r)
		}
	}
	return out
}

// overW9Threshold reports whether paying r takes the referrer's payouts this
// year past the threshold (US cents). With no exchange rate for a currency it
// says yes, so the form is asked for rather than missed.
func overW9Threshold(ctx context.Context, tx repos.DBTX, r repos.RewardState, threshold int64, now time.Time) (bool, error) {
	amounts, err := repos.PaidThisYear(ctx, tx, r.ReferrerID, now)
	if err != nil {
		return false, err
	}
	var total int64
	for _, a := range append(amounts, repos.CurrencyAmount{Currency: r.Currency, Cents: r.AmountCents}) {
		usd, ok, err := repos.USDCents(ctx, tx, a.Cents, a.Currency)
		if err != nil {
			return false, err
		}
		if !ok {
			return true, nil
		}
		total += usd
	}
	return total > threshold, nil
}

func w9Threshold(ctx context.Context, db repos.DBTX) (int64, error) {
	var v int64
	err := repos.GetSetting(ctx, db, "referral_w9_threshold_cents", &v)
	if errors.Is(err, repos.ErrNotFound) {
		return 0, nil
	}
	return v, err
}

// UploadTaxForm stores the referrer's W-9. It needs a fresh second factor when
// two-factor is on, because it changes payout details.
func (s *ReferralService) UploadTaxForm(ctx context.Context, userID uuid.UUID, filename string, data []byte) error {
	if err := requireStepUp(ctx, s.pool, userID, noAmount); err != nil {
		return err
	}
	if len(data) == 0 || len(data) > maxW9Bytes {
		return apierr.Validation("Upload a PDF, PNG or JPEG under 2 MB.")
	}
	mime, ok := filetype.Sniff(data)
	if !ok || (mime != "application/pdf" && mime != filetype.PNG && mime != filetype.JPEG) {
		return apierr.Validation("Upload a PDF, PNG or JPEG.")
	}
	return repos.UpsertTaxForm(ctx, s.pool, userID, repos.TaxForm{
		Filename: safeFilename(filename), ContentType: mime, Data: data,
	})
}

// TaxFormForAdmin returns a referrer's W-9 to an admin.
func (s *ReferralService) TaxFormForAdmin(ctx context.Context, userID uuid.UUID) (repos.TaxForm, error) {
	f, err := repos.GetTaxForm(ctx, s.pool, userID)
	if errors.Is(err, repos.ErrNotFound) {
		return repos.TaxForm{}, apierr.NotFound("No W-9 on file for this referrer.")
	}
	return f, err
}

// ClearFlag accepts a flagged referral. Rewards for deals that already
// completed are earned now.
func (s *ReferralService) ClearFlag(ctx context.Context, actorID, referralID uuid.UUID) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		r, err := repos.GetReferral(ctx, tx, referralID)
		if err != nil {
			return apierr.NotFound("Referral not found.")
		}
		if r.Status != "flagged" {
			return apierr.Conflict("Only flagged referrals can be cleared.")
		}
		if err := repos.SetReferralStatus(ctx, tx, referralID, "active"); err != nil {
			return err
		}
		if err := repos.BackfillRewards(ctx, tx, r.ReferredUserID, s.now()); err != nil {
			return err
		}
		return repos.AddAudit(ctx, tx, actorID, "referral.cleared", "referral", referralID, map[string]any{})
	})
}

// VoidReferral cancels a referral and every reward still open from it.
func (s *ReferralService) VoidReferral(ctx context.Context, actorID, referralID uuid.UUID) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		r, err := repos.GetReferral(ctx, tx, referralID)
		if err != nil {
			return apierr.NotFound("Referral not found.")
		}
		if r.Status == "void" {
			return nil
		}
		if err := repos.SetReferralStatus(ctx, tx, referralID, "void"); err != nil {
			return err
		}
		if err := repos.VoidRewardsForReferred(ctx, tx, r.ReferredUserID, "referral voided by Product Exit"); err != nil {
			return err
		}
		return repos.AddAudit(ctx, tx, actorID, "referral.voided", "referral", referralID, map[string]any{})
	})
}

// RewardsForPayout lists rewards in a status for the admin payout queue.
func (s *ReferralService) RewardsForPayout(ctx context.Context, status string) ([]repos.RewardForAdmin, error) {
	switch status {
	case "pending", "approved", "paid", "void":
	default:
		return nil, apierr.Validation("Unknown status.")
	}
	return repos.RewardsByStatus(ctx, s.pool, status, 200)
}

// FlaggedReferrals is the admin queue.
func (s *ReferralService) FlaggedReferrals(ctx context.Context) ([]repos.ReferralAdminRow, error) {
	rows, err := repos.FlaggedReferrals(ctx, s.pool, 200)
	if err != nil {
		return nil, err
	}
	if rows == nil {
		rows = []repos.ReferralAdminRow{}
	}
	return rows, nil
}

// PayReward records a payout made outside the platform. An approved reward
// only. Once a referrer's payouts in the year pass the threshold, a W-9 must be
// on file first.
func (s *ReferralService) PayReward(ctx context.Context, actorID, rewardID uuid.UUID, reference string) error {
	reference = strings.TrimSpace(reference)
	if reference == "" {
		return apierr.Validation("Enter the payment reference, such as the PayPal or Wise transaction id.")
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		r, err := repos.LockReward(ctx, tx, rewardID)
		if err != nil {
			return apierr.NotFound("Reward not found.")
		}
		if r.Status != "approved" {
			return apierr.New(http.StatusConflict, CodeRewardNotPayable, fmt.Sprintf("This reward is %s, so it can't be paid.", r.Status))
		}
		if err := screenParty(ctx, tx, s.pool, r.ReferrerID, partyScreen{
			stage: stageReferralPayout, entityType: "referral_reward", entityID: rewardID, actor: &actorID,
			message: "This referrer's country of residence is missing or on the sanctioned list, so the reward can't be paid.",
		}); err != nil {
			return err
		}
		threshold, err := w9Threshold(ctx, tx)
		if err != nil {
			return err
		}
		if threshold > 0 {
			over, err := overW9Threshold(ctx, tx, r, threshold, s.now())
			if err != nil {
				return err
			}
			if over {
				onFile, err := repos.HasTaxForm(ctx, tx, r.ReferrerID)
				if err != nil {
					return err
				}
				if !onFile {
					return apierr.New(http.StatusConflict, CodeTaxFormRequired,
						"Payouts to this referrer this year are over the threshold. They need to upload a W-9 first.")
				}
			}
		}
		if err := repos.MarkRewardPaid(ctx, tx, rewardID, actorID, reference); err != nil {
			return err
		}
		return repos.AddAudit(ctx, tx, actorID, "referral.reward_paid", "referral_reward", rewardID, map[string]any{"reference": reference})
	})
}

// RunApprover moves rewards past the refund window to approved.
func (s *ReferralService) RunApprover(ctx context.Context, every time.Duration) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	loop := metrics.NewLoop("referral_approver", every)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			loop.Run(ctx, func(ctx context.Context) {
				safego.Run(ctx, "referral approver", func() {
					if _, err := repos.ApproveDueRewards(ctx, s.pool, s.now()); err != nil && ctx.Err() == nil {
						metrics.Fail(ctx, err)
						slog.ErrorContext(ctx, "approve referral rewards", "err", err)
					}
				})
			})
		}
	}
}
