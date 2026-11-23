package service

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// publishedListing inserts a product with a published listing owned by seller.
func publishedListing(t *testing.T, pool *pgxpool.Pool, seller uuid.UUID, status string) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	var productID, listingID uuid.UUID
	if err := pool.QueryRow(ctx, `
		INSERT INTO products (owner_id, name, tagline, category, billing_model, stage, started_on)
		VALUES ($1, 'Msgtest', 'A product.', 'developer_tools', 'subscription', 'post_revenue', '2024-01-01') RETURNING id`,
		seller).Scan(&productID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO listings (product_id, status, asking_price_cents, published_at)
		VALUES ($1, $2, 1000000, now()) RETURNING id`, productID, status).Scan(&listingID); err != nil {
		t.Fatal(err)
	}
	return listingID
}

var pngBytes = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00\x1f\x15\xc4\x89")

func TestInquiryThread(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	msgs := NewMessageService(pool)

	seller, buyer, stranger := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer"), newUser(t, pool, "Stranger")
	cleanupUsers(t, pool, seller, buyer, stranger)
	listing := publishedListing(t, pool, seller, "published")
	draft := publishedListing(t, pool, seller, "draft")
	_ = draft

	// Rules for starting a thread.
	if _, err := msgs.Inquire(ctx, seller, listing, "hi me", nil); err == nil {
		t.Fatal("sellers cannot message themselves")
	}
	if _, err := msgs.Inquire(ctx, buyer, listing, "  ", nil); err == nil {
		t.Fatal("an empty message must fail")
	}
	if _, err := msgs.Inquire(ctx, buyer, listing, strings.Repeat("x", 4001), nil); err == nil {
		t.Fatal("an over-long message must fail")
	}
	if _, err := msgs.Inquire(ctx, buyer, uuid.New(), "hello", nil); err == nil {
		t.Fatal("unknown listing must fail")
	}

	// A file is sniffed, not trusted: a script named .png is not previewable.
	sent, err := msgs.Inquire(ctx, buyer, listing, "Is the **MRR** verified? See https://example.com",
		[]UploadedFile{{Filename: "../../shot.png", Data: pngBytes}, {Filename: "x.png", Data: []byte("<script>alert(1)</script>")}})
	if err != nil {
		t.Fatal(err)
	}
	again, err := msgs.Inquire(ctx, buyer, listing, "Following up", nil)
	if err != nil || again.ConversationID != sent.ConversationID {
		t.Fatalf("asking again must continue the thread: %v %v", again, err)
	}

	// Notification: the seller has an unread thread, the buyer does not.
	if n, _ := msgs.UnreadCount(ctx, seller); n != 1 {
		t.Fatalf("seller unread = %d, want 1", n)
	}
	if n, _ := msgs.UnreadCount(ctx, buyer); n != 0 {
		t.Fatalf("buyer unread = %d, want 0", n)
	}

	// Strangers learn nothing.
	if _, err := msgs.Conversation(ctx, stranger, sent.ConversationID); err == nil {
		t.Fatal("a stranger must not read the thread")
	}
	if _, err := msgs.Reply(ctx, stranger, sent.ConversationID, "boo", nil); err == nil {
		t.Fatal("a stranger must not reply")
	}

	conv, err := msgs.Conversation(ctx, seller, sent.ConversationID)
	if err != nil {
		t.Fatal(err)
	}
	if conv.Role != "seller" || conv.Other.DisplayName != "Buyer" || conv.UnreadCount != 2 || len(conv.Messages) != 2 {
		t.Fatalf("seller view = %+v", conv.ConversationSummary)
	}
	first := conv.Messages[0]
	if len(first.Attachments) != 2 || first.Attachments[0].Filename != "shot.png" ||
		!first.Attachments[0].Previewable || first.Attachments[1].Previewable {
		t.Fatalf("attachments = %+v", first.Attachments)
	}
	file, err := msgs.Attachment(ctx, seller, first.Attachments[0].ID)
	if err != nil || file.ContentType != "image/png" || !bytes.Equal(file.Data, pngBytes) {
		t.Fatalf("attachment = %+v, %v", file, err)
	}
	if _, err := msgs.Attachment(ctx, stranger, first.Attachments[0].ID); err == nil {
		t.Fatal("a stranger must not fetch files")
	}

	if err := msgs.MarkRead(ctx, seller, sent.ConversationID); err != nil {
		t.Fatal(err)
	}
	if n, _ := msgs.UnreadCount(ctx, seller); n != 0 {
		t.Fatalf("seller unread after read = %d", n)
	}

	// Reply notifies the buyer.
	if _, err := msgs.Reply(ctx, seller, sent.ConversationID, "Yes, via Stripe.", nil); err != nil {
		t.Fatal(err)
	}
	if n, _ := msgs.UnreadCount(ctx, buyer); n != 1 {
		t.Fatalf("buyer unread = %d, want 1", n)
	}

	// Like: others' messages only, and it toggles.
	if err := msgs.SetLike(ctx, buyer, first.ID, true); err == nil {
		t.Fatal("cannot like your own message")
	}
	if err := msgs.SetLike(ctx, seller, first.ID, true); err != nil {
		t.Fatal(err)
	}
	if err := msgs.SetLike(ctx, seller, first.ID, true); err != nil {
		t.Fatal("liking twice is idempotent:", err)
	}
	if err := msgs.SetLike(ctx, stranger, first.ID, true); err == nil {
		t.Fatal("strangers cannot like")
	}
	conv, _ = msgs.Conversation(ctx, seller, sent.ConversationID)
	if conv.Messages[0].LikeCount != 1 || !conv.Messages[0].LikedByMe {
		t.Fatalf("like state = %+v", conv.Messages[0])
	}
	if err := msgs.SetLike(ctx, seller, first.ID, false); err != nil {
		t.Fatal(err)
	}

	// Report: valid reason, not your own, idempotent.
	if err := msgs.Report(ctx, seller, first.ID, "nonsense", ""); err == nil {
		t.Fatal("bad reason must fail")
	}
	if err := msgs.Report(ctx, buyer, first.ID, "spam", ""); err == nil {
		t.Fatal("cannot report your own message")
	}
	for range 2 {
		if err := msgs.Report(ctx, seller, first.ID, "scam", "asked for money"); err != nil {
			t.Fatal(err)
		}
	}
	conv, _ = msgs.Conversation(ctx, seller, sent.ConversationID)
	if !conv.Messages[0].ReportedByMe {
		t.Fatal("report state missing")
	}

	// Drafts are not discussable.
	if _, err := msgs.Inquire(ctx, buyer, draft, "hello", nil); err == nil {
		t.Fatal("draft listings must 404")
	}

	list, err := msgs.Conversations(ctx, buyer)
	if err != nil || len(list) != 1 || list[0].Role != "buyer" || list[0].ListingName != "Msgtest" {
		t.Fatalf("inbox = %+v %v", list, err)
	}
}
