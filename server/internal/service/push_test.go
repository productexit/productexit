package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/apns"
	"github.com/productexit/productexit/server/internal/apns/apnstest"
	"github.com/productexit/productexit/server/internal/emailtpl"
	"github.com/productexit/productexit/server/internal/metrics"
	"github.com/productexit/productexit/server/internal/repos"
)

// deviceToken is a fresh APNs-shaped token (64 hex characters).
func deviceToken(t *testing.T) string {
	t.Helper()
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(b)
}

type pushFixture struct {
	pool *pgxpool.Pool
	svc  *PushService
	fake *apnstest.Server
}

func newPushFixture(t *testing.T) pushFixture {
	t.Helper()
	pool := newTestPool(t)
	fake := apnstest.New(t)
	settings := mapSettings{"APNS_KEY_ID": fake.KeyID, "APNS_TEAM_ID": fake.TeamID, "APNS_PRIVATE_KEY": fake.PEM(t)}
	svc := NewPushService(pool, slog.New(slog.NewTextHandler(io.Discard, nil)), settings).WithAPNsOptions(fake.Options())
	return pushFixture{pool: pool, svc: svc, fake: fake}
}

// register adds a device for user, signed in on it (a live session).
func (f pushFixture) register(t *testing.T, user uuid.UUID, env string) string {
	t.Helper()
	tok := deviceToken(t)
	if err := f.svc.Register(context.Background(), user, tok, env); err != nil {
		t.Fatal(err)
	}
	signIn(t, f.pool, user, time.Hour)
	return tok
}

// signIn gives user a refresh token that expires after d (negative: already
// expired) and returns its id.
func signIn(t *testing.T, pool *pgxpool.Pool, user uuid.UUID, d time.Duration) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := pool.QueryRow(context.Background(), `
		INSERT INTO refresh_tokens (user_id, token_hash, expires_at) VALUES ($1, $2, now() + $3::interval) RETURNING id`,
		user, deviceToken(t), d.String()).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// loopFailures runs fn as one iteration of a loop of its own and returns how
// many failures it counted.
func loopFailures(t *testing.T, fn func(ctx context.Context)) float64 {
	t.Helper()
	name := "push_test_" + strings.ReplaceAll(uuid.NewString()[:8], "-", "")
	metrics.NewLoop(name, time.Minute).Run(context.Background(), fn)
	return metricValue(t, `productexit_loop_errors_total{loop="`+name+`"}`)
}

// notify adds a notification of kind for user, created ago before now.
func notify(t *testing.T, pool *pgxpool.Pool, user uuid.UUID, kind, link string, ago time.Duration) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := pool.QueryRow(context.Background(), `
		INSERT INTO notifications (user_id, kind, title, body, link, created_at)
		VALUES ($1, $2, 'Ana Seller outbid you on Secret App: $9,000', 'private text', $3, now() - $4::interval) RETURNING id`,
		user, kind, link, ago.String()).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func (f pushFixture) send(t *testing.T, users ...uuid.UUID) int {
	t.Helper()
	n, err := f.svc.sendDueTo(context.Background(), users)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func unpushed(t *testing.T, pool *pgxpool.Pool, users ...uuid.UUID) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM notifications WHERE user_id = ANY($1) AND pushed_at IS NULL`, users).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func deviceOwner(t *testing.T, pool *pgxpool.Pool, token string) (owner uuid.UUID, rows int) {
	t.Helper()
	if err := pool.QueryRow(context.Background(), `SELECT COALESCE(max(user_id::text), '00000000-0000-0000-0000-000000000000')::uuid, count(*) FROM push_devices WHERE token = $1`, token).
		Scan(&owner, &rows); err != nil {
		t.Fatal(err)
	}
	return owner, rows
}

func devicesOf(t *testing.T, pool *pgxpool.Pool, user uuid.UUID) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM push_devices WHERE user_id = $1`, user).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestPushDeviceRegistration(t *testing.T) {
	f := newPushFixture(t)
	ctx := context.Background()
	ana, ben := newUser(t, f.pool, "Ana"), newUser(t, f.pool, "Ben")
	cleanupUsers(t, f.pool, ana, ben)

	tok := deviceToken(t)
	for range 2 {
		if err := f.svc.Register(ctx, ana, strings.ToUpper(tok), apns.Sandbox); err != nil {
			t.Fatal(err)
		}
	}
	if owner, rows := deviceOwner(t, f.pool, tok); owner != ana || rows != 1 {
		t.Fatalf("after registering twice: owner %s, rows %d", owner, rows)
	}

	// Ben signs in on the same phone: the token moves to him.
	exec(t, f.pool, `UPDATE push_devices SET disabled_at = now() WHERE token = $1`, tok)
	if err := f.svc.Register(ctx, ben, tok, apns.Production); err != nil {
		t.Fatal(err)
	}
	var env string
	var disabled bool
	if err := f.pool.QueryRow(ctx, `SELECT environment, disabled_at IS NOT NULL FROM push_devices WHERE token = $1`, tok).Scan(&env, &disabled); err != nil {
		t.Fatal(err)
	}
	if owner, rows := deviceOwner(t, f.pool, tok); owner != ben || rows != 1 || env != apns.Production || disabled {
		t.Fatalf("after moving: owner %s rows %d env %s disabled %v", owner, rows, env, disabled)
	}

	// Ana can't remove Ben's device; unknown tokens are fine.
	if err := f.svc.Unregister(ctx, ana, tok); err != nil {
		t.Fatal(err)
	}
	if owner, rows := deviceOwner(t, f.pool, tok); owner != ben || rows != 1 {
		t.Fatal("another account removed the device")
	}
	if err := f.svc.Unregister(ctx, ben, deviceToken(t)); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Unregister(ctx, ben, tok); err != nil {
		t.Fatal(err)
	}
	if _, rows := deviceOwner(t, f.pool, tok); rows != 0 {
		t.Fatal("the owner's delete left the device")
	}

	for _, bad := range []struct{ token, env string }{
		{"", apns.Sandbox}, {"zz" + tok[2:], apns.Sandbox}, {tok[:20], apns.Sandbox}, {tok, "development"}, {tok + "/x", apns.Sandbox},
	} {
		wantCode(t, f.svc.Register(ctx, ana, bad.token, bad.env), "VALIDATION_FAILED")
	}
}

func TestPushSendsEachNotificationOnce(t *testing.T) {
	f := newPushFixture(t)
	ana, ben := newUser(t, f.pool, "Ana"), newUser(t, f.pool, "Ben")
	cleanupUsers(t, f.pool, ana, ben)
	phone, pad := f.register(t, ana, apns.Production), f.register(t, ana, apns.Sandbox)
	notify(t, f.pool, ana, "nda_approved", "/listings/old", 10*time.Minute)
	exec(t, f.pool, `UPDATE notifications SET pushed_at = now() WHERE user_id = $1`, ana) // already handled, still unread
	id := notify(t, f.pool, ana, emailtpl.Outbid, "/listings/abc", 0)
	notify(t, f.pool, ben, emailtpl.Outbid, "/listings/abc", 0) // no device

	if n := f.send(t, ana, ben); n != 2 {
		t.Fatalf("sent %d pushes, want one to each of Ana's devices", n)
	}
	for _, tok := range []string{phone, pad} {
		reqs := f.fake.To(tok)
		if len(reqs) != 1 {
			t.Fatalf("device got %d pushes", len(reqs))
		}
		r := reqs[0]
		if r.Title() != "You've been outbid" || r.Badge() != 2 || r.Payload["link"] != "/listings/abc" || r.Payload["id"] != id.String() {
			t.Fatalf("payload = %v", r.Payload)
		}
		aps := r.Payload["aps"].(map[string]any)
		if alert := aps["alert"].(map[string]any); len(alert) != 1 {
			t.Fatalf("alert = %v: want the title only", alert)
		}
	}
	if f.fake.To(phone)[0].Environment != apns.Production || f.fake.To(pad)[0].Environment != apns.Sandbox {
		t.Fatal("a device reached the wrong host")
	}
	if n := unpushed(t, f.pool, ana, ben); n != 0 {
		t.Fatalf("%d notifications left unmarked (one has no device)", n)
	}
	if n := f.send(t, ana, ben); n != 0 || len(f.fake.Requests()) != 2 {
		t.Fatal("a notification was pushed twice")
	}
}

func TestPushHonoursPreferencesAndKinds(t *testing.T) {
	f := newPushFixture(t)
	ana := newUser(t, f.pool, "Ana")
	cleanupUsers(t, f.pool, ana)
	tok := f.register(t, ana, apns.Sandbox)
	exec(t, f.pool, `UPDATE users SET notify_bids = false, notify_watchlist = false, notify_reports = true WHERE id = $1`, ana)
	notify(t, f.pool, ana, emailtpl.Outbid, "/a", 0)                 // bids: off
	notify(t, f.pool, ana, "watchlist_"+WatchSold, "/b", 0)          // watchlist: off
	notify(t, f.pool, ana, emailtpl.ListingWeeklyReport, "/c", 0)    // reports: never pushed
	notify(t, f.pool, ana, emailtpl.OfferCountered, "/d", 0)         // offers: on
	notify(t, f.pool, ana, "something_new", "/e", 0)                 // unknown kind: generic text
	read := notify(t, f.pool, ana, emailtpl.OfferCountered, "/f", 0) // read already
	exec(t, f.pool, `UPDATE notifications SET read_at = now() WHERE id = $1`, read)

	if n := f.send(t, ana); n != 2 {
		t.Fatalf("sent %d, want 2", n)
	}
	got := map[string]string{}
	for _, r := range f.fake.To(tok) {
		got[r.Payload["link"].(string)] = r.Title()
	}
	if len(got) != 2 || got["/d"] != "Your offer has a reply" || got["/e"] != "Product Exit has an update" {
		t.Fatalf("pushed %v", got)
	}
	if n := unpushed(t, f.pool, ana); n != 0 {
		t.Fatalf("%d left unmarked", n)
	}
	for _, c := range []string{"marketing", "reports", "digest"} {
		if !neverPushed[c] {
			t.Errorf("category %s can be pushed", c)
		}
	}
}

func TestPushBatchesManyUpdates(t *testing.T) {
	f := newPushFixture(t)
	ana, ben := newUser(t, f.pool, "Ana"), newUser(t, f.pool, "Ben")
	cleanupUsers(t, f.pool, ana, ben)
	anaTok, benTok := f.register(t, ana, apns.Sandbox), f.register(t, ben, apns.Sandbox)
	for i := range 5 {
		notify(t, f.pool, ana, emailtpl.OfferReceived, "/studio/"+string(rune('a'+i)), time.Duration(5-i)*time.Minute)
	}
	for i := range 3 {
		notify(t, f.pool, ben, emailtpl.OfferReceived, "/studio/"+string(rune('a'+i)), time.Duration(3-i)*time.Minute)
	}
	f.send(t, ana, ben)
	reqs := f.fake.To(anaTok)
	if len(reqs) != 1 || reqs[0].Title() != "You have 5 updates" || reqs[0].Payload["link"] != "/studio/e" || reqs[0].Badge() != 5 {
		t.Fatalf("Ana got %d pushes: %v", len(reqs), reqs)
	}
	if n := len(f.fake.To(benTok)); n != 3 {
		t.Fatalf("Ben got %d pushes, want 3", n)
	}
}

func TestPushDisablesGoneDevices(t *testing.T) {
	f := newPushFixture(t)
	ana := newUser(t, f.pool, "Ana")
	cleanupUsers(t, f.pool, ana)
	gone, bad, live := f.register(t, ana, apns.Sandbox), f.register(t, ana, apns.Production), f.register(t, ana, apns.Sandbox)
	f.fake.Answer(gone, http.StatusGone, "Unregistered")
	f.fake.Answer(bad, http.StatusBadRequest, "BadDeviceToken")
	notify(t, f.pool, ana, emailtpl.NewMessage, "/messages/1", 0)
	if n := f.send(t, ana); n != 1 {
		t.Fatalf("delivered %d, want 1", n)
	}
	var disabled int
	if err := f.pool.QueryRow(context.Background(), `SELECT count(*) FROM push_devices WHERE token = ANY($1) AND disabled_at IS NOT NULL`, []string{gone, bad}).Scan(&disabled); err != nil || disabled != 2 {
		t.Fatalf("disabled = %d, %v", disabled, err)
	}
	notify(t, f.pool, ana, emailtpl.NewMessage, "/messages/2", 0)
	f.send(t, ana)
	if len(f.fake.To(gone)) != 1 || len(f.fake.To(bad)) != 1 || len(f.fake.To(live)) != 2 {
		t.Fatal("a disabled device was sent to again")
	}
}

func TestPushWithoutCredentials(t *testing.T) {
	f := newPushFixture(t)
	ana := newUser(t, f.pool, "Ana")
	cleanupUsers(t, f.pool, ana)
	f.register(t, ana, apns.Sandbox)
	for _, settings := range []mapSettings{
		{},
		{"APNS_KEY_ID": "K", "APNS_TEAM_ID": "T", "APNS_PRIVATE_KEY": "not a key"},
		{"APNS_KEY_ID": "K", "APNS_PRIVATE_KEY": f.fake.PEM(t)},
	} {
		svc := NewPushService(f.pool, slog.New(slog.NewTextHandler(io.Discard, nil)), settings).WithAPNsOptions(f.fake.Options())
		notify(t, f.pool, ana, emailtpl.NewMessage, "/messages/1", 0)
		n, err := svc.sendDueTo(context.Background(), []uuid.UUID{ana})
		if err != nil || n != 0 {
			t.Fatalf("%v: sent %d, err %v", settings, n, err)
		}
		if unpushed(t, f.pool, ana) != 0 {
			t.Fatal("notifications left for when push is set up")
		}
	}
	if len(f.fake.Requests()) != 0 {
		t.Fatal("pushed without credentials")
	}
}

func TestPushSkipsOldNotifications(t *testing.T) {
	f := newPushFixture(t)
	ana := newUser(t, f.pool, "Ana")
	cleanupUsers(t, f.pool, ana)
	f.register(t, ana, apns.Sandbox)
	notify(t, f.pool, ana, emailtpl.NewMessage, "/messages/1", 61*time.Minute)
	if n := f.send(t, ana); n != 0 || len(f.fake.Requests()) != 0 || unpushed(t, f.pool, ana) != 0 {
		t.Fatalf("an hour-old notification: sent %d, unmarked %d", n, unpushed(t, f.pool, ana))
	}
}

func TestPushSkipsSuspendedAndMovedDevices(t *testing.T) {
	f := newPushFixture(t)
	ana, ben := newUser(t, f.pool, "Ana"), newUser(t, f.pool, "Ben")
	cleanupUsers(t, f.pool, ana, ben)
	tok := f.register(t, ana, apns.Sandbox)
	notify(t, f.pool, ana, emailtpl.NewMessage, "/messages/ana", 0)
	// Ben signs in on Ana's phone before the sender runs.
	if err := f.svc.Register(context.Background(), ben, tok, apns.Sandbox); err != nil {
		t.Fatal(err)
	}
	f.send(t, ana)
	if len(f.fake.Requests()) != 0 {
		t.Fatal("Ana's notification reached the phone Ben now uses")
	}
	signIn(t, f.pool, ben, time.Hour) // signed in, so only the suspension stops it
	exec(t, f.pool, `UPDATE users SET suspended_at = now() WHERE id = $1`, ben)
	notify(t, f.pool, ben, emailtpl.NewMessage, "/messages/ben", 0)
	f.send(t, ben)
	if len(f.fake.Requests()) != 0 || unpushed(t, f.pool, ben) != 0 {
		t.Fatal("a suspended account was pushed to")
	}
}

func TestPushAlertsCarryNoContent(t *testing.T) {
	for kind, title := range pushAlerts {
		watch, isWatch := strings.CutPrefix(kind, "watchlist_")
		switch {
		case isWatch:
			if !watchKinds[watch] {
				t.Errorf("%s: no such watch event", kind)
			}
		case kind == "report_actioned":
		default:
			def, ok := emailtpl.Lookup(kind)
			if !ok {
				t.Errorf("%s: no such email template", kind)
			} else if neverPushed[def.Category] {
				t.Errorf("%s has a title but its category %s is never pushed", kind, def.Category)
			}
		}
		if title == "" || len(title) > 60 || strings.ContainsAny(title, "{}$€£@") {
			t.Errorf("%s: title %q", kind, title)
		}
	}
	if pushTitle("no_such_kind") != "Product Exit has an update" || pushTitle(emailtpl.Outbid) != "You've been outbid" {
		t.Fatal("titles")
	}
}

// Every way an account's sessions end for good takes its devices with it.
func TestPushDevicesRemovedWhenAccountEnds(t *testing.T) {
	ctx := context.Background()
	t.Run("password reset", func(t *testing.T) {
		rf := newResetFixture(t)
		f := pushFixture{pool: rf.svc.pool, svc: NewPushService(rf.svc.pool, slog.New(slog.DiscardHandler), mapSettings{})}
		f.register(t, rf.id, apns.Sandbox)
		f.register(t, rf.id, apns.Production)
		tok := rf.request(t, rf.email)
		if err := rf.svc.ConfirmPasswordReset(ctx, tok, "new-long-password"); err != nil {
			t.Fatal(err)
		}
		rf.svc.mailWG.Wait()
		if n := devicesOf(t, f.pool, rf.id); n != 0 {
			t.Fatalf("%d devices left", n)
		}
	})
	t.Run("password change keeps them", func(t *testing.T) {
		rf := newResetFixture(t)
		f := pushFixture{pool: rf.svc.pool, svc: NewPushService(rf.svc.pool, slog.New(slog.DiscardHandler), mapSettings{})}
		f.register(t, rf.id, apns.Sandbox)
		sess, err := rf.svc.Login(ctx, rf.email, "old-long-password")
		if err != nil {
			t.Fatal(err)
		}
		if err := rf.svc.ChangePassword(ctx, rf.id, "old-long-password", "new-long-password", sess.RefreshToken); err != nil {
			t.Fatal(err)
		}
		rf.svc.mailWG.Wait()
		if n := devicesOf(t, f.pool, rf.id); n != 1 {
			t.Fatalf("%d devices, want the one kept", n)
		}
	})
	t.Run("suspension", func(t *testing.T) {
		pf := newPortalFixture(t)
		f := pushFixture{pool: pf.auth.pool, svc: NewPushService(pf.auth.pool, slog.New(slog.DiscardHandler), mapSettings{})}
		f.register(t, pf.userID, apns.Sandbox)
		if _, err := pf.admin.Suspend(ctx, pf.adminID, pf.userID, "Spam"); err != nil {
			t.Fatal(err)
		}
		if n := devicesOf(t, f.pool, pf.userID); n != 0 {
			t.Fatalf("%d devices left", n)
		}
	})
	t.Run("deletion request and anonymising", func(t *testing.T) {
		acc, authSvc := newTestAccount(t)
		f := pushFixture{pool: acc.pool, svc: NewPushService(acc.pool, slog.New(slog.DiscardHandler), mapSettings{})}
		const pw = "a-long-password"
		sess, err := authSvc.Signup(ctx, "push-del-"+uuid.NewString()+"@example.com", pw, "Del")
		if err != nil {
			t.Fatal(err)
		}
		cleanupUsers(t, acc.pool, sess.User.ID)
		f.register(t, sess.User.ID, apns.Sandbox)
		if _, err := acc.RequestDeletion(ctx, sess.User.ID, pw, "DELETE"); err != nil {
			t.Fatal(err)
		}
		if n := devicesOf(t, f.pool, sess.User.ID); n != 0 {
			t.Fatalf("deletion request left %d devices", n)
		}
		// A device registered during the grace period goes when the account is anonymised.
		f.register(t, sess.User.ID, apns.Sandbox)
		exec(t, acc.pool, `UPDATE users SET deletion_scheduled_for = now() - interval '1 minute' WHERE id = $1`, sess.User.ID)
		acc.purgeDue(ctx)
		if deleted, _ := acc.testUserState(t, sess.User.ID); !deleted {
			t.Fatal("not anonymised")
		}
		if n := devicesOf(t, f.pool, sess.User.ID); n != 0 {
			t.Fatalf("anonymising left %d devices", n)
		}
	})
}

// Only someone still signed in somewhere is pushed to: an expired, logged-out
// or reused session ends it, and signing in again brings it back.
func TestPushOnlyWhileSignedIn(t *testing.T) {
	f := newPushFixture(t)
	ana := newUser(t, f.pool, "Ana")
	cleanupUsers(t, f.pool, ana)
	tok := deviceToken(t)
	if err := f.svc.Register(context.Background(), ana, tok, apns.Sandbox); err != nil {
		t.Fatal(err)
	}
	signIn(t, f.pool, ana, -time.Minute) // expired
	notify(t, f.pool, ana, emailtpl.NewMessage, "/m/1", 0)
	if n := f.send(t, ana); n != 0 || unpushed(t, f.pool, ana) != 0 {
		t.Fatalf("expired session: sent %d", n)
	}
	session := signIn(t, f.pool, ana, time.Hour)
	exec(t, f.pool, `UPDATE refresh_tokens SET revoked_at = now() WHERE id = $1`, session) // logged out
	notify(t, f.pool, ana, emailtpl.NewMessage, "/m/2", 0)
	if n := f.send(t, ana); n != 0 {
		t.Fatalf("logged out: sent %d", n)
	}
	signIn(t, f.pool, ana, time.Hour)
	notify(t, f.pool, ana, emailtpl.NewMessage, "/m/3", 0)
	if n := f.send(t, ana); n != 1 || len(f.fake.To(tok)) != 1 || f.fake.To(tok)[0].Payload["link"] != "/m/3" {
		t.Fatalf("signed in again: sent %d", n)
	}
}

// A replayed refresh token signs the account out everywhere and takes its
// devices with it.
func TestPushDevicesRemovedOnRefreshReuse(t *testing.T) {
	rf := newRefreshFixture(t)
	f := pushFixture{pool: rf.svc.pool, svc: NewPushService(rf.svc.pool, slog.New(slog.DiscardHandler), mapSettings{})}
	f.register(t, rf.first.User.ID, apns.Sandbox)
	second := rf.refresh(t, rf.first.RefreshToken)
	rf.refresh(t, second.RefreshToken)
	rf.refused(t, rf.first.RefreshToken)
	if n := devicesOf(t, f.pool, rf.first.User.ID); n != 0 {
		t.Fatalf("%d devices left after reuse", n)
	}
}

func TestPushDeviceCap(t *testing.T) {
	f := newPushFixture(t)
	ctx := context.Background()
	ana := newUser(t, f.pool, "Ana")
	cleanupUsers(t, f.pool, ana)
	var toks []string
	for i := range pushMaxDevices {
		toks = append(toks, f.register(t, ana, apns.Sandbox))
		exec(t, f.pool, `UPDATE push_devices SET last_used_at = now() - $2::interval WHERE token = $1`, toks[i], fmt.Sprintf("%d hours", 100-i))
	}
	// The oldest is used again, so the second oldest is the one to go.
	if err := f.svc.Register(ctx, ana, toks[0], apns.Sandbox); err != nil {
		t.Fatal(err)
	}
	newest := f.register(t, ana, apns.Production)
	if n := devicesOf(t, f.pool, ana); n != pushMaxDevices {
		t.Fatalf("%d devices, want %d", n, pushMaxDevices)
	}
	for tok, want := range map[string]int{toks[0]: 1, toks[1]: 0, toks[2]: 1, newest: 1} {
		if _, rows := deviceOwner(t, f.pool, tok); rows != want {
			t.Errorf("device kept = %d, want %d", rows, want)
		}
	}
}

// One person's failure doesn't cost the others in the batch their pushes.
func TestPushCarriesOnAfterOnePersonFails(t *testing.T) {
	f := newPushFixture(t)
	ana, ben := newUser(t, f.pool, "Ana"), newUser(t, f.pool, "Ben")
	cleanupUsers(t, f.pool, ana, ben)
	f.register(t, ana, apns.Sandbox)
	benTok := f.register(t, ben, apns.Sandbox)
	notify(t, f.pool, ana, emailtpl.NewMessage, "/m/a", 2*time.Minute)
	notify(t, f.pool, ben, emailtpl.NewMessage, "/m/b", time.Minute)
	f.svc.testBeforeUser = func(id uuid.UUID) {
		if id == ana {
			panic("broken")
		}
	}
	failures := loopFailures(t, func(ctx context.Context) {
		if _, err := f.svc.sendDueTo(ctx, []uuid.UUID{ana, ben}); err != nil {
			t.Error(err)
		}
	})
	if len(f.fake.To(benTok)) != 1 || failures < 1 {
		t.Fatalf("Ben got %d pushes, failures %v", len(f.fake.To(benTok)), failures)
	}
}

// The device is checked again just before sending: a phone that signed in to
// another account after the devices were read gets nothing.
func TestPushRechecksDeviceBeforeSending(t *testing.T) {
	f := newPushFixture(t)
	ctx := context.Background()
	ana, ben := newUser(t, f.pool, "Ana"), newUser(t, f.pool, "Ben")
	cleanupUsers(t, f.pool, ana, ben)
	tok := f.register(t, ana, apns.Sandbox)
	signIn(t, f.pool, ben, time.Hour)
	notify(t, f.pool, ana, emailtpl.NewMessage, "/m/ana", 0)
	f.svc.testBeforeSend = func(repos.PushDevice) {
		if err := f.svc.Register(ctx, ben, tok, apns.Sandbox); err != nil {
			t.Error(err)
		}
	}
	if n := f.send(t, ana); n != 0 || len(f.fake.Requests()) != 0 {
		t.Fatal("Ana's notification reached the phone Ben signed in on")
	}
	if owner, _ := deviceOwner(t, f.pool, tok); owner != ben {
		t.Fatal("the moved device was disabled or lost")
	}
}

// A device APNs refuses for another reason (not gone, not busy) doesn't stop
// the others, and the failure is counted. A busy answer is in
// TestPushGivesUpWhenStillBusy.
func TestPushOneDeviceFailing(t *testing.T) {
	f := newPushFixture(t)
	f.svc.retryDelay = time.Millisecond
	ana := newUser(t, f.pool, "Ana")
	cleanupUsers(t, f.pool, ana)
	broken, fine := f.register(t, ana, apns.Sandbox), f.register(t, ana, apns.Production)
	f.fake.Answer(broken, http.StatusRequestEntityTooLarge, "PayloadTooLarge")
	notify(t, f.pool, ana, emailtpl.NewMessage, "/m/1", 0)
	var sent int
	failures := loopFailures(t, func(ctx context.Context) {
		var err error
		if sent, err = f.svc.sendDueTo(ctx, []uuid.UUID{ana}); err != nil {
			t.Error(err)
		}
	})
	if sent != 1 || len(f.fake.To(fine)) != 1 || failures != 1 {
		t.Fatalf("sent %d, fine got %d, failures %v", sent, len(f.fake.To(fine)), failures)
	}
	if n := len(f.fake.To(broken)); n != 1 {
		t.Fatalf("broken device got %d tries, want 1 (not retried)", n)
	}
	var disabled bool
	if err := f.pool.QueryRow(context.Background(), `SELECT disabled_at IS NOT NULL FROM push_devices WHERE token = $1`, broken).Scan(&disabled); err != nil || disabled {
		t.Fatal("a refusal disabled the device")
	}
}

// 429, 500 and 503 are tried once more in the same tick, never more.
func TestPushRetriesOnceWhenBusy(t *testing.T) {
	f := newPushFixture(t)
	f.svc.retryDelay = time.Millisecond
	ana := newUser(t, f.pool, "Ana")
	cleanupUsers(t, f.pool, ana)
	once, twice := f.register(t, ana, apns.Sandbox), f.register(t, ana, apns.Sandbox)
	f.fake.AnswerTimes(once, http.StatusServiceUnavailable, "ServiceUnavailable", 1)
	f.fake.AnswerTimes(twice, http.StatusTooManyRequests, "TooManyRequests", 2)
	notify(t, f.pool, ana, emailtpl.NewMessage, "/m/1", 0)
	if n := f.send(t, ana); n != 1 {
		t.Fatalf("delivered %d, want the one that worked on retry", n)
	}
	if len(f.fake.To(once)) != 2 || len(f.fake.To(twice)) != 2 {
		t.Fatalf("tries: %d and %d, want 2 each", len(f.fake.To(once)), len(f.fake.To(twice)))
	}
	f.send(t, ana)
	if len(f.fake.To(twice)) != 2 {
		t.Fatal("a refused push was tried again in a later tick")
	}
}

// Credentials APNs refuses end the tick: the rest aren't tried with them.
func TestPushStopsTickOnRefusedCredentials(t *testing.T) {
	f := newPushFixture(t)
	other := apnstest.New(t)
	f.svc.settings = mapSettings{"APNS_KEY_ID": f.fake.KeyID, "APNS_TEAM_ID": f.fake.TeamID, "APNS_PRIVATE_KEY": other.PEM(t)}
	ana, ben := newUser(t, f.pool, "Ana"), newUser(t, f.pool, "Ben")
	cleanupUsers(t, f.pool, ana, ben)
	f.register(t, ana, apns.Sandbox)
	f.register(t, ana, apns.Sandbox)
	f.register(t, ben, apns.Sandbox)
	notify(t, f.pool, ana, emailtpl.NewMessage, "/m/a", 2*time.Minute)
	notify(t, f.pool, ben, emailtpl.NewMessage, "/m/b", time.Minute)
	failures := loopFailures(t, func(ctx context.Context) {
		if _, err := f.svc.sendDueTo(ctx, []uuid.UUID{ana, ben}); err != nil {
			t.Error(err)
		}
	})
	if f.fake.Hits() != 1 || failures != 1 {
		t.Fatalf("hits %d, failures %v: want one try, then the tick stops", f.fake.Hits(), failures)
	}
	if unpushed(t, f.pool, ben) != 1 || unpushed(t, f.pool, ana) != 0 {
		t.Fatal("Ben's row, which the stopped tick never reached, wasn't left for the next tick")
	}
}

// A key that is set but unreadable is an error, counted once per key.
func TestPushUnreadableKeyCountedOnce(t *testing.T) {
	f := newPushFixture(t)
	f.svc.settings = mapSettings{"APNS_KEY_ID": "K", "APNS_TEAM_ID": "T", "APNS_PRIVATE_KEY": "not a key"}
	run := func() float64 {
		return loopFailures(t, func(ctx context.Context) {
			if _, err := f.svc.sendDueTo(ctx, []uuid.UUID{uuid.New()}); err != nil {
				t.Error(err)
			}
		})
	}
	if first, second := run(), run(); first != 1 || second != 0 {
		t.Fatalf("failures %v then %v, want 1 then 0", first, second)
	}
	f.svc.settings = mapSettings{"APNS_KEY_ID": "K", "APNS_TEAM_ID": "T", "APNS_PRIVATE_KEY": "another bad key"}
	if n := run(); n != 1 {
		t.Fatalf("a different bad key counted %v", n)
	}
}

// A device still busy after its retry is skipped for that push only: the same
// person's other devices and everyone else still get theirs, tick after tick.
func TestPushSkipsBusyDeviceOnly(t *testing.T) {
	f := newPushFixture(t)
	f.svc.retryDelay = time.Millisecond
	ana, ben := newUser(t, f.pool, "Ana"), newUser(t, f.pool, "Ben")
	cleanupUsers(t, f.pool, ana, ben)
	busy, fine, benTok := f.register(t, ana, apns.Sandbox), f.register(t, ana, apns.Sandbox), f.register(t, ben, apns.Sandbox)
	f.fake.Answer(busy, http.StatusTooManyRequests, "TooManyRequests")
	for tick := 1; tick <= 2; tick++ {
		notify(t, f.pool, ana, emailtpl.NewMessage, "/m/a", 2*time.Minute)
		notify(t, f.pool, ben, emailtpl.NewMessage, "/m/b", time.Minute)
		f.send(t, ana, ben)
		if len(f.fake.To(busy)) != 2*tick || len(f.fake.To(fine)) != tick || len(f.fake.To(benTok)) != tick {
			t.Fatalf("tick %d: busy tries %d, Ana's other device %d, Ben %d", tick,
				len(f.fake.To(busy)), len(f.fake.To(fine)), len(f.fake.To(benTok)))
		}
	}
	if unpushed(t, f.pool, ana, ben) != 0 {
		t.Fatal("rows left unmarked")
	}
}

// Three different devices in a row still busy means APNs itself is
// struggling: the tick stops, and the rows it hadn't reached go next tick.
func TestPushStopsAfterThreeBusyDevices(t *testing.T) {
	f := newPushFixture(t)
	f.svc.retryDelay = time.Millisecond
	users := []uuid.UUID{newUser(t, f.pool, "A"), newUser(t, f.pool, "B"), newUser(t, f.pool, "C"), newUser(t, f.pool, "D")}
	cleanupUsers(t, f.pool, users...)
	var toks []string
	for i, u := range users {
		toks = append(toks, f.register(t, u, apns.Sandbox))
		notify(t, f.pool, u, emailtpl.NewMessage, "/m", time.Duration(4-i)*time.Minute)
	}
	for _, tok := range toks[:3] {
		f.fake.Answer(tok, http.StatusServiceUnavailable, "ServiceUnavailable")
	}
	f.send(t, users...)
	if len(f.fake.To(toks[3])) != 0 || unpushed(t, f.pool, users[3]) != 1 || unpushed(t, f.pool, users[:3]...) != 0 {
		t.Fatalf("first tick: D got %d, D unmarked %d, others unmarked %d",
			len(f.fake.To(toks[3])), unpushed(t, f.pool, users[3]), unpushed(t, f.pool, users[:3]...))
	}
	f.send(t, users...)
	if len(f.fake.To(toks[3])) != 1 || unpushed(t, f.pool, users...) != 0 {
		t.Fatal("the row the stopped tick hadn't reached wasn't pushed next tick")
	}
	for _, tok := range toks[:3] {
		if len(f.fake.To(tok)) != 2 {
			t.Fatal("a busy push was tried again in a later tick")
		}
	}
}

// A database error in the re-check is a plain failure: not retried as busy,
// and the tick goes on.
func TestPushRecheckErrorIsNotBusy(t *testing.T) {
	f := newPushFixture(t)
	f.svc.retryDelay = time.Millisecond
	ana, ben := newUser(t, f.pool, "Ana"), newUser(t, f.pool, "Ben")
	cleanupUsers(t, f.pool, ana, ben)
	broken := f.register(t, ana, apns.Sandbox)
	others := []string{f.register(t, ben, apns.Sandbox), f.register(t, ben, apns.Sandbox), f.register(t, ben, apns.Sandbox)}
	notify(t, f.pool, ana, emailtpl.NewMessage, "/m/a", 2*time.Minute)
	notify(t, f.pool, ben, emailtpl.NewMessage, "/m/b", time.Minute)
	checks := 0
	f.svc.stillLive = func(ctx context.Context, deviceID, userID uuid.UUID) (bool, error) {
		if userID == ana {
			checks++
			return false, fmt.Errorf("re-check: %w", context.DeadlineExceeded)
		}
		return repos.PushDeviceStillLive(ctx, f.pool, deviceID, userID)
	}
	failures := loopFailures(t, func(ctx context.Context) {
		if _, err := f.svc.sendDueTo(ctx, []uuid.UUID{ana, ben}); err != nil {
			t.Error(err)
		}
	})
	if checks != 1 || len(f.fake.To(broken)) != 0 || failures != 1 {
		t.Fatalf("checks %d, tries %d, failures %v: want one check, no retry, one failure", checks, len(f.fake.To(broken)), failures)
	}
	for _, tok := range others {
		if len(f.fake.To(tok)) != 1 {
			t.Fatal("the tick stopped after a database error")
		}
	}
}

// The device is checked again before the retry too.
func TestPushRechecksBeforeRetry(t *testing.T) {
	f := newPushFixture(t)
	f.svc.retryDelay = time.Millisecond
	ctx := context.Background()
	ana, ben := newUser(t, f.pool, "Ana"), newUser(t, f.pool, "Ben")
	cleanupUsers(t, f.pool, ana, ben)
	tok := f.register(t, ana, apns.Sandbox)
	signIn(t, f.pool, ben, time.Hour)
	f.fake.AnswerTimes(tok, http.StatusServiceUnavailable, "ServiceUnavailable", 1)
	notify(t, f.pool, ana, emailtpl.NewMessage, "/m/ana", 0)
	checks := 0
	f.svc.testBeforeSend = func(repos.PushDevice) {
		if checks++; checks == 2 { // between the busy answer and the retry
			if err := f.svc.Register(ctx, ben, tok, apns.Sandbox); err != nil {
				t.Error(err)
			}
		}
	}
	f.send(t, ana)
	if checks != 2 || len(f.fake.To(tok)) != 1 {
		t.Fatalf("checks %d, tries %d: the retry went to the phone Ben signed in on", checks, len(f.fake.To(tok)))
	}
}

// A retry carries the same collapse id as the first try, so a push that did
// arrive twice shows once; a summary uses the newest notification's id.
func TestPushCollapseID(t *testing.T) {
	f := newPushFixture(t)
	f.svc.retryDelay = time.Millisecond
	ana, ben := newUser(t, f.pool, "Ana"), newUser(t, f.pool, "Ben")
	cleanupUsers(t, f.pool, ana, ben)
	anaTok, benTok := f.register(t, ana, apns.Sandbox), f.register(t, ben, apns.Sandbox)
	f.fake.AnswerTimes(anaTok, http.StatusServiceUnavailable, "ServiceUnavailable", 1)
	id := notify(t, f.pool, ana, emailtpl.NewMessage, "/m/1", 0)
	var newest uuid.UUID
	for i := range 4 {
		newest = notify(t, f.pool, ben, emailtpl.NewMessage, "/m/b", time.Duration(4-i)*time.Minute)
	}
	f.send(t, ana, ben)
	reqs := f.fake.To(anaTok)
	if len(reqs) != 2 || reqs[0].Header.Get("apns-collapse-id") != id.String() || reqs[1].Header.Get("apns-collapse-id") != id.String() {
		t.Fatalf("Ana's tries: %d", len(reqs))
	}
	if b := f.fake.To(benTok); len(b) != 1 || b[0].Header.Get("apns-collapse-id") != newest.String() {
		t.Fatalf("summary collapse id")
	}
}

// Eviction keeps the device being registered and removes disabled ones first.
func TestPushDeviceCapEvictionOrder(t *testing.T) {
	f := newPushFixture(t)
	ana := newUser(t, f.pool, "Ana")
	cleanupUsers(t, f.pool, ana)
	var toks []string
	for range pushMaxDevices {
		toks = append(toks, f.register(t, ana, apns.Sandbox))
	}
	// The others look more recently used than now (clock skew), and the newest-looking one is disabled.
	exec(t, f.pool, `UPDATE push_devices SET last_used_at = now() + interval '1 hour' WHERE user_id = $1`, ana)
	exec(t, f.pool, `UPDATE push_devices SET last_used_at = now() + interval '2 hours', disabled_at = now() WHERE token = $1`, toks[3])
	added := f.register(t, ana, apns.Sandbox)
	if _, rows := deviceOwner(t, f.pool, added); rows != 1 {
		t.Fatal("the device being registered was evicted")
	}
	if _, rows := deviceOwner(t, f.pool, toks[3]); rows != 0 {
		t.Fatal("a live device was evicted before the disabled one")
	}
	if n := devicesOf(t, f.pool, ana); n != pushMaxDevices {
		t.Fatalf("%d devices", n)
	}
}

// A key APNs refused doesn't mark rows while the client waits to sign again:
// they stay for when it can try.
func TestPushWaitingCredentialsLeaveRows(t *testing.T) {
	f := newPushFixture(t)
	other := apnstest.New(t)
	f.svc.settings = mapSettings{"APNS_KEY_ID": f.fake.KeyID, "APNS_TEAM_ID": f.fake.TeamID, "APNS_PRIVATE_KEY": other.PEM(t)}
	ana := newUser(t, f.pool, "Ana")
	cleanupUsers(t, f.pool, ana)
	f.register(t, ana, apns.Sandbox)
	notify(t, f.pool, ana, emailtpl.NewMessage, "/m/1", 0)
	f.send(t, ana) // refused: the client now waits 20 minutes
	notify(t, f.pool, ana, emailtpl.NewMessage, "/m/2", 0)
	f.send(t, ana)
	if f.fake.Hits() != 1 || unpushed(t, f.pool, ana) != 1 {
		t.Fatalf("hits %d, unmarked %d: want the second left unclaimed", f.fake.Hits(), unpushed(t, f.pool, ana))
	}
}
