package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/emailtpl"
	"github.com/productexit/productexit/server/internal/mailer"
	"github.com/productexit/productexit/server/internal/mailer/mailertest"
	"github.com/productexit/productexit/server/internal/repos"
)

func TestPlainPreview(t *testing.T) {
	got := plainPreview("**Hi** there,\n\n- see [the docs](https://example.com/x?y=1) and `code`\n> quote #tag", 300)
	if got != "Hi there, - see the docs and code quote tag" {
		t.Fatalf("preview = %q", got)
	}
	long := plainPreview(strings.Repeat("word ", 200), 300)
	if n := len([]rune(long)); n > 300 || !strings.HasSuffix(long, "…") {
		t.Fatalf("long preview has %d runes: %q", n, long)
	}
	if plainPreview("![](https://x/y.png)", 300) != "" {
		t.Fatal("an image-only message should have no preview")
	}
}

func TestUnsubscribeTokenRejectsForgeries(t *testing.T) {
	a := NewNotificationService(nil, nil, nil, "https://x", "secret-a")
	b := NewNotificationService(nil, nil, nil, "https://x", "secret-b")
	user := uuid.New()
	good := a.unsubscribeToken(user, emailtpl.CategoryOffers)
	if strings.ContainsAny(good, "+/= ") {
		t.Fatalf("token isn't URL safe: %q", good)
	}
	if cat, err := a.ParseUnsubscribe(good); err != nil || cat != emailtpl.CategoryOffers {
		t.Fatalf("ParseUnsubscribe = %q %v", cat, err)
	}
	for name, token := range map[string]string{
		"other secret": b.unsubscribeToken(user, emailtpl.CategoryOffers),
		"empty":        "",
		"no signature": strings.Split(good, ".")[0],
		"garbage":      "!!!.???",
		"swapped":      a.unsubscribeToken(uuid.New(), "offers")[:strings.Index(good, ".")] + "." + strings.Split(good, ".")[1],
	} {
		if _, err := a.Unsubscribe(context.Background(), token); err == nil {
			t.Errorf("%s: forged token accepted", name)
		}
		if _, err := a.ParseUnsubscribe(token); err == nil {
			t.Errorf("%s: forged token parsed", name)
		}
	}
	// A validly signed token for a category that doesn't exist is still refused.
	bad := a.unsubscribeToken(user, "everything")
	if _, err := a.Unsubscribe(context.Background(), bad); err == nil {
		t.Error("unknown category accepted")
	}
	if _, err := a.ParseUnsubscribe(bad); err == nil {
		t.Error("unknown category parsed")
	}
}

func outboxRows(t *testing.T, pool *pgxpool.Pool, user uuid.UUID, key string) []struct{ Status, Dedupe string } {
	t.Helper()
	rows, err := pool.Query(context.Background(),
		`SELECT status, dedupe_key FROM email_outbox WHERE user_id = $1 AND template_key = $2 ORDER BY created_at`, user, key)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []struct{ Status, Dedupe string }
	for rows.Next() {
		var r struct{ Status, Dedupe string }
		if err := rows.Scan(&r.Status, &r.Dedupe); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	return out
}

func TestOfferNotifications(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	smtp := mailertest.Start(t)
	m := mailer.New(mapSettings{"SMTP_HOST": smtp.Host, "SMTP_PORT": smtp.Port, "EMAIL_FROM": "no-reply@example.com"})
	notes := NewNotificationService(pool, nil, m, "https://productexit.test", "test-secret")
	offers := NewOfferService(pool)

	seller, buyer, buyer2 := newUser(t, pool, "Priya Seller"), newUser(t, pool, "Alex Buyer"), newUser(t, pool, "Sam Buyer")
	cleanupUsers(t, pool, seller, buyer, buyer2)
	listing := publishedListing(t, pool, seller, "published")
	var buyerEmail string
	if err := pool.QueryRow(ctx, `SELECT email FROM users WHERE id = $1`, buyer).Scan(&buyerEmail); err != nil {
		t.Fatal(err)
	}

	ref, err := offers.MakeOffer(ctx, buyer, listing, MakeOfferInput{AmountCents: 500_000, Message: "Happy to **move fast**."})
	if err != nil {
		t.Fatal(err)
	}
	rows := outboxRows(t, pool, seller, emailtpl.OfferReceived)
	if len(rows) != 1 || rows[0].Status != "pending" || rows[0].Dedupe != "offer_received:"+ref.ID.String() {
		t.Fatalf("outbox after an offer = %+v", rows)
	}
	if n, _ := notes.UnreadCount(ctx, seller); n != 1 {
		t.Fatalf("seller's bell = %d, want 1", n)
	}

	// The same event never queues twice, and doesn't add a second bell entry.
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		return notifyOffer(ctx, tx, offerEvent{key: emailtpl.OfferReceived, offerID: ref.ID, listingID: listing,
			buyerID: buyer, sellerID: seller, amount: moneyIn(500_000, "USD")})
	})
	if err != nil {
		t.Fatal(err)
	}
	if rows = outboxRows(t, pool, seller, emailtpl.OfferReceived); len(rows) != 1 {
		t.Fatalf("duplicate event queued %d rows", len(rows))
	}
	if n, _ := notes.UnreadCount(ctx, seller); n != 1 {
		t.Fatalf("duplicate event added a bell entry: %d", n)
	}

	// Delivery: a footer with a one-click unsubscribe, and no buyer address.
	if n, err := notes.sendDueTo(ctx, []uuid.UUID{seller}); err != nil || n != 1 {
		t.Fatalf("sent %d, %v", n, err)
	}
	msg := smtp.Messages()[0]
	for _, want := range []string{
		"$5,000", "Alex Buyer", "https://productexit.test/studio/offers", "move fast",
		"List-Unsubscribe: <https://productexit.test/api/v1/email/unsubscribe?token=",
		"List-Unsubscribe-Post: List-Unsubscribe=One-Click", "Unsubscribe from offer emails:",
	} {
		if !strings.Contains(msg, want) {
			t.Errorf("email lacks %q:\n%s", want, msg)
		}
	}
	if strings.Contains(msg, buyerEmail) {
		t.Errorf("the buyer's address leaked to the seller:\n%s", msg)
	}
	if rows = outboxRows(t, pool, seller, emailtpl.OfferReceived); rows[0].Status != "sent" {
		t.Fatalf("status = %q after sending", rows[0].Status)
	}
	if n, _ := notes.sendDueTo(ctx, []uuid.UUID{seller}); n != 0 {
		t.Fatalf("a sent email went out again (%d)", n)
	}

	// One click on the link in that email turns offer emails off.
	token := strings.TrimSpace(strings.SplitN(strings.SplitN(msg, "token=", 2)[1], ">", 2)[0])
	if cat, err := notes.Unsubscribe(ctx, token); err != nil || cat != emailtpl.CategoryOffers {
		t.Fatalf("unsubscribe = %q %v", cat, err)
	}
	if _, err := notes.Unsubscribe(ctx, token); err != nil {
		t.Fatalf("unsubscribing twice failed: %v", err)
	}
	if got, _ := notifyPrefs(ctx, pool, seller); got.offers || !got.bids || !got.deals || !got.messages {
		t.Fatalf("preferences after unsubscribing = %+v, want only offers off", got)
	}

	// With offers off the email is recorded as skipped, but the bell still shows it.
	if _, err := offers.MakeOffer(ctx, buyer2, listing, MakeOfferInput{AmountCents: 600_000}); err != nil {
		t.Fatal(err)
	}
	if rows = outboxRows(t, pool, seller, emailtpl.OfferReceived); len(rows) != 2 || rows[1].Status != "skipped" {
		t.Fatalf("outbox with offers off = %+v", rows)
	}
	if n, _ := notes.UnreadCount(ctx, seller); n != 2 {
		t.Fatalf("bell = %d, want 2", n)
	}

	// A decision the buyer must hear about is sent whatever they chose.
	exec(t, pool, `UPDATE users SET notify_offers = FALSE, notify_deals = FALSE WHERE id = $1`, buyer)
	accepted, err := offers.Accept(ctx, seller, ref.ID, AcceptOfferInput{Signing: esigned("Priya Seller")})
	if err != nil {
		t.Fatal(err)
	}
	if rows = outboxRows(t, pool, buyer, emailtpl.OfferAccepted); len(rows) != 1 || rows[0].Status != "pending" {
		t.Fatalf("offer_accepted must ignore preferences: %+v", rows)
	}
	if n, _ := notes.sendDueTo(ctx, []uuid.UUID{buyer}); n != 1 {
		t.Fatalf("buyer got %d emails", n)
	}
	accept := smtp.Messages()[1]
	if !strings.Contains(accept, "/deals/"+accepted.String()) || strings.Contains(accept, "List-Unsubscribe") {
		t.Fatalf("accept email:\n%s", accept)
	}
}

type prefs struct{ offers, bids, deals, messages, marketing bool }

func notifyPrefs(ctx context.Context, pool *pgxpool.Pool, id uuid.UUID) (prefs, error) {
	var p prefs
	err := pool.QueryRow(ctx, `SELECT notify_offers, notify_bids, notify_deals, notify_messages, notify_marketing FROM users WHERE id = $1`, id).
		Scan(&p.offers, &p.bids, &p.deals, &p.messages, &p.marketing)
	return p, err
}

func TestNewUsersDefaultPreferences(t *testing.T) {
	pool := newTestPool(t)
	u := newUser(t, pool, "Defaults")
	cleanupUsers(t, pool, u)
	p, err := notifyPrefs(context.Background(), pool, u)
	if err != nil || !p.offers || !p.bids || !p.deals || !p.messages || p.marketing {
		t.Fatalf("defaults = %+v %v, want everything on except product updates", p, err)
	}
}

func TestEmailRetriesThenFails(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	dead := mailer.New(mapSettings{"SMTP_HOST": "127.0.0.1", "SMTP_PORT": "1", "EMAIL_FROM": "no-reply@example.com"})
	notes := NewNotificationService(pool, nil, dead, "https://productexit.test", "test-secret")
	user := newUser(t, pool, "Retry")
	cleanupUsers(t, pool, user)

	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		return enqueue(ctx, tx, notice{userID: user, key: emailtpl.NDADeclined, dedupe: "retry-test", path: "/x",
			data: map[string]string{"Listing": "L", "Seller": "S"}})
	})
	if err != nil {
		t.Fatal(err)
	}
	var wait time.Duration
	for attempt := 1; attempt <= maxEmailAttempts; attempt++ {
		if n, err := notes.sendDueTo(ctx, []uuid.UUID{user}); err != nil || n != 0 {
			t.Fatalf("attempt %d: sent %d, %v", attempt, n, err)
		}
		var status, lastErr string
		var attempts int
		var after time.Time
		if err := pool.QueryRow(ctx, `SELECT status, attempts, last_error, send_after FROM email_outbox WHERE user_id = $1`, user).
			Scan(&status, &attempts, &lastErr, &after); err != nil {
			t.Fatal(err)
		}
		if attempts != attempt || lastErr == "" {
			t.Fatalf("attempt %d: attempts=%d error=%q", attempt, attempts, lastErr)
		}
		if attempt == maxEmailAttempts {
			if status != "failed" {
				t.Fatalf("status after %d attempts = %q, want failed", attempt, status)
			}
			break
		}
		if status != "pending" {
			t.Fatalf("attempt %d: status = %q, want pending", attempt, status)
		}
		// Each retry waits about twice as long as the one before.
		got := time.Until(after)
		if want := emailRetryBase << (attempt - 1); got > want || got < want-10*time.Second || got <= wait {
			t.Fatalf("attempt %d: next try in %v, want about %v (previous %v)", attempt, got, want, wait)
		}
		wait = got
		exec(t, pool, `UPDATE email_outbox SET send_after = now() WHERE user_id = $1`, user)
	}
	// A failed row is final.
	if n, _ := notes.sendDueTo(ctx, []uuid.UUID{user}); n != 0 {
		t.Fatal("a failed email was retried")
	}
}

// A row that panics while being rendered must not stop the emails behind it, or
// be retried at once forever.
func TestPanickingEmailDoesNotBlockTheQueue(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	smtp := mailertest.Start(t)
	live := mailer.New(mapSettings{"SMTP_HOST": smtp.Host, "SMTP_PORT": smtp.Port, "EMAIL_FROM": "no-reply@example.com"})
	notes := NewNotificationService(pool, nil, live, "https://productexit.test", "test-secret")
	bad, good := newUser(t, pool, "Poison"), newUser(t, pool, "Healthy")
	cleanupUsers(t, pool, bad, good)
	for _, user := range []uuid.UUID{bad, good} {
		err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			return enqueue(ctx, tx, notice{userID: user, key: emailtpl.NDADeclined, dedupe: "panic-test:" + user.String(), path: "/x",
				data: map[string]string{"Listing": "L", "Seller": "S"}})
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	// JSON null decodes to a nil map, which panics when the sender adds to it.
	exec(t, pool, `UPDATE email_outbox SET data = 'null', send_after = now() - interval '1 hour' WHERE user_id = $1`, bad)

	if n, err := notes.sendDueTo(ctx, []uuid.UUID{bad, good}); err != nil || n != 1 {
		t.Fatalf("sent %d, %v; want the healthy email only", n, err)
	}
	var status, lastErr string
	var attempts int
	var later bool
	if err := pool.QueryRow(ctx, `SELECT status, attempts, last_error, send_after > now() FROM email_outbox WHERE user_id = $1`, bad).
		Scan(&status, &attempts, &lastErr, &later); err != nil {
		t.Fatal(err)
	}
	if status != "pending" || attempts != 1 || !later || !strings.Contains(lastErr, "panic") {
		t.Fatalf("poisoned row: status=%q attempts=%d later=%v error=%q", status, attempts, later, lastErr)
	}
}

func TestUnconfiguredMailLeavesQueueAlone(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	notes := NewNotificationService(pool, nil, mailer.New(mapSettings{}), "https://productexit.test", "test-secret")
	user := newUser(t, pool, "Waiting")
	cleanupUsers(t, pool, user)
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		return enqueue(ctx, tx, notice{userID: user, key: emailtpl.NDADeclined, dedupe: "unconfigured", path: "/x",
			data: map[string]string{"Listing": "L", "Seller": "S"}})
	})
	if err != nil {
		t.Fatal(err)
	}
	if n, err := notes.SendDue(ctx); err != nil || n != 0 {
		t.Fatalf("SendDue = %d, %v", n, err)
	}
	var attempts int
	var status string
	if err := pool.QueryRow(ctx, `SELECT status, attempts FROM email_outbox WHERE user_id = $1`, user).Scan(&status, &attempts); err != nil {
		t.Fatal(err)
	}
	if status != "pending" || attempts != 0 {
		t.Fatalf("with no SMTP settings the row is %q after %d attempts; it should wait", status, attempts)
	}
}

func TestMessageEmailsAreBatched(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	smtp := mailertest.Start(t)
	m := mailer.New(mapSettings{"SMTP_HOST": smtp.Host, "SMTP_PORT": smtp.Port, "EMAIL_FROM": "no-reply@example.com"})
	notes := NewNotificationService(pool, nil, m, "https://productexit.test", "test-secret")
	msgs := NewMessageService(pool)

	seller, buyer := newUser(t, pool, "Priya Seller"), newUser(t, pool, "Alex Buyer")
	cleanupUsers(t, pool, seller, buyer)
	listing := publishedListing(t, pool, seller, "published")
	due := func() {
		exec(t, pool, `UPDATE email_outbox SET send_after = now() WHERE user_id = $1 AND status = 'pending'`, seller)
	}

	first, err := msgs.Inquire(ctx, buyer, listing, "Is the **repo** included?\n\nAlso, [the docs](https://example.com)?", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := msgs.Reply(ctx, buyer, first.ConversationID, "Following up.", nil); err != nil {
		t.Fatal(err)
	}
	rows := outboxRows(t, pool, seller, emailtpl.NewMessage)
	if len(rows) != 1 {
		t.Fatalf("two messages queued %d emails, want 1", len(rows))
	}
	var wait float64
	if err := pool.QueryRow(ctx, `SELECT extract(epoch FROM send_after - created_at)::float8 FROM email_outbox WHERE user_id = $1`, seller).Scan(&wait); err != nil {
		t.Fatal(err)
	}
	if wait < 590 || wait > 610 {
		t.Fatalf("the email waits %vs, want about 600", wait)
	}
	// The bell is immediate and the email isn't sent before it's due.
	if n, _ := notes.UnreadCount(ctx, seller); n != 1 {
		t.Fatalf("bell = %d", n)
	}
	if n, _ := notes.sendDueTo(ctx, []uuid.UUID{seller}); n != 0 {
		t.Fatal("the email went out before ten minutes")
	}

	due()
	if n, err := notes.sendDueTo(ctx, []uuid.UUID{seller}); err != nil || n != 1 {
		t.Fatalf("sent %d, %v", n, err)
	}
	msg := smtp.Messages()[0]
	for _, want := range []string{"2 unread message(s) from Alex Buyer", "Msgtest", "Is the repo included? Also, the docs?", "/messages/" + first.ConversationID.String(), "Unsubscribe from message emails"} {
		if !strings.Contains(msg, want) {
			t.Errorf("email lacks %q:\n%s", want, msg)
		}
	}
	if strings.Contains(msg, "**") || strings.Contains(msg, "https://example.com") {
		t.Errorf("markdown leaked into the preview:\n%s", msg)
	}

	// Once the seller reads, the next message starts a new batch; reading again
	// before it is due cancels that email.
	if err := msgs.MarkRead(ctx, seller, first.ConversationID); err != nil {
		t.Fatal(err)
	}
	if _, err := msgs.Reply(ctx, buyer, first.ConversationID, "One more thing.", nil); err != nil {
		t.Fatal(err)
	}
	if rows = outboxRows(t, pool, seller, emailtpl.NewMessage); len(rows) != 2 || rows[1].Status != "pending" {
		t.Fatalf("outbox after a new unread message = %+v", rows)
	}
	if err := msgs.MarkRead(ctx, seller, first.ConversationID); err != nil {
		t.Fatal(err)
	}
	due()
	if n, _ := notes.sendDueTo(ctx, []uuid.UUID{seller}); n != 0 {
		t.Fatal("emailed about a conversation that was already read")
	}
	if rows = outboxRows(t, pool, seller, emailtpl.NewMessage); rows[1].Status != "skipped" {
		t.Fatalf("status = %q, want skipped", rows[1].Status)
	}

	// Turning message emails off applies even to one already waiting.
	if _, err := msgs.Reply(ctx, buyer, first.ConversationID, "Still there?", nil); err != nil {
		t.Fatal(err)
	}
	exec(t, pool, `UPDATE users SET notify_messages = FALSE WHERE id = $1`, seller)
	due()
	if n, _ := notes.sendDueTo(ctx, []uuid.UUID{seller}); n != 0 {
		t.Fatal("emailed after the recipient turned message emails off")
	}
}

func TestNotificationCentre(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	notes := NewNotificationService(pool, nil, nil, "https://productexit.test", "test-secret")
	user, other := newUser(t, pool, "Reader"), newUser(t, pool, "Other")
	cleanupUsers(t, pool, user, other)

	base := time.Now().Add(-time.Hour)
	for i := 0; i < 5; i++ {
		exec(t, pool, `INSERT INTO notifications (user_id, kind, title, link, created_at) VALUES ($1, 'x', $2, '/l', $3)`,
			user, "n"+string(rune('0'+i)), base.Add(time.Duration(i)*time.Minute))
	}
	exec(t, pool, `INSERT INTO notifications (user_id, kind, title) VALUES ($1, 'x', 'not yours')`, other)

	p1, err := notes.List(ctx, user, "", 2)
	if err != nil || len(p1.Notifications) != 2 || p1.NextCursor == "" || p1.Notifications[0].Title != "n4" || p1.Notifications[1].Title != "n3" {
		t.Fatalf("page 1 = %+v %v", p1, err)
	}
	p2, err := notes.List(ctx, user, p1.NextCursor, 2)
	if err != nil || len(p2.Notifications) != 2 || p2.Notifications[0].Title != "n2" {
		t.Fatalf("page 2 = %+v %v", p2, err)
	}
	p3, err := notes.List(ctx, user, p2.NextCursor, 2)
	if err != nil || len(p3.Notifications) != 1 || p3.NextCursor != "" || p3.Notifications[0].Title != "n0" {
		t.Fatalf("page 3 = %+v %v", p3, err)
	}
	if _, err := notes.List(ctx, user, "nonsense", 2); err == nil {
		t.Fatal("a bad cursor was accepted")
	}

	if n, _ := notes.UnreadCount(ctx, user); n != 5 {
		t.Fatalf("unread = %d", n)
	}
	// Marking someone else's notification does nothing.
	var theirs uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT id FROM notifications WHERE user_id = $1`, other).Scan(&theirs); err != nil {
		t.Fatal(err)
	}
	if err := notes.MarkRead(ctx, user, []uuid.UUID{theirs, p1.Notifications[0].ID}, false); err != nil {
		t.Fatal(err)
	}
	if n, _ := notes.UnreadCount(ctx, user); n != 4 {
		t.Fatalf("unread after marking one = %d", n)
	}
	if n, _ := notes.UnreadCount(ctx, other); n != 1 {
		t.Fatalf("someone else's notification was marked read: %d", n)
	}
	if err := notes.MarkRead(ctx, user, nil, false); err == nil {
		t.Fatal("marking nothing was accepted")
	}
	if err := notes.MarkRead(ctx, user, nil, true); err != nil {
		t.Fatal(err)
	}
	if n, _ := notes.UnreadCount(ctx, user); n != 0 {
		t.Fatalf("unread after mark all = %d", n)
	}

	// Anything older than 90 days is pruned.
	exec(t, pool, `UPDATE notifications SET created_at = now() - interval '91 days' WHERE user_id = $1 AND title = 'n0'`, user)
	if _, err := repos.DeleteOldNotifications(ctx, pool, time.Now().Add(-notificationRetention)); err != nil {
		t.Fatal(err)
	}
	page, err := notes.List(ctx, user, "", 10)
	if err != nil || len(page.Notifications) != 4 {
		t.Fatalf("after pruning: %d notifications, %v; want the 4 recent ones", len(page.Notifications), err)
	}
}
