package service

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/storage"
)

// listedTerm returns the first word or phrase on the embedded list, so tests
// don't spell one out.
func listedTerm(t *testing.T) string {
	t.Helper()
	list, err := os.ReadFile("../textfilter/terms.txt")
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.Lines(string(list)) {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			return line
		}
	}
	t.Fatal("the list is empty")
	return ""
}

// writtenBy is everything stored for the users that this filter guards, as
// text, so a refusal can be shown to have changed nothing.
func writtenBy(t *testing.T, pool *pgxpool.Pool, users ...uuid.UUID) string {
	t.Helper()
	var out string
	if err := pool.QueryRow(context.Background(), `
		WITH mine AS (SELECT id FROM products WHERE owner_id = ANY($1)),
		     ours AS (SELECT id FROM listings WHERE product_id IN (SELECT id FROM mine))
		SELECT concat_ws(E'\n',
			(SELECT string_agg(x::text, E'\n' ORDER BY x::text) FROM users x WHERE id = ANY($1)),
			(SELECT string_agg(x::text, E'\n' ORDER BY x::text) FROM buyer_profiles x WHERE user_id = ANY($1)),
			(SELECT string_agg(x::text, E'\n' ORDER BY x::text) FROM products x WHERE owner_id = ANY($1)),
			(SELECT string_agg(x::text, E'\n' ORDER BY x::text) FROM listings x WHERE id IN (SELECT id FROM ours)),
			(SELECT string_agg(x::text, E'\n' ORDER BY x::text) FROM listing_inclusions x WHERE listing_id IN (SELECT id FROM ours)),
			(SELECT string_agg(x::text, E'\n' ORDER BY x::text) FROM traction_signals x WHERE product_id IN (SELECT id FROM mine)),
			(SELECT string_agg(x::text, E'\n' ORDER BY x::text) FROM data_room_folders x WHERE product_id IN (SELECT id FROM mine)),
			(SELECT string_agg(x::text, E'\n' ORDER BY x::text) FROM dd_questions x WHERE product_id IN (SELECT id FROM mine)),
			(SELECT string_agg(x::text, E'\n' ORDER BY x::text) FROM conversations x WHERE buyer_id = ANY($1)),
			(SELECT string_agg(x::text, E'\n' ORDER BY x::text) FROM conversation_messages x WHERE sender_id = ANY($1)),
			(SELECT string_agg(x::text, E'\n' ORDER BY x::text) FROM offers x WHERE buyer_id = ANY($1)),
			(SELECT string_agg(x::text, E'\n' ORDER BY x::text) FROM messages x WHERE sender_id = ANY($1)),
			(SELECT string_agg(x::text, E'\n' ORDER BY x::text) FROM handover_items x
				WHERE deal_id IN (SELECT id FROM deals WHERE seller_id = ANY($1))),
			(SELECT string_agg(x::text, E'\n' ORDER BY x::text) FROM deal_reviews x WHERE reviewer_id = ANY($1)),
			(SELECT string_agg(x::text, E'\n' ORDER BY x::text) FROM audit_log x WHERE actor_id = ANY($1)),
			(SELECT string_agg(x::text, E'\n' ORDER BY x::text) FROM notifications x WHERE user_id = ANY($1)),
			(SELECT string_agg(x::text, E'\n' ORDER BY x::text) FROM email_outbox x WHERE user_id = ANY($1)))`,
		users).Scan(&out); err != nil {
		t.Fatal(err)
	}
	return out
}

// wantObjectionable checks the exact refusal, which never quotes the text.
func wantObjectionable(t *testing.T, err error) {
	t.Helper()
	var e *apierr.Error
	if !errors.As(err, &e) || e.Status != http.StatusBadRequest || e.Code != "OBJECTIONABLE_CONTENT" ||
		e.Message != "Remove the offensive language and try again." {
		t.Errorf("err = %v, want 400 OBJECTIONABLE_CONTENT", err)
	}
}

// refusals runs each write with a listed term in it. Every one must be refused
// and change nothing.
func refusals(t *testing.T, pool *pgxpool.Pool, users []uuid.UUID, writes map[string]func() error) {
	t.Helper()
	for name, write := range writes {
		t.Run(name, func(t *testing.T) {
			before := writtenBy(t, pool, users...)
			wantObjectionable(t, write())
			if writtenBy(t, pool, users...) != before {
				t.Error("a refused write changed something")
			}
		})
	}
}

func TestRequireCleanText(t *testing.T) {
	bad := "Well, " + listedTerm(t) + "."
	wantObjectionable(t, requireCleanText("fine", bad))
	if err := requireCleanText("fine", "", "Scunthorpe"); err != nil {
		t.Fatal(err)
	}
	if got := changedText("old", nil) + changedText("old", ptr("old")); got != "" {
		t.Fatalf("unchanged text is checked: %q", got)
	}
	if got := changedText("old", ptr("new")); got != "new" {
		t.Fatalf("changed text = %q", got)
	}
	if got := addedText([]string{"a", "b"}, []string{"b", "c"}); len(got) != 1 || got[0] != "c" {
		t.Fatalf("added = %v", got)
	}
}

func TestObjectionableMessagesAndOffers(t *testing.T) {
	n := newNegotiation(t, "Clean words")
	pool, ctx, bad := n.offers.pool, context.Background(), "Hello "+listedTerm(t)
	msgs, both := NewMessageService(pool), []uuid.UUID{n.buyer, n.seller}

	refusals(t, pool, both, map[string]func() error{
		"inquiry": func() error { return errOf(msgs.Inquire(ctx, n.buyer, n.listing, bad, nil)) },
		"offer": func() error {
			return errOf(n.offers.MakeOffer(ctx, n.buyer, n.listing, MakeOfferInput{AmountCents: 4_000_000, Message: bad}))
		},
	})

	sent, err := msgs.Inquire(ctx, n.buyer, n.listing, "Hello", nil)
	if err != nil {
		t.Fatal(err)
	}
	offer, err := n.offers.MakeOffer(ctx, n.buyer, n.listing, MakeOfferInput{AmountCents: 4_000_000, Message: "Fair price"})
	if err != nil {
		t.Fatal(err)
	}
	counter := func(in CounterInput) func() error {
		in.AmountCents = 4_500_000
		return func() error { return errOf(n.offers.Counter(ctx, n.seller, offer.ID, in)) }
	}
	refusals(t, pool, both, map[string]func() error{
		"reply":              func() error { return errOf(msgs.Reply(ctx, n.seller, sent.ConversationID, bad, nil)) },
		"counter message":    counter(CounterInput{Message: bad}),
		"counter terms note": counter(CounterInput{TermsNote: bad}),
	})
}

func TestObjectionableHighBidCounter(t *testing.T) {
	n := newNegotiation(t, "Clean auction")
	pool, ctx, bad := n.offers.pool, context.Background(), listedTerm(t)
	exec(t, pool, `UPDATE listings SET listing_type = 'auction', asking_price_cents = 100000, reserve_price_cents = 6000000,
		auction_days = 7, ends_at = now() + interval '3 days' WHERE id = $1`, n.listing)
	if err := NewAuctionService(pool, slog.New(slog.DiscardHandler)).PlaceBidIn(ctx, n.buyer, n.listing, 100_000, ""); err != nil {
		t.Fatal(err)
	}
	exec(t, pool, `UPDATE listings SET status = 'ended', ends_at = now() - interval '1 hour' WHERE id = $1`, n.listing)
	refusals(t, pool, []uuid.UUID{n.buyer, n.seller}, map[string]func() error{
		"message": func() error {
			return errOf(n.offers.CounterHighBid(ctx, n.seller, n.product, CounterInput{AmountCents: 5_500_000, Message: bad}))
		},
	})
}

func TestObjectionableDealTextAndReviews(t *testing.T) {
	f := openReviewDeal(t, "Clean deal")
	ctx, bad, both := context.Background(), "So "+listedTerm(t), []uuid.UUID{f.buyer, f.seller}
	deals := NewDealService(f.pool)
	review := ReviewInput{Rating: 5, Accuracy: ptr(5), Communication: 5, Handover: ptr(5), Body: bad}

	f.complete(t, 0)
	refusals(t, f.pool, both, map[string]func() error{
		"deal message": func() error { return errOf(deals.PostMessage(ctx, f.buyer, f.dealID, bad)) },
		"review":       func() error { return errOf(f.reviews.Submit(ctx, f.buyer, f.dealID, review)) },
	})

	review.Body = "Smooth sale."
	if _, err := f.reviews.Submit(ctx, f.buyer, f.dealID, review); err != nil {
		t.Fatal(err)
	}
	st, err := f.reviews.Submit(ctx, f.seller, f.dealID, ReviewInput{Rating: 5, Communication: 5})
	if err != nil {
		t.Fatal(err)
	}
	refusals(t, f.pool, both, map[string]func() error{
		"review reply": func() error { return errOf(f.reviews.Reply(ctx, f.seller, st.Theirs.ID, bad)) },
	})
}

func TestObjectionableHandoverNote(t *testing.T) {
	f := openReviewDeal(t, "Clean handover")
	ctx, bad, deals := context.Background(), "Sent, "+listedTerm(t), NewDealService(f.pool)
	exec(t, f.pool, `UPDATE deals SET status = 'handover_in_progress', funded_at = now() WHERE id = $1`, f.dealID)
	var item uuid.UUID
	if err := f.pool.QueryRow(ctx, `SELECT id FROM handover_items WHERE deal_id = $1 LIMIT 1`, f.dealID).Scan(&item); err != nil {
		t.Fatal(err)
	}
	send := func() error { return errOf(deals.MarkSent(ctx, f.seller, f.dealID, item, bad)) }
	refusals(t, f.pool, []uuid.UUID{f.buyer, f.seller}, map[string]func() error{"note": send})
	exec(t, f.pool, `UPDATE handover_items SET seller_note = $2 WHERE id = $1`, item, bad)
	if err := send(); err != nil {
		t.Errorf("sending with the same old note: %v", err)
	}
}

func TestObjectionableDataRoomText(t *testing.T) {
	pool := newTestPool(t)
	ctx, bad := context.Background(), "Dear "+listedTerm(t)
	rooms := NewDataRoomService(pool, storage.New(t.TempDir(), nil))
	seller, buyer := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
	cleanupUsers(t, pool, seller, buyer)
	both := []uuid.UUID{buyer, seller}
	listing := publishedListing(t, pool, seller, "published")
	dealID := diligenceDeal(t, pool, listing, seller, buyer)
	var product uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT product_id FROM listings WHERE id = $1`, listing).Scan(&product); err != nil {
		t.Fatal(err)
	}
	if _, err := rooms.Studio(ctx, seller, product); err != nil { // seeds the standard folders
		t.Fatal(err)
	}
	room, err := rooms.Ask(ctx, buyer, product, nil, "What is in January?")
	if err != nil {
		t.Fatal(err)
	}
	question := room.Questions[0].ID
	studio, err := rooms.Studio(ctx, seller, product)
	if err != nil {
		t.Fatal(err)
	}
	folder := folderNamed(t, studio, "Metrics").ID

	refusals(t, pool, both, map[string]func() error{
		"listing question": func() error { return errOf(rooms.AskOnListing(ctx, buyer, listing, nil, bad)) },
		"deal question":    func() error { return errOf(rooms.AskOnDeal(ctx, buyer, dealID, nil, bad)) },
		"answer":           func() error { return errOf(rooms.Answer(ctx, seller, question, bad, nil)) },
		"new folder":       func() error { return errOf(rooms.AddFolder(ctx, seller, product, FolderInput{Name: bad})) },
		"renamed folder": func() error {
			return errOf(rooms.UpdateFolder(ctx, seller, product, folder, FolderPatch{Name: &bad}))
		},
	})

	// Text from before the filter doesn't block other changes.
	exec(t, pool, `UPDATE data_room_folders SET name = $2 WHERE id = $1`, folder, bad)
	exec(t, pool, `UPDATE dd_questions SET answer = $2, status = 'answered' WHERE id = $1`, question, bad)
	if _, err := rooms.UpdateFolder(ctx, seller, product, folder, FolderPatch{Name: &bad, ViewOnly: ptr(true)}); err != nil {
		t.Errorf("unrelated folder edit: %v", err)
	}
	if _, err := rooms.Answer(ctx, seller, question, bad, nil); err != nil {
		t.Errorf("saving the same answer: %v", err)
	}
}

func TestObjectionableProfileText(t *testing.T) {
	pool := newTestPool(t)
	ctx, bad := context.Background(), listedTerm(t)
	profiles, buyers := NewProfileService(pool, nil, ProfileOptions{AvatarDir: t.TempDir()}), NewBuyerService(pool, nil)
	user := newUser(t, pool, "Ada Lovelace")
	cleanupUsers(t, pool, user)
	var email string
	if err := pool.QueryRow(ctx, `SELECT email FROM users WHERE id = $1`, user).Scan(&email); err != nil {
		t.Fatal(err)
	}
	save := func(first, last, about string, expertise ...string) error {
		return errOf(profiles.Update(ctx, user, first, last, email, about, expertise))
	}
	buyer := func(in BuyerProfileInput) error {
		in.BuyerType = models.BuyerCompany
		return errOf(buyers.Save(ctx, user, in))
	}
	writes := map[string]func() error{
		"first name": func() error { return save(bad, "Lovelace", "") },
		"last name":  func() error { return save("Ada", bad, "") },
		"about":      func() error { return save("Ada", "Lovelace", bad) },
		"expertise":  func() error { return save("Ada", "Lovelace", "", "Maths", bad) },
		"before an email change": func() error {
			return profiles.CheckText(ctx, user, "Ada", "Lovelace", bad, nil)
		},
		"buyer about":   func() error { return buyer(BuyerProfileInput{About: bad}) },
		"buyer company": func() error { return buyer(BuyerProfileInput{CompanyName: bad}) },
	}
	refusals(t, pool, []uuid.UUID{user}, writes)

	if err := save("Ada", "Lovelace", "", "Maths"); err != nil {
		t.Fatal(err)
	}
	if err := buyer(BuyerProfileInput{About: "Looking for tools"}); err != nil {
		t.Fatal(err)
	}
	exec(t, pool, `UPDATE users SET last_name = $2, display_name = 'Ada ' || $2, about = $2, expertise = ARRAY[$2] WHERE id = $1`, user, bad)
	exec(t, pool, `UPDATE buyer_profiles SET about = $2, company_name = $2 WHERE user_id = $1`, user, bad)
	if err := save("Ada", bad, bad, bad, "Engines"); err != nil {
		t.Errorf("unrelated profile edit: %v", err)
	}
	if err := save("Grace", bad, bad, bad); err != nil {
		t.Errorf("a new first name beside an old last name: %v", err)
	}
	refusals(t, pool, []uuid.UUID{user}, map[string]func() error{
		"first name beside an old last name": func() error { return save(bad, bad, bad) },
	})
	exec(t, pool, `UPDATE users SET first_name = '', last_name = '', display_name = 'Ada ' || $2 WHERE id = $1`, user, bad)
	if err := save("Ada", bad, bad); err != nil {
		t.Errorf("splitting an old display name in two: %v", err)
	}
	if err := buyer(BuyerProfileInput{About: bad, CompanyName: bad, OpenToInvitations: ptr(true)}); err != nil {
		t.Errorf("unrelated buyer profile edit: %v", err)
	}
}

func TestObjectionableSignupName(t *testing.T) {
	svc := newTestAuthService(t)
	ctx, email := context.Background(), "clean-"+uuid.NewString()+"@example.com"
	_, err := svc.Signup(ctx, email, "a-long-password", listedTerm(t))
	wantObjectionable(t, err)
	var n int
	if err := svc.pool.QueryRow(ctx, `SELECT count(*) FROM users WHERE email = $1`, email).Scan(&n); err != nil || n != 0 {
		t.Fatalf("a refused signup made %d accounts (%v)", n, err)
	}
}

func TestObjectionableListingText(t *testing.T) {
	pool := newTestPool(t)
	ctx, bad, studio := context.Background(), "Our "+listedTerm(t), NewStudioService(pool)
	seller := newUser(t, pool, "Seller")
	cleanupUsers(t, pool, seller)
	product := readyDraft(t, pool, seller, "Clean listing").ID

	create := func(edit func(*CreateProductInput)) func() error {
		in := CreateProductInput{Name: "New", Category: "developer_tools", BillingModel: "subscription", Stage: "post_revenue"}
		edit(&in)
		return func() error { return errOf(studio.CreateProduct(ctx, seller, in)) }
	}
	update := func(in UpdateProductInput) func() error {
		return func() error { return errOf(studio.UpdateProduct(ctx, seller, product, in)) }
	}
	listing := func(in UpdateListingInput) func() error {
		return func() error { return errOf(studio.UpdateListing(ctx, seller, product, in)) }
	}
	links := func(labels ...string) func() error {
		var in []models.LabeledLink
		for _, l := range labels {
			in = append(in, models.LabeledLink{Label: l, URL: "https://docs.example.com"})
		}
		return func() error { return errOf(studio.SetLinks(ctx, seller, product, nil, in)) }
	}
	stats := func(labels ...string) func() error {
		var in UpdateStatsInput
		for _, l := range labels {
			in.Traction = append(in.Traction, models.TractionSignal{Label: l, Value: 5})
		}
		return func() error { return errOf(studio.UpdateStats(ctx, seller, product, in)) }
	}
	refusals(t, pool, []uuid.UUID{seller}, map[string]func() error{
		"new name":        create(func(in *CreateProductInput) { in.Name = bad }),
		"new tagline":     create(func(in *CreateProductInput) { in.Tagline = bad }),
		"new description": create(func(in *CreateProductInput) { in.Description = bad }),
		"new tech":        create(func(in *CreateProductInput) { in.TechStack = []string{"Go", bad} }),
		"name":            update(UpdateProductInput{Name: &bad}),
		"tagline":         update(UpdateProductInput{Tagline: &bad}),
		"description":     update(UpdateProductInput{Description: &bad}),
		"tech":            update(UpdateProductInput{TechStack: &[]string{"Go", bad}}),
		"draft reason":    listing(UpdateListingInput{SaleReason: &bad}),
		"draft inclusion": listing(UpdateListingInput{Inclusions: &[]string{"Domain", bad}}),
		"traction":        stats("Stars", bad),
		"link label":      links("Docs", bad),
	})
	if _, err := studio.Publish(ctx, seller, product); err != nil {
		t.Fatal(err)
	}
	refusals(t, pool, []uuid.UUID{seller}, map[string]func() error{
		"live name":      update(UpdateProductInput{Name: &bad}),
		"live reason":    listing(UpdateListingInput{SaleReason: &bad}),
		"live inclusion": listing(UpdateListingInput{Inclusions: &[]string{bad}}),
	})

	// A listing written before the filter can still change its other fields,
	// even when the form sends the old text back.
	exec(t, pool, `UPDATE products SET name = $2, tagline = $2, description = $2, tech_stack = ARRAY[$2] WHERE id = $1`, product, bad)
	exec(t, pool, `UPDATE listings SET sale_reason = $2 WHERE product_id = $1`, product, bad)
	exec(t, pool, `INSERT INTO listing_inclusions (listing_id, label) SELECT id, $2 FROM listings WHERE product_id = $1`, product, bad)
	exec(t, pool, `INSERT INTO traction_signals (product_id, label, value) VALUES ($1, $2, 1)`, product, bad)
	for name, write := range map[string]func() error{
		"website":   update(UpdateProductInput{Name: &bad, Description: &bad, WebsiteURL: ptr("https://example.com")}),
		"tagline":   update(UpdateProductInput{Tagline: ptr("Better words")}),
		"tech":      update(UpdateProductInput{TechStack: &[]string{bad, "Go"}}),
		"inclusion": listing(UpdateListingInput{SaleReason: &bad, Inclusions: &[]string{bad, "Domain"}}),
		"traction":  stats(bad, "Stars"),
	} {
		if err := write(); err != nil {
			t.Errorf("%s beside old text: %v", name, err)
		}
	}
}
