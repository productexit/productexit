package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/apns"
	"github.com/productexit/productexit/server/internal/metrics"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/safego"
)

// Staff alerts are pushes to the admin iPhone app. Services queue them in the
// transaction of the event (the alert… functions below) and the push sender
// sends them. They show on a locked screen, so a title never holds a person's
// name or email, and a listing's name only as an anonymous visitor sees it.

// Where an alert opens; the app maps each to a screen (AdminRoute.init(alertLink:role:)).
const (
	alertUsersLink    = "/admin/users"
	alertListingsLink = "/admin/listings"
	alertFlaggedLink  = "/admin/listings?flagged=true"
	alertRevenueLink  = "/admin/billing"
)

func alertSignup(ctx context.Context, tx repos.DBTX, userID uuid.UUID) error {
	return repos.QueueStaffAlert(ctx, tx, repos.StaffAlert{
		Kind: repos.AlertSignup, Title: "New user signed up", Link: alertUsersLink + "/" + userID.String(),
	})
}

func alertListingLive(ctx context.Context, tx repos.DBTX, listingID uuid.UUID) error {
	name, price, err := repos.PublicListingLabel(ctx, tx, listingID)
	if err != nil {
		return err
	}
	return repos.QueueStaffAlert(ctx, tx, repos.StaffAlert{
		Kind: repos.AlertListing, Title: "New listing: " + name + ", " + moneyIn(price.Cents, price.Currency).String(),
		Link: alertListingsLink + "/" + listingID.String(),
	})
}

// flagReasons finish "Listing flagged: …".
var flagReasons = map[string]string{
	"misleading":        "reported as misleading",
	"scam":              "reported as a scam",
	"prohibited":        "reported as prohibited",
	"ip":                "reported for copied work",
	"other":             "reported by a member",
	"price_high":        "price looks high",
	"mrr_mismatch":      "stated revenue is above the connected figure",
	"domain_unverified": "website isn't verified",
	"new_seller":        "new seller",
	shillFlagReason:     "possible shill bidding",
	partySuspendedFlag:  "someone in its deal was suspended",
}

// flagListing adds a flag for staff to review and tells them, unless an equal
// flag is open already. Every new flag goes through here.
func flagListing(ctx context.Context, tx repos.DBTX, listingID uuid.UUID, source, reason, detail string, by *uuid.UUID) (bool, error) {
	added, err := repos.InsertListingFlag(ctx, tx, listingID, source, reason, detail, by)
	if err != nil || !added {
		return added, err
	}
	why, ok := flagReasons[reason]
	if !ok {
		why = "needs review"
	}
	return true, repos.QueueStaffAlert(ctx, tx, repos.StaffAlert{
		Kind: repos.AlertFlag, Title: "Listing flagged: " + why, Link: alertListingsLink + "/" + listingID.String(),
	})
}

func alertMoney(ctx context.Context, tx repos.DBTX, what string, paid amount) error {
	if paid.cents > 0 {
		what += ": " + paid.String()
	}
	return repos.QueueStaffAlert(ctx, tx, repos.StaffAlert{Kind: repos.AlertRevenue, Title: what, Link: alertRevenueLink})
}

// alertPurchase tells admins about a paid checkout. A free one (a 100%
// coupon) counts only when it starts a subscription.
func alertPurchase(ctx context.Context, tx repos.DBTX, product models.BillingProduct, paid amount) error {
	if product.Kind == models.BillingKindSubscription {
		what := "New subscriber to " + product.Name
		if product.Grants() == models.BuyerPro {
			what = "New Pro subscriber"
		}
		return alertMoney(ctx, tx, what, paid)
	}
	if paid.cents <= 0 {
		return nil
	}
	plans, err := loadPlans(ctx, tx)
	if err != nil {
		return err
	}
	what := product.Name + " sold"
	switch {
	case plans.planFor(product) != "":
		what = "Listing plan sold"
	case product.IsBoost():
		what = "Boost sold"
	case product.IsFeatured():
		what = "Featured placement sold"
	}
	return alertMoney(ctx, tx, what, paid)
}

// alertInvoice tells admins about a later payment on a subscription.
func alertInvoice(ctx context.Context, tx repos.DBTX, billingReason string, paid amount) error {
	if paid.cents <= 0 {
		return nil
	}
	what := "Renewal"
	if billingReason != "" && billingReason != "subscription_cycle" {
		what = "Subscription payment"
	}
	return alertMoney(ctx, tx, what, paid)
}

// alertSuccessFee tells admins what Escrow.com collected for us on a sale.
func alertSuccessFee(ctx context.Context, tx repos.DBTX, dealID uuid.UUID) error {
	cents, currency, err := repos.CollectedFee(ctx, tx, dealID)
	if err != nil || cents <= 0 {
		return err
	}
	return alertMoney(ctx, tx, "Success fee", moneyIn(cents, currency))
}

// noteFeePaid marks an older seller note's fee paid by its invoice and tells
// admins. It matches nothing for other invoices.
func noteFeePaid(ctx context.Context, tx repos.DBTX, invoiceID string) error {
	cents, currency, err := repos.MarkFeePaidByInvoice(ctx, tx, invoiceID)
	if err != nil || cents <= 0 {
		return err
	}
	return alertMoney(ctx, tx, "Success fee", moneyIn(cents, currency))
}

// --- Settings ---

// StaffAlertChange is what the admin app saves; a field left out stays as it was.
type StaffAlertChange struct {
	Signups  *bool `json:"signups"`
	Listings *bool `json:"listings"`
	Flags    *bool `json:"flags"`
	Revenue  *bool `json:"revenue"`
}

// requireStaff refuses anyone but support and admins, read from the database.
func (s *PushService) requireStaff(ctx context.Context, userID uuid.UUID) error {
	user, err := repos.GetUserByID(ctx, s.pool, userID)
	if err != nil {
		return err
	}
	if user.PlatformRole != "admin" && user.PlatformRole != "support" {
		return apierr.Forbidden("This is for Product Exit staff.")
	}
	return nil
}

// StaffAlerts returns which alerts the member of staff wants.
func (s *PushService) StaffAlerts(ctx context.Context, userID uuid.UUID) (repos.StaffAlertSettings, error) {
	if err := s.requireStaff(ctx, userID); err != nil {
		return repos.StaffAlertSettings{}, err
	}
	return repos.GetStaffAlertSettings(ctx, s.pool, userID)
}

// SetStaffAlerts saves them and returns the result.
func (s *PushService) SetStaffAlerts(ctx context.Context, userID uuid.UUID, c StaffAlertChange) (repos.StaffAlertSettings, error) {
	if err := s.requireStaff(ctx, userID); err != nil {
		return repos.StaffAlertSettings{}, err
	}
	if err := repos.SetStaffAlertSettings(ctx, s.pool, userID, c.Signups, c.Listings, c.Flags, c.Revenue); err != nil {
		return repos.StaffAlertSettings{}, err
	}
	return repos.GetStaffAlertSettings(ctx, s.pool, userID)
}

// --- Sending ---

// sendStaffAlerts sends the alerts waiting (only these users' when only is
// set: tests) and returns how many pushes APNs accepted. The rules are those
// of sendDueTo: at most once, and nothing older than pushMaxAge.
func (s *PushService) sendStaffAlerts(ctx context.Context, only []uuid.UUID) (int, error) {
	client := s.client(ctx)
	if client == nil {
		return 0, repos.DropStaffAlerts(ctx, s.pool, only, time.Now().Add(time.Hour))
	}
	if err := repos.DropStaffAlerts(ctx, s.pool, only, time.Now().Add(-pushMaxAge)); err != nil {
		return 0, err
	}
	if err := client.Ready(); err != nil {
		if errors.Is(err, apns.ErrCredentials) {
			return 0, nil // it can't try yet: they wait
		}
		return 0, err
	}
	claimed, err := repos.ClaimStaffAlerts(ctx, s.pool, only, pushBatch)
	if err != nil {
		return 0, err
	}
	byUser := map[uuid.UUID][]repos.StaffAlert{}
	var users []uuid.UUID
	for _, a := range claimed {
		if _, ok := byUser[a.UserID]; !ok {
			users = append(users, a.UserID)
		}
		byUser[a.UserID] = append(byUser[a.UserID], a)
	}
	sent := 0
	tick := &pushTick{}
	for i, uid := range users {
		if tick.stop {
			var left []repos.StaffAlert
			for _, u := range users[i:] {
				left = append(left, byUser[u]...)
			}
			return sent, repos.ReturnStaffAlerts(ctx, s.pool, left)
		}
		err := safego.Call(ctx, "staff alerts to user", func() error {
			n, err := s.sendStaffAlertsTo(ctx, client, uid, byUser[uid], tick)
			sent += n
			return err
		})
		if err != nil && ctx.Err() == nil {
			metrics.Fail(ctx, err)
			s.logger.ErrorContext(ctx, "staff alerts to user", "user", uid, "err", err)
		}
	}
	return sent, nil
}

func (s *PushService) sendStaffAlertsTo(ctx context.Context, client *apns.Client, userID uuid.UUID, alerts []repos.StaffAlert, tick *pushTick) (int, error) {
	wants := map[string]bool{}
	var wanted []repos.StaffAlert
	for _, a := range alerts {
		want, seen := wants[a.Kind]
		if !seen {
			var err error
			if want, err = repos.WantsStaffAlert(ctx, s.pool, userID, a.Kind); err != nil {
				return 0, err
			}
			wants[a.Kind] = want
		}
		if want {
			wanted = append(wanted, a)
		}
	}
	if len(wanted) == 0 {
		return 0, nil
	}
	devices, err := repos.LivePushDevices(ctx, s.pool, []uuid.UUID{userID}, repos.AppAdmin)
	if err != nil {
		return 0, err
	}
	payloads := staffPayloads(wanted)
	sent := 0
	for _, d := range devices[userID] {
		if tick.stop {
			break
		}
		sent += s.sendToDevice(ctx, client, d, payloads, tick)
	}
	return sent, nil
}

// staffPayloads is what one person gets for their alerts in a tick: several
// flags on one listing are one push, and more than pushGroupAbove of a kind
// are one summary.
func staffPayloads(alerts []repos.StaffAlert) []apns.Payload {
	var merged []repos.StaffAlert
	flags := map[string]int{}   // a flagged listing's link: its place in merged
	reasons := map[string]int{} // and how many flags it got
	for _, a := range alerts {
		if a.Kind == repos.AlertFlag {
			reasons[a.Link]++
			if i, ok := flags[a.Link]; ok {
				merged[i].Title = fmt.Sprintf("Listing flagged for %d reasons", reasons[a.Link])
				continue
			}
			flags[a.Link] = len(merged)
		}
		merged = append(merged, a)
	}
	count := map[string]int{}
	for _, a := range merged {
		count[a.Kind]++
	}
	var out []apns.Payload
	summed := map[string]bool{}
	for _, a := range merged {
		if n := count[a.Kind]; n > pushGroupAbove {
			if summed[a.Kind] {
				continue
			}
			summed[a.Kind] = true
			a.Title, a.Link = staffSummary(a.Kind, n)
		}
		out = append(out, apns.Payload{Title: strings.TrimSpace(a.Title), Link: a.Link, ID: a.ID.String()})
	}
	return out
}

func staffSummary(kind string, n int) (title, link string) {
	switch kind {
	case repos.AlertSignup:
		return fmt.Sprintf("%d new users signed up", n), alertUsersLink
	case repos.AlertListing:
		return fmt.Sprintf("%d new listings are live", n), alertListingsLink
	case repos.AlertFlag:
		return fmt.Sprintf("%d listings were flagged", n), alertFlaggedLink
	}
	return fmt.Sprintf("%d payments received", n), alertRevenueLink
}
