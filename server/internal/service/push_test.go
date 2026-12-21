package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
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

func (f pushFixture) register(t *testing.T, user uuid.UUID, env string) string {
	t.Helper()
	tok := deviceToken(t)
	if err := f.svc.Register(context.Background(), user, tok, env); err != nil {
		t.Fatal(err)
	}
	return tok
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
