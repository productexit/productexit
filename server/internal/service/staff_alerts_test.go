package service

import (
	"context"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/apns"
	"github.com/productexit/productexit/server/internal/auth"
	"github.com/productexit/productexit/server/internal/escrowcom"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/stripebilling"
)

// staffPhone is a member of staff with two-factor on, signed in to the admin app.
func (f pushFixture) staffPhone(t *testing.T, role string) (uuid.UUID, string) {
	t.Helper()
	id := newStaff(t, f.pool, role)
	exec(t, f.pool, `INSERT INTO user_mfa (user_id, totp_secret_enc, enabled_at) VALUES ($1, 'x', now())`, id)
	t.Cleanup(func() { exec(t, f.pool, `DELETE FROM user_mfa WHERE user_id = $1`, id) })
	signIn(t, f.pool, id, time.Hour)
	tok := deviceToken(t)
	if err := f.svc.RegisterFor(context.Background(), id, tok, apns.Sandbox, repos.AppAdmin); err != nil {
		t.Fatal(err)
	}
	return id, tok
}

func (f pushFixture) sendStaff(t *testing.T, users ...uuid.UUID) {
	t.Helper()
	if _, err := f.svc.sendStaffAlerts(context.Background(), users); err != nil {
		t.Fatal(err)
	}
}

// queued is the titles waiting for user that open link. Other packages' tests
// share the database, so their events can be waiting too.
func queued(t *testing.T, pool *pgxpool.Pool, user uuid.UUID, link string) []string {
	t.Helper()
	var out []string
	if err := pool.QueryRow(context.Background(), `SELECT COALESCE(array_agg(title ORDER BY created_at, title), '{}')
		FROM staff_alerts WHERE user_id = $1 AND link = $2`, user, link).Scan(&out); err != nil {
		t.Fatal(err)
	}
	return out
}

func (f pushFixture) titles(token string) []string {
	var out []string
	for _, r := range f.fake.To(token) {
		out = append(out, r.Title())
	}
	return out
}

func TestStaffAlertsReachOnlyTheAdminApp(t *testing.T) {
	f := newPushFixture(t)
	ctx := context.Background()
	admin, adminPhone := f.staffPhone(t, models.RoleAdmin)
	marketPhone := f.register(t, admin, apns.Sandbox) // the marketplace app on the same phone
	member := newUserCleaned(t, f.pool, "Member")
	wantCode(t, f.svc.RegisterFor(ctx, member, deviceToken(t), apns.Sandbox, repos.AppAdmin), "FORBIDDEN")
	wantCode(t, f.svc.RegisterFor(ctx, admin, deviceToken(t), apns.Sandbox, "other"), "VALIDATION_FAILED")

	who := uuid.New()
	if err := alertSignup(ctx, f.pool, who); err != nil {
		t.Fatal(err)
	}
	notify(t, f.pool, admin, "offer_received", "/deals/x", 0)
	f.sendStaff(t, admin)
	f.send(t, admin)

	if got := f.titles(marketPhone); !slices.Equal(got, []string{"You have a new offer"}) {
		t.Fatalf("marketplace app got %v", got)
	}
	if h := f.fake.To(marketPhone)[0].Header.Get("apns-topic"); h != apns.DefaultTopic {
		t.Fatalf("marketplace topic = %s", h)
	}
	found := false
	for _, r := range f.fake.To(adminPhone) {
		if r.Title() == "You have a new offer" {
			t.Fatal("a marketplace notification reached the admin app")
		}
		if r.Header.Get("apns-topic") != apns.DefaultAdminTopic {
			t.Fatalf("admin topic = %s", r.Header.Get("apns-topic"))
		}
		found = found || r.Payload["link"] == "/admin/users/"+who.String() && r.Title() == "New user signed up"
	}
	if !found {
		t.Fatalf("admin app got %v", f.titles(adminPhone))
	}
	// Each alert goes out once.
	before := len(f.fake.To(adminPhone))
	f.sendStaff(t, admin)
	for _, r := range f.fake.To(adminPhone)[before:] {
		if r.Payload["link"] == "/admin/users/"+who.String() {
			t.Fatal("sent twice")
		}
	}
}

func TestStaffAlertRecipients(t *testing.T) {
	f := newPushFixture(t)
	ctx := context.Background()
	admin, _ := f.staffPhone(t, models.RoleAdmin)
	support, _ := f.staffPhone(t, models.RoleSupport)
	quiet, _ := f.staffPhone(t, models.RoleAdmin)
	no, yes := false, true
	if s, err := f.svc.SetStaffAlerts(ctx, quiet, StaffAlertChange{Revenue: &no}); err != nil || s.Revenue || !s.Signups || !s.Listings || !s.Flags {
		t.Fatalf("settings = %+v, %v", s, err)
	}
	// A field left out stays as it was.
	if s, err := f.svc.SetStaffAlerts(ctx, quiet, StaffAlertChange{Flags: &yes}); err != nil || s.Revenue || !s.Flags {
		t.Fatalf("settings = %+v, %v", s, err)
	}
	member := newUserCleaned(t, f.pool, "Member")
	wantCode(t, errOf(f.svc.StaffAlerts(ctx, member)), "FORBIDDEN")
	wantCode(t, errOf(f.svc.SetStaffAlerts(ctx, member, StaffAlertChange{})), "FORBIDDEN")

	what := "Sale " + uuid.NewString()
	if err := alertMoney(ctx, f.pool, what, moneyIn(4900, "USD")); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[uuid.UUID]bool{admin: true, support: false, quiet: false} {
		if got := slices.Contains(queued(t, f.pool, id, alertRevenueLink), what+": $49"); got != want {
			t.Errorf("queued for %s = %v, want %v", id, got, want)
		}
	}
}

// What changed after an alert was queued counts when it is sent.
func TestStaffAlertsCheckAgainBeforeSending(t *testing.T) {
	f := newPushFixture(t)
	ctx := context.Background()
	for name, change := range map[string]string{
		"demoted to support": `UPDATE users SET platform_role = 'support' WHERE id = $1`,
		"no longer staff":    `UPDATE users SET platform_role = 'user' WHERE id = $1`,
		"two-factor off":     `DELETE FROM user_mfa WHERE user_id = $1`,
		"suspended":          `UPDATE users SET suspended_at = now() WHERE id = $1`,
		"switched off":       `INSERT INTO staff_alert_settings (user_id, revenue) VALUES ($1, false)`,
		"session ended":      `UPDATE refresh_tokens SET revoked_at = now() WHERE user_id = $1`,
		"an hour old":        `UPDATE staff_alerts SET created_at = now() - interval '61 minutes' WHERE user_id = $1`,
	} {
		t.Run(name, func(t *testing.T) {
			admin, tok := f.staffPhone(t, models.RoleAdmin)
			if err := alertMoney(ctx, f.pool, "Sale", moneyIn(100, "USD")); err != nil {
				t.Fatal(err)
			}
			if len(queued(t, f.pool, admin, alertRevenueLink)) == 0 {
				t.Fatal("nothing queued")
			}
			exec(t, f.pool, change, admin)
			f.sendStaff(t, admin)
			if slices.Contains(f.titles(tok), "Sale: $1") {
				t.Fatal("sent")
			}
			if len(queued(t, f.pool, admin, alertRevenueLink)) != 0 {
				t.Fatal("left in the queue")
			}
		})
	}
}

// Alerts not reached when the tick stops wait for the next one.
func TestStaffAlertsWaitWhenCredentialsAreRefused(t *testing.T) {
	f := newPushFixture(t)
	a, tokA := f.staffPhone(t, models.RoleAdmin)
	b, tokB := f.staffPhone(t, models.RoleAdmin)
	for _, tok := range []string{tokA, tokB} {
		f.fake.Answer(tok, 403, "InvalidProviderToken")
	}
	if err := alertMoney(context.Background(), f.pool, "Sale", moneyIn(100, "USD")); err != nil {
		t.Fatal(err)
	}
	f.sendStaff(t, a, b)
	if n := len(queued(t, f.pool, a, alertRevenueLink)) + len(queued(t, f.pool, b, alertRevenueLink)); n != 1 {
		t.Fatalf("%d waiting, want the one not reached", n)
	}
}

func TestStaffAlertsGroup(t *testing.T) {
	alert := func(kind, title, link string) repos.StaffAlert {
		return repos.StaffAlert{ID: uuid.New(), Kind: kind, Title: title, Link: link}
	}
	alerts := []repos.StaffAlert{
		alert(repos.AlertFlag, "Listing flagged: new seller", "/admin/listings/1"),
		alert(repos.AlertListing, "New listing: Acme, $12,000", "/admin/listings/1"),
		alert(repos.AlertFlag, "Listing flagged: price looks high", "/admin/listings/1"),
		alert(repos.AlertFlag, "Listing flagged: new seller", "/admin/listings/2"),
	}
	for range 5 {
		alerts = append(alerts, alert(repos.AlertSignup, "New user signed up", "/admin/users/"+uuid.NewString()))
	}
	var got []string
	for _, p := range staffPayloads(alerts) {
		got = append(got, p.Title+" > "+p.Link)
	}
	want := []string{
		"Listing flagged for 2 reasons > /admin/listings/1", "New listing: Acme, $12,000 > /admin/listings/1",
		"Listing flagged: new seller > /admin/listings/2", "5 new users signed up > /admin/users",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q", got)
	}
}

// --- The events ---

func TestSignupAlertsStaff(t *testing.T) {
	f := newPushFixture(t)
	admin, _ := f.staffPhone(t, models.RoleAdmin)
	authSvc, err := NewAuthService(f.pool, auth.NewSigner("0123456789abcdef0123456789abcdef", time.Minute), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	sess, err := authSvc.Signup(context.Background(), "alert-"+uuid.NewString()+"@example.com", "a-long-enough-password-1", "Secret Name")
	if err != nil {
		t.Fatal(err)
	}
	cleanupUsers(t, f.pool, sess.User.ID)
	if got := queued(t, f.pool, admin, "/admin/users/"+sess.User.ID.String()); !slices.Equal(got, []string{"New user signed up"}) {
		t.Fatalf("queued %q", got)
	}
}

func TestListingAlerts(t *testing.T) {
	f := newPushFixture(t)
	ctx := context.Background()
	admin, _ := f.staffPhone(t, models.RoleAdmin)
	seller, reporter := newUser(t, f.pool, "Seller"), newUser(t, f.pool, "Reporter")
	cleanupUsers(t, f.pool, seller, reporter)
	setSetting(t, f.pool, "listing_review_mode", `"off"`)
	studio := NewStudioService(f.pool)

	open := readyDraft(t, f.pool, seller, "Acme")
	secret := readyDraft(t, f.pool, seller, "Hush")
	exec(t, f.pool, `UPDATE products SET nda_mode = 'builtin', nda_hidden = '{identity}' WHERE id = $1`, secret.ID)
	for _, c := range []struct {
		p    models.StudioProduct
		want string
	}{{open, "New listing: Acme, $50,000"}, {secret, "New listing: A SaaS business in Developer tools, $50,000"}} {
		p, err := studio.Publish(ctx, seller, c.p.ID)
		if err != nil {
			t.Fatal(err)
		}
		link := "/admin/listings/" + p.Listing.ID.String()
		got := queued(t, f.pool, admin, link)
		if !slices.Contains(got, c.want) || !slices.Contains(got, "Listing flagged: new seller") {
			t.Fatalf("queued %q, want %q", got, c.want)
		}
		// Reported: one alert, and none for the refused repeat.
		listings := NewListingService(f.pool)
		_ = listings.ReportListing(ctx, reporter, p.Listing.ID, "scam", "Hm.")
		_ = listings.ReportListing(ctx, reporter, p.Listing.ID, "scam", "Hm.")
		n := 0
		for _, title := range queued(t, f.pool, admin, link) {
			if title == "Listing flagged: reported as a scam" {
				n++
			}
		}
		if n != 1 {
			t.Fatalf("%d alerts for the report", n)
		}
	}
}

func TestPaymentAlerts(t *testing.T) {
	f := newPushFixture(t)
	ctx := context.Background()
	admin, _ := f.staffPhone(t, models.RoleAdmin)
	fake := &fakeBillingStripe{sessionStatus: "complete", periodEnd: time.Now().Add(30 * 24 * time.Hour).Unix()}
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	b := NewBillingService(f.pool, stripebilling.New("sk_test_x", srv.URL), BillingOptions{Origin: "https://productexit.test", AllowUnsignedWebhooks: true})
	suffix := strings.ReplaceAll(uuid.NewString()[:8], "-", "")
	report, pro := "tst_report_"+suffix, "tst_pro_"+suffix
	t.Cleanup(func() {
		for _, table := range []string{"entitlements", "billing_purchases"} {
			exec(t, f.pool, `DELETE FROM `+table+` WHERE product_key = ANY($1)`, []string{report, pro})
		}
		exec(t, f.pool, `DELETE FROM billing_products WHERE key = ANY($1)`, []string{report, pro})
	})
	for key, in := range map[string]ProductInput{
		report: {Name: "Valuation report", Kind: "one_time", AmountCents: 9900, Active: true},
		pro:    {Name: "Pro", Kind: "subscription", Interval: "month", AmountCents: 4900, Active: true, Metadata: map[string]any{"grants": "buyer_pro"}},
	} {
		if _, err := b.SaveProduct(ctx, admin, key, in); err != nil {
			t.Fatal(err)
		}
	}
	drain := func() []string {
		got := queued(t, f.pool, admin, alertRevenueLink)
		exec(t, f.pool, `DELETE FROM staff_alerts WHERE user_id = $1`, admin)
		return got
	}
	buy := func(key string, cents int, sub string) {
		buyer := newUserCleaned(t, f.pool, "Buyer")
		t.Cleanup(func() {
			exec(t, f.pool, `DELETE FROM entitlements WHERE user_id = $1`, buyer)
			exec(t, f.pool, `DELETE FROM billing_purchases WHERE user_id = $1`, buyer)
		})
		status := "paid"
		if cents == 0 {
			status = "no_payment_required"
		}
		sess := map[string]any{
			"id": "cs_" + uuid.NewString(), "status": "complete", "payment_status": status, "amount_total": cents, "currency": "usd",
			"metadata": map[string]any{"user_id": buyer, "subject_id": buyer, "subject_type": "user", "product_key": key},
		}
		if sub != "" {
			sess["subscription"] = sub
		}
		billingWebhook(t, b, "checkout.session.completed", sess)
		billingWebhook(t, b, "checkout.session.completed", sess) // told twice
	}
	sub := "sub_" + suffix
	invoice := func(id, reason string) {
		billingWebhook(t, b, "invoice.paid", map[string]any{
			"id": id, "billing_reason": reason, "amount_paid": 4900, "currency": "usd", "payment_intent": "pi_" + id,
			"parent": map[string]any{"subscription_details": map[string]any{"subscription": sub}},
		})
	}
	for _, c := range []struct {
		name string
		do   func()
		want []string
	}{
		{"one-time", func() { buy(report, 9900, "") }, []string{"Valuation report sold: $99"}},
		{"one-time, free", func() { buy(report, 0, "") }, []string{}},
		{"new Pro", func() { buy(pro, 4900, sub) }, []string{"New Pro subscriber: $49"}},
		{"new Pro, free", func() { buy(pro, 0, sub+"b") }, []string{"New Pro subscriber"}},
		{"its first invoice", func() { invoice("in_1"+suffix, "subscription_create") }, []string{}},
		{"renewal, told twice", func() {
			invoice("in_2"+suffix, "subscription_cycle")
			invoice("in_2"+suffix, "subscription_cycle")
		}, []string{"Renewal: $49"}},
	} {
		drain()
		c.do()
		if got := drain(); !slices.Equal(got, c.want) {
			t.Errorf("%s: queued %q, want %q", c.name, got, c.want)
		}
	}
	// The kinds with a name of their own.
	for want, p := range map[string]models.BillingProduct{
		"Boost sold: $99":              {Key: "b", Kind: "one_time", Metadata: map[string]any{"grants": models.BoostGrant}},
		"Featured placement sold: $99": {Key: "featured_7d", Kind: "one_time"},
		"Listing plan sold: $99":       {Key: "listing_plan_test", Kind: "one_time"},
	} {
		setSetting(t, f.pool, "listing_plans", `{"plus": {"productKey": "listing_plan_test"}}`)
		if err := alertPurchase(ctx, f.pool, p, moneyIn(9900, "USD")); err != nil {
			t.Fatal(err)
		}
		if got := drain(); !slices.Equal(got, []string{want}) {
			t.Errorf("queued %q, want %q", got, want)
		}
	}
}

func TestSuccessFeeAlert(t *testing.T) {
	f := newPushFixture(t)
	ctx := context.Background()
	admin, _ := f.staffPhone(t, models.RoleAdmin)
	fake := newFakeEscrowCom()
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	seller, buyer := newUser(t, f.pool, "Seller"), newUser(t, f.pool, "Buyer")
	cleanupUsers(t, f.pool, seller, buyer)
	dealID := dealAwaitingFunding(t, f.pool, seller, buyer, 2_500_000, "USD")
	svc := NewEscrowService(f.pool, escrowcom.New("api@productexit.test", "113;key", srv.URL), NewDealService(f.pool), EscrowOptions{WebBase: escrowcom.SandboxWeb})
	d, err := svc.Start(ctx, buyer, dealID)
	if err != nil {
		t.Fatal(err)
	}
	tx := d.Escrow.TransactionID
	fake.agree(tx)
	fake.setAsset(tx, map[string]any{"secured": true})
	if _, err := svc.Refresh(ctx, buyer, dealID); err != nil {
		t.Fatal(err)
	}
	if got := queued(t, f.pool, admin, alertRevenueLink); len(got) != 0 {
		t.Fatalf("before the money is released: %q", got)
	}
	fake.setAsset(tx, map[string]any{"secured": true, "disbursed_to_beneficiary": true})
	for range 2 {
		if _, err := svc.Refresh(ctx, buyer, dealID); err != nil {
			t.Fatal(err)
		}
	}
	if got := queued(t, f.pool, admin, alertRevenueLink); !slices.Equal(got, []string{"Success fee: $1,250"}) {
		t.Fatalf("queued %q", got)
	}
}
