package service

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/mailer"
	"github.com/productexit/productexit/server/internal/mailer/mailertest"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

// An NDA that hides the seller keeps their name and account id out of
// everything the buyer can read until the seller approves them.
func TestNDAHidesTheSellerUntilApproved(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	smtp := mailertest.Start(t)
	m := mailer.New(mapSettings{"SMTP_HOST": smtp.Host, "SMTP_PORT": smtp.Port, "EMAIL_FROM": "no-reply@example.com"})
	msgs, blocks, listings := NewMessageService(pool), NewBlockService(pool), NewListingService(pool)
	notes := NewNotificationService(pool, nil, m, "https://productexit.test", "test-secret")

	const name = "Quillon Vantongeren"
	seller, buyer := newUser(t, pool, name), newUser(t, pool, "Alex Buyer")
	cleanupUsers(t, pool, seller, buyer)
	listing := publishedListing(t, pool, seller, "published")
	exec(t, pool, `UPDATE products SET nda_mode = 'builtin', nda_hidden = '{seller}' WHERE owner_id = $1`, seller)

	// everything is all the buyer can read about this seller, as JSON.
	everything := func() string {
		t.Helper()
		out := map[string]any{}
		add := func(key string, v any, err error) {
			t.Helper()
			if err != nil {
				t.Fatalf("%s: %v", key, err)
			}
			out[key] = v
		}
		d, err := listings.Detail(ctx, listing, &buyer)
		add("listing", d, err)
		inbox, err := msgs.Conversations(ctx, buyer)
		add("inbox", inbox, err)
		for _, c := range inbox {
			thread, err := msgs.Conversation(ctx, buyer, c.ID)
			add("thread", thread, err)
		}
		blocked, err := blocks.List(ctx, buyer)
		add("blocked", blocked, err)
		sections, err := repos.ExportSections(ctx, pool, buyer)
		if err != nil {
			t.Fatal(err)
		}
		for file, doc := range sections {
			out[file] = json.RawMessage(doc)
		}
		raw, err := json.Marshal(out)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	wantHidden := func(when string) {
		t.Helper()
		all := everything()
		for _, secret := range []string{name, seller.String()} {
			if i := strings.Index(all, secret); i >= 0 {
				t.Fatalf("%s: the buyer can read %q: …%s", when, secret, all[max(0, i-200):min(len(all), i+60)])
			}
		}
	}
	wantHidden("before contact")

	// A thread, with a reply that is emailed.
	sent, err := msgs.Inquire(ctx, buyer, listing, "Is it still for sale?", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := msgs.Reply(ctx, seller, sent.ConversationID, "It is.", nil); err != nil {
		t.Fatal(err)
	}
	wantHidden("after a reply")
	thread, err := msgs.Conversation(ctx, buyer, sent.ConversationID)
	if err != nil || thread.Other.DisplayName != models.ConfidentialSeller || thread.Other.ID != listing || thread.Messages[1].SenderID != listing ||
		thread.Messages[0].SenderID != buyer {
		t.Fatalf("thread = %+v, %v", thread, err)
	}
	exec(t, pool, `UPDATE email_outbox SET send_after = now() WHERE user_id = $1 AND status = 'pending'`, buyer)
	if n, err := notes.sendDueTo(ctx, []uuid.UUID{buyer}); err != nil || n != 1 {
		t.Fatalf("sent %d emails, %v, want 1", n, err)
	}
	mail := smtp.Messages()
	if len(mail) != 1 || strings.Contains(mail[0], "Quillon") || !strings.Contains(mail[0], models.ConfidentialSeller) {
		t.Fatalf("email names the seller: %+v", mail)
	}
	// The seller sees who is asking, and themselves.
	if own, err := msgs.Conversation(ctx, seller, sent.ConversationID); err != nil || own.Other.ID != buyer || own.Messages[1].SenderID != seller {
		t.Fatalf("the seller's side = %+v, %v", own, err)
	}

	// Blocking works on the id the buyer was given, and doesn't reveal the name.
	if err := blocks.Block(ctx, buyer, thread.Other.ID); err != nil {
		t.Fatal(err)
	}
	wantBlocked(t, requireNotBlocked(ctx, pool, buyer, seller))
	wantHidden("after blocking")
	if thread, err = msgs.Conversation(ctx, buyer, sent.ConversationID); err != nil || !thread.BlockedByMe {
		t.Fatalf("blockedByMe = %v, %v, want true", thread.BlockedByMe, err)
	}
	list, err := blocks.List(ctx, buyer)
	if err != nil || len(list) != 1 || list[0].DisplayName != models.ConfidentialSeller {
		t.Fatalf("blocked list = %+v, %v", list, err)
	}
	if err := blocks.Unblock(ctx, buyer, list[0].UserID); err != nil {
		t.Fatal(err)
	}
	if err := requireNotBlocked(ctx, pool, buyer, seller); err != nil {
		t.Fatal(err)
	}
	// A listing id means nothing to someone who has no thread about it.
	stranger := newUser(t, pool, "Sam Stranger")
	cleanupUsers(t, pool, stranger)
	wantCode(t, blocks.Block(ctx, stranger, listing), "NOT_FOUND")

	// Waiting for a decision changes nothing; approval shows them everywhere.
	exec(t, pool, `INSERT INTO nda_signatures (product_id, listing_id, signer_id, kind, signed_name, agreement_text)
		SELECT product_id, id, $2, 'builtin', 'Alex Buyer', 'Agreement' FROM listings WHERE id = $1`, listing, buyer)
	wantHidden("while the NDA waits")
	if err := blocks.Block(ctx, buyer, listing); err != nil {
		t.Fatal(err)
	}
	exec(t, pool, `UPDATE nda_signatures SET status = 'approved' WHERE signer_id = $1`, buyer)
	d, err := listings.Detail(ctx, listing, &buyer)
	if err != nil || d.Seller.DisplayName != name || d.Seller.ID != seller || d.Seller.NameHidden {
		t.Fatalf("approved: seller = %+v, %v", d.Seller, err)
	}
	thread, err = msgs.Conversation(ctx, buyer, sent.ConversationID)
	if err != nil || thread.Other.DisplayName != name || thread.Other.ID != seller || thread.Messages[1].SenderID != seller {
		t.Fatalf("approved: thread = %+v, %v", thread, err)
	}
	if list, err = blocks.List(ctx, buyer); err != nil || len(list) != 1 || list[0].UserID != seller || list[0].DisplayName != name {
		t.Fatalf("approved: blocked list = %+v, %v", list, err)
	}
	// A page opened before approval still holds the old id.
	if err := blocks.Unblock(ctx, buyer, listing); err != nil {
		t.Fatal(err)
	}
	if err := requireNotBlocked(ctx, pool, buyer, seller); err != nil {
		t.Fatal(err)
	}
}
