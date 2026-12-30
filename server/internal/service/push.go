package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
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
	// pushMaxDevices is how many devices one account keeps; registering
	// another removes the least recently used.
	pushMaxDevices = 10
	// pushRetryDelay is the wait before the one retry of a busy answer.
	pushRetryDelay = 500 * time.Millisecond
	// pushBusyStop different devices in a row still busy after their retry
	// end the tick.
	pushBusyStop = 3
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
	emailtpl.DealMessage:               "New message in a deal",
	emailtpl.DealHandoverItemSent:      "A handover item was sent",
	emailtpl.DealHandoverItemConfirmed: "A handover item was confirmed",
	emailtpl.DealInspectionStarted:     "Inspection has started",
	emailtpl.DealCompleted:             "Your deal is complete",
	emailtpl.SaleVisibilityAsk:         "Choose how your sale is shown",
	emailtpl.DealCancelled:             "A deal was cancelled",
	emailtpl.DealRefunded:              "A deal was refunded",
	emailtpl.DealEarnoutWaiting:        "An earnout is waiting for figures",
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
	emailtpl.ChannelReviewApproved:   "Your channel's revenue was reviewed",
	emailtpl.ChannelReviewDeclined:   "Your revenue review was declined",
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

	badKey string // hash of the unreadable credentials last reported

	retryDelay     time.Duration
	testBeforeUser func(uuid.UUID)                                                     // tests: called before each person's pushes
	testBeforeSend func(repos.PushDevice)                                              // tests: called before each device's re-check
	stillLive      func(ctx context.Context, deviceID, userID uuid.UUID) (bool, error) // repos.PushDeviceStillLive; tests replace it
}

// pushTick is one tick's state across people and devices.
type pushTick struct {
	busy []uuid.UUID // different devices in a row still busy after their retry
	stop bool        // end the tick: credentials refused, or APNs struggling
}

// deviceBusy records a device still busy after its retry. pushBusyStop
// different devices in a row mean APNs itself is struggling.
func (t *pushTick) deviceBusy(id uuid.UUID) {
	if !slices.Contains(t.busy, id) {
		t.busy = append(t.busy, id)
	}
	if len(t.busy) >= pushBusyStop {
		t.stop = true
	}
}

// answered records a clear APNs answer (accepted, gone or refused): APNs is
// working, so the busy run starts again.
func (t *pushTick) answered() { t.busy = t.busy[:0] }

// NewPushService creates a PushService. settings holds the APNS_* values,
// read on every tick so a change in the admin portal applies at once.
func NewPushService(pool *pgxpool.Pool, logger *slog.Logger, settings Settings) *PushService {
	s := &PushService{pool: pool, logger: logger, settings: settings, retryDelay: pushRetryDelay}
	s.stillLive = func(ctx context.Context, deviceID, userID uuid.UUID) (bool, error) {
		return repos.PushDeviceStillLive(ctx, s.pool, deviceID, userID)
	}
	return s
}

// topic is the APNs topic of an app; empty means the client's own.
func (s *PushService) topic(app string) string {
	if app != repos.AppAdmin {
		return ""
	}
	if t := strings.TrimSpace(s.settings.Get("APNS_ADMIN_TOPIC")); t != "" {
		return t
	}
	return apns.DefaultAdminTopic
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
	return s.RegisterFor(ctx, userID, token, environment, repos.AppMarketplace)
}

// RegisterFor is Register for one of the apps. Only staff can register the
// admin app.
func (s *PushService) RegisterFor(ctx context.Context, userID uuid.UUID, token, environment, app string) error {
	switch app {
	case "", repos.AppMarketplace: // the marketplace app doesn't say which it is
		app = repos.AppMarketplace
	case repos.AppAdmin:
		if err := s.requireStaff(ctx, userID); err != nil {
			return err
		}
	default:
		return apierr.Validation("app must be marketplace or admin.")
	}
	token = strings.ToLower(strings.TrimSpace(token))
	if !deviceTokenRE.MatchString(token) {
		return apierr.Validation("token must be the APNs device token in hex.")
	}
	if environment != apns.Sandbox && environment != apns.Production {
		return apierr.Validation("environment must be sandbox or production.")
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		return repos.RegisterPushDevice(ctx, tx, userID, token, environment, app, pushMaxDevices)
	})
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
			safego.Run(ctx, "staff alert sender", func() {
				if _, err := s.sendStaffAlerts(ctx, nil); err != nil && ctx.Err() == nil {
					metrics.Fail(ctx, err)
					s.logger.ErrorContext(ctx, "send staff alerts", "err", err)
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
	sum := sha256.Sum256([]byte(keyID + "\x00" + teamID + "\x00" + topic + "\x00" + rawKey))
	credentials := hex.EncodeToString(sum[:])
	off := ""
	var cfg *apns.Config
	if keyID == "" || teamID == "" || strings.TrimSpace(rawKey) == "" {
		off = "APNS_KEY_ID, APNS_TEAM_ID and APNS_PRIVATE_KEY are not all set"
	} else if k, err := apns.ParseKey(rawKey); err != nil {
		off = "APNS_PRIVATE_KEY is set but unreadable"
		s.mu.Lock()
		report := s.badKey != credentials
		s.badKey = credentials
		s.mu.Unlock()
		if report {
			// Someone meant to turn push on: say so loudly, once per key.
			metrics.Fail(ctx, errors.New("push: "+off))
			s.logger.ErrorContext(ctx, "push notifications are off", "reason", off)
		}
	} else {
		cfg = &apns.Config{KeyID: keyID, TeamID: teamID, Topic: topic, Key: k}
	}
	s.mu.Lock()
	if off != s.offReason {
		if off != "" && cfg == nil && !strings.Contains(off, "unreadable") {
			s.logger.InfoContext(ctx, "push notifications are off", "reason", off)
		}
		s.offReason = off
	}
	if cfg != nil {
		s.badKey = ""
	}
	s.mu.Unlock()
	if cfg == nil {
		return nil
	}
	return s.clients.get(credentials, true, func() *apns.Client { return apns.New(*cfg, s.opts) })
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
	// A key APNs refused waits before signing again: claim nothing until it
	// can try, so rows aren't marked for pushes that won't be sent.
	if err := client.Ready(); err != nil {
		if errors.Is(err, apns.ErrCredentials) {
			return 0, nil
		}
		return 0, err
	}
	claimed, err := repos.ClaimPushNotifications(ctx, s.pool, only, pushBatch)
	if err != nil || len(claimed) == 0 {
		return 0, err
	}
	byUser := map[uuid.UUID][]repos.PushNotification{}
	var users []uuid.UUID
	for _, n := range claimed {
		if _, ok := byUser[n.UserID]; !ok {
			users = append(users, n.UserID)
		}
		byUser[n.UserID] = append(byUser[n.UserID], n)
	}
	sent := 0
	tick := &pushTick{}
	for i, uid := range users {
		if tick.stop {
			// Credentials refused, or APNs struggling: the people not reached
			// yet go next tick (the 1-hour cutoff still applies).
			s.release(ctx, byUser, users[i:])
			break
		}
		// One person's failure (a bad row, a database error, a panic) is
		// counted, and the others in the batch still get theirs.
		n := 0
		err := safego.Call(ctx, "push to user", func() error {
			var err error
			n, err = s.sendToUser(ctx, client, uid, byUser[uid], tick)
			return err
		})
		sent += n
		if err != nil && ctx.Err() == nil {
			metrics.Fail(ctx, err)
			s.logger.ErrorContext(ctx, "push to user", "user", uid, "err", err)
		}
	}
	return sent, nil
}

// release hands the claimed notifications of these people back for the next tick.
func (s *PushService) release(ctx context.Context, byUser map[uuid.UUID][]repos.PushNotification, users []uuid.UUID) {
	var ids []uuid.UUID
	for _, uid := range users {
		for _, n := range byUser[uid] {
			ids = append(ids, n.ID)
		}
	}
	if err := repos.ReleasePushNotifications(ctx, s.pool, ids); err != nil && ctx.Err() == nil {
		metrics.Fail(ctx, err)
		s.logger.ErrorContext(ctx, "release push notifications", "err", err)
	}
}

// sendToUser pushes one person's notifications from this tick to each of
// their live devices, until the tick stops.
func (s *PushService) sendToUser(ctx context.Context, client *apns.Client, userID uuid.UUID, ns []repos.PushNotification, tick *pushTick) (sent int, err error) {
	if s.testBeforeUser != nil {
		s.testBeforeUser(userID)
	}
	ns, err = s.wanted(ctx, userID, ns)
	if err != nil || len(ns) == 0 {
		return 0, err
	}
	devices, err := repos.LivePushDevices(ctx, s.pool, []uuid.UUID{userID}, repos.AppMarketplace)
	if err != nil || len(devices[userID]) == 0 {
		return 0, err
	}
	badge, err := repos.UnreadNotificationCount(ctx, s.pool, userID)
	if err != nil {
		s.logger.WarnContext(ctx, "push badge", "err", err)
		badge = 0
	}
	payloads := pushPayloads(ns, badge)
	for _, d := range devices[userID] {
		if tick.stop {
			break
		}
		sent += s.sendToDevice(ctx, client, d, payloads, tick)
	}
	return sent, nil
}

// wanted keeps the notifications the person wants pushed: never the
// never-pushed categories, and only kinds whose email preference is on.
func (s *PushService) wanted(ctx context.Context, userID uuid.UUID, ns []repos.PushNotification) ([]repos.PushNotification, error) {
	var out []repos.PushNotification
	prefs := map[string]bool{}
	for _, n := range ns {
		category := pushCategory(n.Kind)
		if neverPushed[category] {
			continue
		}
		if category != "" {
			want, seen := prefs[category]
			if !seen {
				var err error
				if want, err = repos.UserWantsEmail(ctx, s.pool, userID, category); err != nil {
					if errors.Is(err, repos.ErrNotFound) {
						return nil, nil // the account is gone
					}
					return nil, err
				}
				prefs[category] = want
			}
			if !want {
				continue
			}
		}
		out = append(out, n)
	}
	return out, nil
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
// accepted. A gone token disables the device and stops there. A busy answer
// from APNs (429, 500, 503, a timeout) is tried once more after a short wait,
// after the device is checked again, and never in a later tick; still busy,
// that push is skipped for this device and the tick goes on (pushTick ends it
// after pushBusyStop different devices in a row). The retry carries the same
// apns-collapse-id, so if a timed-out first try did arrive, the phone shows it
// once. A database error is a plain failure, never retried. Refused
// credentials end the tick.
func (s *PushService) sendToDevice(ctx context.Context, client *apns.Client, d repos.PushDevice, payloads []apns.Payload, tick *pushTick) (sent int) {
	device := apns.Device{Token: d.Token, Environment: d.Environment, Topic: s.topic(d.App)}
	// The phone may have signed in to another account, or this one signed
	// out, since the devices were read: never send there. Checked before the
	// first try and again before the retry.
	live := func() (bool, error) {
		if s.testBeforeSend != nil {
			s.testBeforeSend(d)
		}
		return s.stillLive(ctx, d.ID, d.UserID)
	}
	for _, p := range payloads {
		if tick.stop {
			break
		}
		done := false
		err := safego.Call(ctx, "push to device", func() error {
			if ok, err := live(); err != nil || !ok {
				done = true
				return err
			}
			err := client.Send(ctx, device, p)
			if apns.Retryable(err) && ctx.Err() == nil {
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-time.After(s.retryDelay):
				}
				if ok, err := live(); err != nil || !ok {
					done = true
					return err
				}
				if err = client.Send(ctx, device, p); apns.Retryable(err) {
					tick.deviceBusy(d.ID) // skip this push for this device
					return err
				}
			}
			switch {
			case errors.Is(err, apns.ErrCredentials):
				done, tick.stop = true, true
				return err
			case errors.Is(err, apns.ErrGone):
				tick.answered()
				done = true
				return repos.DisablePushDevice(ctx, s.pool, d.ID, d.UserID)
			case err != nil:
				tick.answered()
				return err
			}
			tick.answered()
			sent++
			return repos.TouchPushDevice(ctx, s.pool, d.ID)
		})
		if err != nil && ctx.Err() == nil {
			metrics.Fail(ctx, err)
			s.logger.WarnContext(ctx, "push failed", "device", d.ID, "err", err)
		}
		if done {
			break
		}
	}
	return sent
}
