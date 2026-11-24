package service

import (
	"context"
	"fmt"
	"maps"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/emailtpl"
	"github.com/productexit/productexit/server/internal/repos"
)

// notice is one event a user should hear about: an email in the outbox and an
// entry in their notification centre, written in the caller's transaction so
// neither exists without the event, and neither is lost to a crash.
type notice struct {
	userID uuid.UUID
	key    string // an emailtpl template key; also the notification's kind
	// dedupe makes the event idempotent, e.g. "<offerId>" for offer_received.
	// The outbox key is "<key>:<dedupe>".
	dedupe string
	path   string            // deep link, relative to the site
	title  string            // in-app headline
	body   string            // in-app detail
	data   map[string]string // template values; Name and URL are added when it is sent
	// sendAfter delays the email (batching). The notification appears at once.
	sendAfter time.Time
}

// enqueue writes the email and the notification. A recipient who has turned
// the category off still gets a "skipped" outbox row, so the decision is
// visible and the event can't be queued twice. Emails marked always ignore the
// preference.
func enqueue(ctx context.Context, tx repos.DBTX, n notice) error {
	def, ok := emailtpl.Lookup(n.key)
	if !ok {
		return fmt.Errorf("enqueue: unknown email template %q", n.key)
	}
	status := repos.OutboxPending
	if !def.Always && def.Category != "" {
		want, err := repos.UserWantsEmail(ctx, tx, n.userID, def.Category)
		if err != nil {
			return err
		}
		if !want {
			status = repos.OutboxSkipped
		}
	}
	data := maps.Clone(n.data)
	if data == nil {
		data = map[string]string{}
	}
	data["Path"] = n.path
	if n.sendAfter.IsZero() {
		n.sendAfter = time.Now()
	}
	queued, err := repos.EnqueueEmail(ctx, tx, repos.NewEmail{
		UserID: n.userID, TemplateKey: n.key, Data: data, DedupeKey: n.key + ":" + n.dedupe,
		Status: status, SendAfter: n.sendAfter,
	})
	if err != nil || !queued {
		return err // already recorded: the notification exists too
	}
	return repos.InsertNotification(ctx, tx, repos.NewNotification{
		UserID: n.userID, Kind: n.key, Title: n.title, Body: n.body, Link: n.path,
	})
}

// shownName is a listing's name as userID may see it: a placeholder while its
// NDA hides the identity from them.
func shownName(ctx context.Context, db repos.DBTX, listingID, userID uuid.UUID) (string, error) {
	return repos.ListingNameFor(ctx, db, listingID, userID)
}

func listingPath(id uuid.UUID) string { return "/listings/" + id.String() }
func dealPath(id uuid.UUID) string    { return "/deals/" + id.String() }

// dealNote describes an event on a deal and who hears about it.
type dealNote struct {
	key    string
	to     []string // "buyer" and/or "seller"
	suffix string   // appended to the dedupe key, for events that can repeat
	title  string   // {Listing} is replaced with the name this recipient may see
	body   string
	extra  map[string]string            // template values for everyone
	byRole map[string]map[string]string // template values for one side
}

// notifyDeal queues a deal event for each named party.
func notifyDeal(ctx context.Context, tx repos.DBTX, dealID uuid.UUID, n dealNote) error {
	p, err := repos.GetDealParties(ctx, tx, dealID)
	if err != nil {
		return err
	}
	for _, role := range n.to {
		uid, other := p.BuyerID, p.SellerName
		if role == "seller" {
			uid, other = p.SellerID, p.BuyerName
		}
		name, err := shownName(ctx, tx, p.ListingID, uid)
		if err != nil {
			return err
		}
		data := map[string]string{"Listing": name, "Amount": formatUSD(p.AmountCents), "Other": other}
		maps.Copy(data, n.extra)
		maps.Copy(data, n.byRole[role])
		err = enqueue(ctx, tx, notice{
			userID: uid, key: n.key, dedupe: dealID.String() + ":" + role + n.suffix,
			path: dealPath(dealID), title: strings.ReplaceAll(n.title, "{Listing}", name), body: n.body, data: data,
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// eventSuffix makes a dedupe key unique to this occurrence of an event that
// can happen again (an item sent, retracted and sent once more).
func eventSuffix() string { return ":" + strconv.FormatInt(time.Now().UnixNano(), 36) }

// plainPreview turns a markdown message into at most max characters of plain
// text: formatting marks removed, whitespace collapsed.
func plainPreview(markdown string, max int) string {
	var b strings.Builder
	inLink, inURL := false, false
	runes := []rune(markdown)
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		switch {
		case inURL:
			if r == ')' {
				inURL = false
			}
		case r == ']' && inLink && i+1 < len(runes) && runes[i+1] == '(':
			inLink, inURL = false, true
			i++
		case r == '[':
			inLink = true
		case r == ']':
		case strings.ContainsRune("*_~`#>|", r):
		case r == '!' && i+1 < len(runes) && runes[i+1] == '[':
		default:
			b.WriteRune(r)
		}
	}
	text := strings.Join(strings.Fields(b.String()), " ")
	if r := []rune(text); len(r) > max {
		return strings.TrimSpace(string(r[:max-1])) + "…"
	}
	return text
}

// emailOnly is an email without a bell entry, for events that already have one.
type emailOnly struct {
	userID uuid.UUID
	key    string
	dedupe string
	path   string
	data   map[string]string
}

// enqueueEmailOnly queues the email, honouring the recipient's preference the
// way enqueue does, but writes no notification.
func enqueueEmailOnly(ctx context.Context, tx repos.DBTX, e emailOnly) error {
	def, ok := emailtpl.Lookup(e.key)
	if !ok {
		return fmt.Errorf("enqueueEmailOnly: unknown email template %q", e.key)
	}
	status := repos.OutboxPending
	if !def.Always && def.Category != "" {
		want, err := repos.UserWantsEmail(ctx, tx, e.userID, def.Category)
		if err != nil {
			return err
		}
		if !want {
			status = repos.OutboxSkipped
		}
	}
	data := maps.Clone(e.data)
	if data == nil {
		data = map[string]string{}
	}
	data["Path"] = e.path
	_, err := repos.EnqueueEmail(ctx, tx, repos.NewEmail{
		UserID: e.userID, TemplateKey: e.key, Data: data, DedupeKey: e.key + ":" + e.dedupe, Status: status, SendAfter: time.Now(),
	})
	return err
}
