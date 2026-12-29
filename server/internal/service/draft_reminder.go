package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/productexit/productexit/server/internal/emailtpl"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/safego"
)

const (
	// draftReminderAfter is how long after a draft was started its seller is
	// reminded about it.
	draftReminderAfter = 5 * 24 * time.Hour
	// draftReminderQuiet is how long a draft must have gone without an edit:
	// someone still working on it needs no reminder.
	draftReminderQuiet = 2 * 24 * time.Hour
	// Reminders are queued during the seller's day.
	draftReminderFromHour, draftReminderToHour = 9, 18
)

// queueDraftReminders reminds sellers, once per draft, about listings they
// started and never finished.
func (s *AnalyticsService) queueDraftReminders(ctx context.Context, now time.Time) error {
	channels, err := channelListingsEnabled(ctx, s.pool)
	if err != nil {
		return err
	}
	sellers, err := repos.SellersWithForgottenDrafts(ctx, s.pool, now.Add(-draftReminderAfter), now.Add(-draftReminderQuiet), channels)
	if err != nil {
		return err
	}
	return safego.Each(ctx, "draft reminder", sellers, func(u repos.DraftSeller) error {
		loc, err := time.LoadLocation(u.Timezone)
		if err != nil {
			loc = time.UTC
		}
		if h := now.In(loc).Hour(); h < draftReminderFromHour || h >= draftReminderToHour {
			return nil
		}
		return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
			return remindAboutDrafts(ctx, tx, u.ID, now, channels)
		})
	})
}

// remindAboutDrafts queues one reminder covering every draft the seller has
// left alone, as long as one of them is old enough.
func remindAboutDrafts(ctx context.Context, tx pgx.Tx, sellerID uuid.UUID, now time.Time, channels bool) error {
	drafts, err := repos.LockForgottenDrafts(ctx, tx, sellerID, now.Add(-draftReminderQuiet), channels)
	if err != nil {
		return err
	}
	// Oldest first. Another instance may have just taken them.
	if len(drafts) == 0 || drafts[0].StartedAt.After(now.Add(-draftReminderAfter)) {
		return nil
	}
	ids := make([]uuid.UUID, len(drafts))
	forgotten := make(map[uuid.UUID]bool, len(drafts))
	for i, d := range drafts {
		ids[i], forgotten[d.ListingID] = d.ListingID, true
	}
	products, err := repos.StudioProducts(ctx, tx, sellerID, nil)
	if err != nil {
		return err
	}
	var names, steps []string
	path := "/studio"
	for _, p := range products {
		if p.ListingID == nil || !forgotten[*p.ListingID] {
			continue
		}
		name := strings.Join(strings.Fields(p.Card.Name), " ")
		names = append(names, name)
		steps = append(steps, name+"\n"+draftStepsLeft(Readiness(p.Ready)))
		path = studioListingPath(p.Card.ID)
	}
	if err := repos.MarkDraftsReminded(ctx, tx, ids); err != nil || len(names) == 0 {
		return err
	}
	listing, title, body := names[0], names[0]+" is still a draft", "Your draft is saved. Finish it whenever you're ready."
	if len(names) > 1 {
		listing, path = fmt.Sprintf("your %d drafts", len(names)), "/studio"
		title, body = fmt.Sprintf("You have %d unfinished listings", len(names)), "Your drafts are saved. Finish them whenever you're ready."
	}
	return enqueue(ctx, tx, notice{
		userID: sellerID, key: emailtpl.DraftReminder, dedupe: ids[0].String(),
		path: path, title: title, body: body,
		data: map[string]string{"Listing": listing, "Drafts": strings.Join(steps, "\n\n")},
	})
}

// draftStepsLeft lists the required steps a draft still needs, one per line.
func draftStepsLeft(items []models.ReadinessItem) string {
	var b strings.Builder
	for _, it := range items {
		if !it.Done && !it.Optional {
			b.WriteString("\n- " + draftStep(it.Key))
		}
	}
	if b.Len() == 0 {
		return "Every required step is done. All that's left is to publish it."
	}
	return "Still to do:" + b.String()
}

// draftStep names a required checklist step, as the Studio does (readinessTitle in
// the web app's studio-listing-page.tsx).
func draftStep(key string) string {
	switch key {
	case models.ReadyDomain:
		return "Verify domain ownership"
	case models.ReadyAccounts:
		return "Inventory third-party accounts"
	case models.ReadyListingCopy:
		return "Write the listing"
	case models.ReadyPrice:
		return "Confirm price and format"
	case models.ReadyHandoverTerms:
		return "Sign handover terms"
	case models.ReadyChannelDetails:
		return "Add the channel's details"
	case models.ReadyChannelReview:
		return "Get your revenue reviewed"
	default:
		return strings.ReplaceAll(key, "_", " ")
	}
}
