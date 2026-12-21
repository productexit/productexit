package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/apns"
	"github.com/productexit/productexit/server/internal/emailtpl"
	"github.com/productexit/productexit/server/internal/metrics"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/safego"
)

const (
	// pushBatch is how many notifications one tick claims.
	pushBatch = 100
	// pushMarkBatch bounds the notifications one tick marks without sending.
	pushMarkBatch = 5000
	// pushMaxAge: a notification older than this is old news, and is marked
	// without being sent (after an outage, or when push is first set up).
	pushMaxAge = time.Hour
	// pushGroupAbove: more notifications than this for one person in one tick
	// become a single "You have N updates" push.
	pushGroupAbove = 3
	// pushDefaultTitle is the alert for a kind with no entry in pushAlerts.
	pushDefaultTitle = "Product Exit has an update"
)

// neverPushed are email categories that are never pushed, whatever the
// preference: newsletters, the digest and seller reports are not news.
var neverPushed = map[string]bool{"marketing": true, "reports": true, "digest": true}

// pushAlerts is the alert title for each notification kind (an emailtpl key,
// or watchlist_<event>). A title is fixed text: it never carries a name, an
// amount or anything someone wrote, because it shows on a locked screen
// (App Store guideline 4.5.4). The app opens the notification to show more.
var pushAlerts = map[string]string{
	// Offers and counter-offers.
	emailtpl.OfferReceived:   "You have a new offer",
	emailtpl.OfferAccepted:   "Your offer was accepted",
	emailtpl.OfferDeclined:   "Your offer was declined",
	emailtpl.OfferWithdrawn:  "An offer was withdrawn",
	emailtpl.OfferCountered:  "Your offer has a reply",
	emailtpl.CounterAccepted: "Your counter-offer was accepted",
	emailtpl.CounterDeclined: "Your counter-offer was declined",
	emailtpl.OfferExpired:    "An offer has expired",
	emailtpl.OfferPaused:     "Your offer is paused",

	// Auctions.
	emailtpl.Outbid:               "You've been outbid",
	emailtpl.BidReceived:          "You have a new bid",
	emailtpl.AuctionWon:           "You won an auction",
	emailtpl.AuctionEndedSeller:   "Your auction has sold",
	emailtpl.AuctionReserveNotMet: "Your auction ended below its reserve",
	emailtpl.AuctionCancelled:     "An auction you bid on was cancelled",
	emailtpl.BidsVoided:           "Bids on your auction were cancelled",

	// Messages and NDAs.
	emailtpl.NewMessage:      "New message",
	emailtpl.NDASignedCopy:   "Your signed NDA",
	emailtpl.NDANewSignature: "A buyer signed your NDA",
	emailtpl.NDAApproved:     "Your NDA was approved",
	emailtpl.NDADeclined:     "Your NDA was declined",

	// Watchlist, saved searches and invitations.
	"watchlist_" + WatchPriceDrop:      "A listing you watch has a new price",
	"watchlist_" + WatchAuctionStarted: "An auction you watch has started",
	"watchlist_" + WatchAuction24h:     "An auction you watch ends in a day",
	"watchlist_" + WatchAuction1h:      "An auction you watch ends in an hour",
	"watchlist_" + WatchUnderOffer:     "A listing you watch is under offer",
	"watchlist_" + WatchSold:           "A listing you watch has sold",
	"watchlist_" + WatchPublished:      "A listing you watch is back on sale",
	"watchlist_" + WatchNewMetrics:     "A listing you watch has new figures",
	emailtpl.SavedSearchMatch:          "A new listing matches your search",
	emailtpl.SavedSearchDigest:         "New listings match your searches",
	emailtpl.ListingInvitation:         "You're invited to look at a listing",

	// Letters of intent and diligence.
	emailtpl.LOIOpened:           "A letter of intent was opened",
	emailtpl.LOIUpdated:          "A letter of intent was updated",
	emailtpl.LOISignatureNeeded:  "A letter of intent needs your signature",
	emailtpl.LOIExecuted:         "A letter of intent was signed",
	emailtpl.LOIProceedRequested: "Your deal is ready for the purchase agreement",
	emailtpl.LOIProceeded:        "Purchase agreements are ready",
	emailtpl.ExclusivityProposed: "An exclusivity extension was proposed",
	emailtpl.ExclusivityExtended: "Exclusivity was extended",
	emailtpl.ExclusivityEnding:   "Exclusivity ends soon",
	emailtpl.ExclusivityEnded:    "Exclusivity has ended",
	emailtpl.DDQuestionAsked:     "A diligence question was asked",
	emailtpl.DDQuestionAnswered:  "Your diligence question was answered",
	emailtpl.DDQuestionClosed:    "A diligence question was closed",

	// Deals.
	emailtpl.DealAgreementsReady:       "Agreements are ready to sign",
	emailtpl.DealAgreementsReissued:    "Agreements need signing again",
	emailtpl.DealAgreementsUpdated:     "Agreement wording was updated",
	emailtpl.DealAwaitingFunding:       "Your deal is ready for funding",
	emailtpl.DealFunded:                "Your deal is funded",
	emailtpl.DealHandoverItemSent:      "A handover item was sent",
	emailtpl.DealHandoverItemConfirmed: "A handover item was confirmed",
	emailtpl.DealInspectionStarted:     "Inspection has started",
	emailtpl.DealCompleted:             "Your deal is complete",
	emailtpl.SaleVisibilityAsk:         "Choose how your sale is shown",
	emailtpl.DealCancelled:             "A deal was cancelled",
	emailtpl.DealRefunded:              "A deal was refunded",
	emailtpl.DealDisputeOpened:         "A dispute was opened",
	emailtpl.DealDisputeResolved:       "A dispute was resolved",
	emailtpl.DealSupportMessage:        "Message from Product Exit support",
	emailtpl.DealInstallmentDue:        "A seller note payment is due",
	emailtpl.DealEarnoutMeasured:       "An earnout was measured",
	emailtpl.DealReviewRequest:         "Review your deal",
	emailtpl.DealReviewReminder:        "Reminder: review your deal",
	emailtpl.ReviewPublished:           "A review was published",
	emailtpl.ExecutedDocument:          "Your signed copy is ready",
	emailtpl.RevenueSourceRetired:      "A revenue connection has ended",
	emailtpl.RevenueConnectPrompt:      "Connect your revenue account",

	// Listings.
	emailtpl.ListingRemoved:          "Your listing was removed",
	emailtpl.ListingRestored:         "Your listing was restored",
	emailtpl.ListingApproved:         "Your listing was approved",
	emailtpl.ListingChangesRequested: "Your listing needs changes",
	emailtpl.FeaturedEnding:          "Your featured placement ends soon",
	emailtpl.PlanNotPublished:        "Your listing wasn't published",
	emailtpl.BoostReviewReady:        "Your boost ad is ready to review",
	emailtpl.BoostChangesRequested:   "Your boost ad needs changes",
	emailtpl.BoostNotStarted:         "Your boost didn't start",
	emailtpl.ProofOfFundsExpiring:    "Your proof of funds expires soon",

	// Account.
	emailtpl.TermsUpdated:      "Our terms have been updated",
	emailtpl.TeamMemberJoined:  "Someone joined your team",
	emailtpl.TeamMemberLeft:    "Someone left your team",
	emailtpl.TeamMemberRemoved: "You were removed from a team",
	"report_actioned":          "We acted on your report",
}

// watchKinds are the watch events a watchlist_<event> notification can name.
var watchKinds = map[string]bool{
	WatchPriceDrop: true, WatchAuctionStarted: true, WatchAuction24h: true, WatchAuction1h: true,
	WatchUnderOffer: true, WatchSold: true, WatchPublished: true, WatchNewMetrics: true,
}

// pushTitle is the alert for a notification kind.
func pushTitle(kind string) string {
	if t, ok := pushAlerts[kind]; ok {
		return t
	}
	return pushDefaultTitle
}

// pushCategory is the email preference a notification kind follows: its
// template's category, watchlist for watch events, none for the rest.
func pushCategory(kind string) string {
	if strings.HasPrefix(kind, "watchlist_") {
		return "watchlist"
	}
	if def, ok := emailtpl.Lookup(kind); ok {
		return def.Category
	}
	return ""
}

// deviceTokenRE is an APNs device token: hex, 32 bytes today, possibly longer.
var deviceTokenRE = regexp.MustCompile(`^[0-9a-f]{64,200}$`)

// PushService registers the iPhone app's devices and pushes new notifications
// to them through APNs.
type PushService struct {
	pool     *pgxpool.Pool
	logger   *slog.Logger
	settings Settings
	opts     apns.Options
	clients  cachedClient[*apns.Client]

	mu        sync.Mutex
	offReason string // why push is off, as last logged
}

// NewPushService creates a PushService. settings holds the APNS_* values,
// read on every tick so a change in the admin portal applies at once.
func NewPushService(pool *pgxpool.Pool, logger *slog.Logger, settings Settings) *PushService {
	return &PushService{pool: pool, logger: logger, settings: settings}
}

// WithAPNsOptions points the client somewhere else (tests: a fake APNs).
func (s *PushService) WithAPNsOptions(opt apns.Options) *PushService {
	s.opts = opt
	return s
}

// Register stores the caller's device token. A token another account had
// moves to the caller, so a phone that switches account only hears about the
// one signed in.
func (s *PushService) Register(ctx context.Context, userID uuid.UUID, token, environment string) error {
	token = strings.ToLower(strings.TrimSpace(token))
	if !deviceTokenRE.MatchString(token) {
		return apierr.Validation("token must be the APNs device token in hex.")
	}
	if environment != apns.Sandbox && environment != apns.Production {
		return apierr.Validation("environment must be sandbox or production.")
	}
	return repos.RegisterPushDevice(ctx, s.pool, userID, token, environment)
}

// Unregister removes the caller's own device. Someone else's token, or one
// that isn't registered, changes nothing.
func (s *PushService) Unregister(ctx context.Context, userID uuid.UUID, token string) error {
	return repos.DeletePushDevice(ctx, s.pool, userID, strings.ToLower(strings.TrimSpace(token)))
}

// RunSender pushes new notifications until ctx is cancelled (loop push_sender).
func (s *PushService) RunSender(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	loop := metrics.NewLoop("push_sender", interval)
	for {
		loop.Run(ctx, func(ctx context.Context) {
			safego.Run(ctx, "push sender", func() {
				if n, err := s.sendDueTo(ctx, nil); err != nil && ctx.Err() == nil {
					metrics.Fail(ctx, err)
					s.logger.ErrorContext(ctx, "send push notifications", "err", err)
				} else if n > 0 {
					s.logger.InfoContext(ctx, "sent push notifications", "count", n)
				}
			})
		})
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// client is the APNs client for the current settings, or nil while push is
// not configured (a missing or unreadable key), which is logged once.
func (s *PushService) client(ctx context.Context) *apns.Client {
	keyID := strings.TrimSpace(s.settings.Get("APNS_KEY_ID"))
	teamID := strings.TrimSpace(s.settings.Get("APNS_TEAM_ID"))
	rawKey := s.settings.Get("APNS_PRIVATE_KEY")
	topic := strings.TrimSpace(s.settings.Get("APNS_TOPIC"))
	off := ""
	var cfg *apns.Config
	if keyID == "" || teamID == "" || strings.TrimSpace(rawKey) == "" {
		off = "APNS_KEY_ID, APNS_TEAM_ID and APNS_PRIVATE_KEY are not all set"
	} else if k, err := apns.ParseKey(rawKey); err != nil {
		off = "APNS_PRIVATE_KEY can't be read"
	} else {
		cfg = &apns.Config{KeyID: keyID, TeamID: teamID, Topic: topic, Key: k}
	}
	s.mu.Lock()
	if off != s.offReason {
		if off != "" {
			s.logger.InfoContext(ctx, "push notifications are off", "reason", off)
		}
		s.offReason = off
	}
	s.mu.Unlock()
	if cfg == nil {
		return nil
	}
	sum := sha256.Sum256([]byte(keyID + "\x00" + teamID + "\x00" + topic + "\x00" + rawKey))
	return s.clients.get(hex.EncodeToString(sum[:]), true, func() *apns.Client { return apns.New(*cfg, s.opts) })
}

// sendDueTo handles notifications not yet handled (only these users' when
// only is set: tests) and returns how many pushes APNs accepted.
func (s *PushService) sendDueTo(ctx context.Context, only []uuid.UUID) (int, error) {
	client := s.client(ctx)
	if client == nil {
		// Nothing can be sent: mark everything, so setting push up later
		// doesn't send old news.
		_, err := repos.MarkUnpushableNotifications(ctx, s.pool, only, time.Now().Add(time.Hour), pushMarkBatch)
		return 0, err
	}
	if _, err := repos.MarkUnpushableNotifications(ctx, s.pool, only, time.Now().Add(-pushMaxAge), pushMarkBatch); err != nil {
		return 0, err
	}
	claimed, err := repos.ClaimPushNotifications(ctx, s.pool, only, pushBatch)
	if err != nil || len(claimed) == 0 {
		return 0, err
	}
	byUser, users, err := s.wanted(ctx, claimed)
	if err != nil {
		return 0, err
	}
	devices, err := repos.LivePushDevices(ctx, s.pool, users)
	if err != nil {
		return 0, err
	}
	sent := 0
	for _, uid := range users {
		if len(devices[uid]) == 0 {
			continue
		}
		badge, err := repos.UnreadNotificationCount(ctx, s.pool, uid)
		if err != nil {
			return sent, err
		}
		payloads := pushPayloads(byUser[uid], badge)
		for _, d := range devices[uid] {
			sent += s.sendToDevice(ctx, client, d, payloads)
		}
	}
	return sent, nil
}

// wanted keeps the claimed notifications their recipients want pushed, by
// user in the order they arrived.
func (s *PushService) wanted(ctx context.Context, claimed []repos.PushNotification) (map[uuid.UUID][]repos.PushNotification, []uuid.UUID, error) {
	byUser := map[uuid.UUID][]repos.PushNotification{}
	var users []uuid.UUID
	prefs := map[string]bool{}
	for _, n := range claimed {
		category := pushCategory(n.Kind)
		if neverPushed[category] {
			continue
		}
		if category != "" {
			k := n.UserID.String() + ":" + category
			want, seen := prefs[k]
			if !seen {
				var err error
				if want, err = repos.UserWantsEmail(ctx, s.pool, n.UserID, category); err != nil {
					if errors.Is(err, repos.ErrNotFound) {
						continue // the account is gone
					}
					return nil, nil, err
				}
				prefs[k] = want
			}
			if !want {
				continue
			}
		}
		if _, ok := byUser[n.UserID]; !ok {
			users = append(users, n.UserID)
		}
		byUser[n.UserID] = append(byUser[n.UserID], n)
	}
	return byUser, users, nil
}

// pushPayloads is what one person gets for their notifications in a tick: one
// push each, or a single summary when there are many.
func pushPayloads(ns []repos.PushNotification, badge int) []apns.Payload {
	if len(ns) > pushGroupAbove {
		newest := ns[len(ns)-1]
		return []apns.Payload{{Title: fmt.Sprintf("You have %d updates", len(ns)), Badge: badge, Link: newest.Link, ID: newest.ID.String()}}
	}
	out := make([]apns.Payload, 0, len(ns))
	for _, n := range ns {
		out = append(out, apns.Payload{Title: pushTitle(n.Kind), Badge: badge, Link: n.Link, ID: n.ID.String()})
	}
	return out
}

// sendToDevice sends the payloads to one device and returns how many APNs
// accepted. A gone token disables the device and stops there; any other
// failure is counted against the loop and the next payload is still tried.
func (s *PushService) sendToDevice(ctx context.Context, client *apns.Client, d repos.PushDevice, payloads []apns.Payload) int {
	sent := 0
	for _, p := range payloads {
		gone := false
		err := safego.Call(ctx, "push to device", func() error {
			// The phone may have signed in to another account since the
			// devices were read: never send this account's news there.
			live, err := repos.PushDeviceStillLive(ctx, s.pool, d.ID, d.UserID)
			if err != nil || !live {
				gone = err == nil
				return err
			}
			err = client.Send(ctx, apns.Device{Token: d.Token, Environment: d.Environment}, p)
			if errors.Is(err, apns.ErrGone) {
				gone = true
				return repos.DisablePushDevice(ctx, s.pool, d.ID, d.UserID)
			}
			if err != nil {
				return err
			}
			sent++
			return repos.TouchPushDevice(ctx, s.pool, d.ID)
		})
		if err != nil && ctx.Err() == nil {
			metrics.Fail(ctx, err)
			s.logger.WarnContext(ctx, "push failed", "device", d.ID, "err", err)
		}
		if gone {
			break
		}
	}
	return sent
}
