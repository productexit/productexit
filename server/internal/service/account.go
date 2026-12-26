package service

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/emailtpl"
	"github.com/productexit/productexit/server/internal/metrics"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/safego"
	"github.com/productexit/productexit/server/internal/storage"
)

const (
	deletionGrace    = 14 * 24 * time.Hour
	exportLifetime   = 7 * 24 * time.Hour
	exportCooldown   = 24 * time.Hour
	deleteConfirm    = "DELETE"
	CodeDeleteBlock  = "ACCOUNT_DELETE_BLOCKED"
	CodeExportRecent = "EXPORT_RECENT"
)

// AccountService deletes and exports accounts (epic 26). Deletion is a
// 14-day grace period, then anonymisation; an export is a ZIP of JSON built
// by a worker and kept for seven days.
type AccountService struct {
	pool      *pgxpool.Pool
	auth      *AuthService
	blobs     storage.Store
	images    *storage.Images
	webOrigin string
	billing   *BillingService
	now       func() time.Time
}

// WithBilling lets a deleted account's subscriptions be cancelled at Stripe.
func (s *AccountService) WithBilling(b *BillingService) *AccountService {
	s.billing = b
	return s
}

// NewAccountService creates the service. blobs holds the export ZIPs.
// avatarDir is the local image directory when WithImages is not used.
func NewAccountService(pool *pgxpool.Pool, authSvc *AuthService, blobs storage.Store, avatarDir, webOrigin string) *AccountService {
	return &AccountService{pool: pool, auth: authSvc, blobs: blobs, images: storage.NewImages(avatarDir, nil),
		webOrigin: strings.TrimRight(webOrigin, "/"), now: time.Now}
}

// WithImages reads and deletes profile photos and draft gallery images through
// the shared store. Nil keeps the store from NewAccountService.
func (s *AccountService) WithImages(images *storage.Images) *AccountService {
	if images != nil {
		s.images = images
	}
	return s
}

// RequestDeletion schedules the account for deletion after the grace period.
// It needs the password, a fresh second factor when two-factor is on, and the
// word DELETE. It revokes every session, so the owner has to log in to stop it.
// The last live admin is refused, matching SetRole.
func (s *AccountService) RequestDeletion(ctx context.Context, userID uuid.UUID, password, confirm string) (time.Time, error) {
	if strings.TrimSpace(confirm) != deleteConfirm {
		return time.Time{}, apierr.Validation(`Type DELETE to confirm.`)
	}
	user, err := repos.GetUserByID(ctx, s.pool, userID)
	if err != nil {
		return time.Time{}, apierr.Unauthorized("Account not found.")
	}
	if err := requireStepUp(ctx, s.pool, userID, noAmount); err != nil {
		return time.Time{}, err
	}
	if err := s.auth.checkCurrentPassword(ctx, userID, password, user.PasswordHash, "Password is incorrect."); err != nil {
		return time.Time{}, err
	}
	when := s.now().Add(deletionGrace)
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := withdrawFromMarket(ctx, tx, userID); err != nil {
			return err
		}
		blockers, err := repos.DeletionBlockers(ctx, tx, userID)
		if err != nil {
			return err
		}
		if len(blockers) > 0 {
			return apierr.New(http.StatusConflict, CodeDeleteBlock, strings.Join(blockers, " "))
		}
		locked, err := repos.LockUser(ctx, tx, userID)
		if errors.Is(err, repos.ErrNotFound) {
			return apierr.Unauthorized("Account not found.")
		}
		if err != nil {
			return err
		}
		// Same guard as SetRole: the last live admin cannot leave the platform
		// with nobody who can grant the role.
		if locked.PlatformRole == models.RoleAdmin {
			n, err := repos.CountOtherAdmins(ctx, tx, userID)
			if err != nil {
				return err
			}
			if n == 0 {
				return apierr.Conflict("Product Exit needs at least one admin.")
			}
		}
		if err := repos.ScheduleDeletion(ctx, tx, userID, when); err != nil {
			return err
		}
		if err := repos.RevokeAllRefreshTokens(ctx, tx, userID); err != nil {
			return err
		}
		if err := repos.DeleteUserPushDevices(ctx, tx, userID); err != nil {
			return err
		}
		return repos.AddAudit(ctx, tx, userID, "account.deletion_requested", "user", userID, map[string]any{"scheduledFor": when})
	})
	if err != nil {
		return time.Time{}, err
	}
	s.auth.sendAsync(ctx, user, emailtpl.AccountDeletionScheduled, map[string]string{"Date": when.Format("2 January 2006")})
	return when, nil
}

// withdrawFromMarket takes back what could still put a leaving seller's
// listing on the market or into a deal, and that they have no button to take
// back themselves: a listing in review returns to draft, and open offers on
// listings no longer for sale (a counter-offer after an auction) are declined.
// Live listings and deals are left for DeletionBlockers to report. It locks the
// listings, so check the blockers after it, in the same transaction.
func withdrawFromMarket(ctx context.Context, tx pgx.Tx, userID uuid.UUID) error {
	listings, err := repos.SellerMarketListings(ctx, tx, userID)
	if err != nil {
		return err
	}
	for _, l := range listings {
		switch l.Status {
		case models.ListingPendingReview:
			if err := repos.RequestListingChanges(ctx, tx, l.ID, ""); err != nil {
				return err
			}
			if err := repos.AddAudit(ctx, tx, userID, "listing.review_withdrawn", "listing", l.ID, map[string]any{"reason": "account deletion"}); err != nil {
				return err
			}
		case models.ListingEnded:
		default:
			continue
		}
		declined, err := repos.DeclinePendingOffers(ctx, tx, l.ID)
		if err != nil {
			return err
		}
		for _, o := range declined {
			if err := notifyOffer(ctx, tx, offerEvent{
				key: emailtpl.OfferDeclined, offerID: o.ID, listingID: l.ID, buyerID: o.BuyerID, sellerID: userID, amount: moneyIn(o.AmountCents, o.Currency),
			}); err != nil {
				return err
			}
		}
	}
	return nil
}

// RunDeleter anonymises accounts whose grace period has passed. Every instance
// runs it, and the claim skips rows another instance has locked.
func (s *AccountService) RunDeleter(ctx context.Context, every time.Duration) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	loop := metrics.NewLoop("account_deleter", every)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			loop.Run(ctx, func(ctx context.Context) {
				safego.Run(ctx, "account deleter", func() { s.purgeDue(ctx) })
			})
		}
	}
}

// purgeDue deletes every due account. One that fails is logged and left for the
// next pass, and the ones behind it still run.
func (s *AccountService) purgeDue(ctx context.Context) {
	defer s.cancelDeadSubscriptions(ctx)
	var failed []uuid.UUID
	for {
		var id uuid.UUID
		err := safego.Call(ctx, "delete account", func() error { return s.purgeOne(ctx, failed, &id) })
		if err != nil {
			metrics.Fail(ctx, err)
			slog.ErrorContext(ctx, "account deletion failed", "user_id", id, "err", err)
			failed = append(failed, id)
		}
		if id == uuid.Nil {
			return // none left, or the claim itself failed
		}
	}
}

// cancelDeadSubscriptions ends at Stripe what deleted accounts still pay for
// (nobody could sign in to stop it) and what a lost dispute has ended. It runs after the deletions have committed,
// and one that fails is tried again on the next pass.
func (s *AccountService) cancelDeadSubscriptions(ctx context.Context) {
	if s.billing == nil {
		return
	}
	client, _ := s.billing.stripeConfig()
	if client == nil {
		return
	}
	refs, err := repos.SubscriptionsToCancel(ctx, s.pool)
	if err != nil {
		metrics.Fail(ctx, err)
		slog.ErrorContext(ctx, "subscriptions to cancel", "err", err)
		return
	}
	for _, ref := range refs {
		err := safego.Call(ctx, "cancel subscription", func() error {
			if err := client.CancelSubscription(ctx, ref); err != nil {
				return err
			}
			return repos.RevokeSubscriptionEntitlements(ctx, s.pool, ref)
		})
		if err != nil {
			metrics.Fail(ctx, err)
			slog.ErrorContext(ctx, "could not cancel a subscription", "err", err)
		}
	}
}

// purgeOne deletes one due account that isn't in skip. It sets claimed before
// doing anything to the account, so the caller knows which one failed. claimed
// stays unset when none is due.
func (s *AccountService) purgeOne(ctx context.Context, skip []uuid.UUID, claimed *uuid.UUID) error {
	var (
		snapshot    models.User
		blocked     []string
		removeFiles []string
	)
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		id, ok, err := repos.ClaimDueDeletion(ctx, tx, skip)
		if err != nil || !ok {
			return err
		}
		*claimed = id
		user, err := repos.LockUser(ctx, tx, id)
		if err != nil {
			return err
		}
		// Normally done when the deletion was requested. A late payment can have
		// put a listing in review since.
		if err := withdrawFromMarket(ctx, tx, id); err != nil {
			return err
		}
		// Re-checked at the end: a deal or listing that appeared during the
		// grace period means the account is not safe to remove yet.
		blocked, err = repos.DeletionBlockers(ctx, tx, id)
		if err != nil {
			return err
		}
		// A colleague may have been demoted during the grace period. Do not
		// anonymise the last live admin.
		if user.PlatformRole == models.RoleAdmin {
			n, err := repos.CountOtherAdmins(ctx, tx, id)
			if err != nil {
				return err
			}
			if n == 0 {
				blocked = append(blocked, "Product Exit needs at least one admin.")
			}
		}
		if len(blocked) > 0 {
			if err := repos.CancelDeletion(ctx, tx, id); err != nil {
				return err
			}
			return repos.AddAudit(ctx, tx, id, "account.deletion_blocked", "user", id, map[string]any{"reasons": len(blocked)})
		}
		// Gallery images of drafts are removed from disk after commit.
		if drafts, err := repos.DraftImageFiles(ctx, tx, id); err != nil {
			return err
		} else {
			removeFiles = append(removeFiles, drafts...)
		}
		if err := repos.DeleteDrafts(ctx, tx, id); err != nil {
			return err
		}
		if err := repos.ClearPersonalRecords(ctx, tx, id); err != nil {
			return err
		}
		placeholder := fmt.Sprintf("deleted+%s@productexit.invalid", id)
		if err := repos.AnonymiseUser(ctx, tx, id, placeholder); err != nil {
			return err
		}
		snapshot = user
		return repos.AddAudit(ctx, tx, id, "account.deleted", "user", id, map[string]any{})
	})
	if err != nil || *claimed == uuid.Nil || len(blocked) > 0 {
		return err
	}
	// The file and the notice go out after the change is committed.
	if snapshot.AvatarFile != "" {
		deleteImage(ctx, s.images, storage.PrefixAvatars, imageFileBase(snapshot.AvatarFile))
	}
	for _, name := range removeFiles {
		deleteImage(ctx, s.images, storage.PrefixProductImages, imageFileBase(name))
	}
	s.auth.sendAsync(ctx, snapshot, emailtpl.AccountDeleted, nil)
	return nil
}

// errPasswordNeeded answers a request without the password. Installed apps from
// before it was needed show this text, so it says what to do.
var errPasswordNeeded = apierr.New(http.StatusBadRequest, "PASSWORD_REQUIRED",
	"Enter your password to do this. If the app doesn't ask for it, update the app or use the website.")

// RequestExport queues a data export. One is allowed per 24 hours. The ZIP holds
// everything the account can see, so it needs the password and, with two-factor
// on, a fresh code; the owner is emailed at once.
func (s *AccountService) RequestExport(ctx context.Context, userID uuid.UUID, password string) (uuid.UUID, error) {
	user, err := repos.GetUserByID(ctx, s.pool, userID)
	if err != nil {
		return uuid.Nil, apierr.Unauthorized("Account not found.")
	}
	if err := requireStepUp(ctx, s.pool, userID, noAmount); err != nil {
		return uuid.Nil, err
	}
	if password == "" {
		return uuid.Nil, errPasswordNeeded
	}
	if err := s.auth.checkCurrentPassword(ctx, userID, password, user.PasswordHash, "Password is incorrect."); err != nil {
		return uuid.Nil, err
	}
	id, ok, err := repos.RequestExport(ctx, s.pool, userID)
	if err != nil {
		return uuid.Nil, err
	}
	if ok {
		s.auth.sendAsync(ctx, user, emailtpl.DataExportRequested, nil)
		return id, nil
	}
	last, _, err := repos.LastExportRequest(ctx, s.pool, userID)
	if err != nil {
		return uuid.Nil, err
	}
	wait := time.Until(last.Add(exportCooldown))
	if wait < time.Minute {
		wait = time.Minute
	}
	return uuid.Nil, apierr.RateLimited(wait)
}

// ExportResult is what a download returns: the ZIP once ready, otherwise a
// status for the page to show while the worker runs.
type ExportResult struct {
	Status string
	Data   []byte
}

// Download returns the export when it is ready and still within its window.
// Anyone but the owner gets a 404.
func (s *AccountService) Download(ctx context.Context, userID, exportID uuid.UUID) (ExportResult, error) {
	e, err := repos.GetExportForUser(ctx, s.pool, userID, exportID)
	if err != nil {
		return ExportResult{}, apierr.NotFound("Export not found.")
	}
	switch e.Status {
	case "queued", "running":
		return ExportResult{Status: e.Status}, nil
	case "failed":
		return ExportResult{}, apierr.New(http.StatusConflict, "EXPORT_FAILED", "The export could not be built. Request a new one tomorrow or contact support.")
	case "expired":
		return ExportResult{}, apierr.NotFound("This export has expired. Request a new one.")
	case "ready":
		if e.ExpiresAt != nil && !s.now().Before(*e.ExpiresAt) {
			return ExportResult{}, apierr.NotFound("This export has expired. Request a new one.")
		}
		data, err := s.blobs.Get(ctx, e.FileKey)
		if err != nil {
			return ExportResult{}, err
		}
		return ExportResult{Status: "ready", Data: data}, nil
	default:
		return ExportResult{}, apierr.NotFound("Export not found.")
	}
}

// RunExporter builds queued exports and deletes expired files. Every instance
// runs it; a claim takes one export at a time.
func (s *AccountService) RunExporter(ctx context.Context, every time.Duration) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	loop := metrics.NewLoop("data_exporter", every)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			loop.Run(ctx, func(ctx context.Context) {
				safego.Run(ctx, "data exporter", func() {
					s.ExportPending(ctx)
				})
				safego.Run(ctx, "export expiry", func() {
					s.expireExports(ctx)
				})
			})
		}
	}
}

// ExportPending builds every queued export, and those whose build was
// interrupted. Exposed for tests.
func (s *AccountService) ExportPending(ctx context.Context) {
	if n, err := repos.FailAbandonedExports(ctx, s.pool); err != nil {
		metrics.Fail(ctx, err)
		slog.ErrorContext(ctx, "fail abandoned exports", "err", err)
	} else if n > 0 {
		slog.WarnContext(ctx, "gave up on interrupted data exports", "count", n)
	}
	for {
		e, ok, err := repos.ClaimQueuedExport(ctx, s.pool)
		if err != nil {
			metrics.Fail(ctx, err)
			slog.ErrorContext(ctx, "claim export failed", "err", err)
			return
		}
		if !ok {
			return
		}
		s.buildOne(ctx, e)
	}
}

func (s *AccountService) buildOne(ctx context.Context, e repos.ExportRow) {
	var data []byte
	// A panic fails this export at once, rather than leaving it until its lease runs out.
	err := safego.Call(ctx, "build data export", func() (err error) {
		data, err = s.buildZIP(ctx, e.UserID)
		return err
	})
	if err == nil {
		key := "exports/" + e.ID.String() + ".zip"
		if err = s.blobs.Put(ctx, key, data, "application/zip"); err == nil {
			expires := s.now().Add(exportLifetime)
			var first bool
			if first, err = repos.MarkExportReady(ctx, s.pool, e.ID, key, int64(len(data)), expires); err == nil {
				if first {
					s.emailExportReady(ctx, e.UserID, e.ID)
				}
				return
			}
		}
	}
	// The reason is logged, never stored with personal data.
	metrics.Fail(ctx, fmt.Errorf("data export: %w", err))
	slog.ErrorContext(ctx, "data export failed", "export_id", e.ID, "err", err)
	if err := repos.MarkExportFailed(ctx, s.pool, e.ID, "build failed"); err != nil {
		metrics.Fail(ctx, err)
		slog.ErrorContext(ctx, "data export failure not saved", "export_id", e.ID, "err", err)
	}
}

func (s *AccountService) emailExportReady(ctx context.Context, userID, exportID uuid.UUID) {
	user, err := repos.GetUserByID(ctx, s.pool, userID)
	if err != nil {
		return
	}
	s.auth.sendAsync(ctx, user, emailtpl.DataExportReady, map[string]string{
		"Link": s.webOrigin + "/account/data?export=" + exportID.String(),
	})
}

func (s *AccountService) expireExports(ctx context.Context) {
	expired, err := repos.ExpireDueExports(ctx, s.pool)
	if err != nil {
		metrics.Fail(ctx, err)
		slog.ErrorContext(ctx, "expire exports failed", "err", err)
		return
	}
	for _, e := range expired {
		if e.FileKey != "" {
			if err := s.blobs.Delete(ctx, e.FileKey); err != nil {
				metrics.Fail(ctx, err)
				slog.WarnContext(ctx, "delete export file failed", "export_id", e.ID, "err", err)
				continue
			}
		}
		if err := repos.ClearExportFile(ctx, s.pool, e.ID); err != nil {
			metrics.Fail(ctx, err)
			slog.ErrorContext(ctx, "clear expired export failed", "export_id", e.ID, "err", err)
		}
	}
}

// buildZIP assembles the export: one JSON file per area, and the owner's own
// uploaded files. Nothing from another person's account row is included.
func (s *AccountService) buildZIP(ctx context.Context, userID uuid.UUID) ([]byte, error) {
	sections, err := repos.ExportSections(ctx, s.pool, userID)
	if err != nil {
		return nil, err
	}
	user, err := repos.GetUserByID(ctx, s.pool, userID)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	put := func(name string, data []byte) error {
		w, err := zw.Create(name)
		if err != nil {
			return err
		}
		_, err = w.Write(data)
		return err
	}
	if err := put("README.txt", []byte(exportReadme)); err != nil {
		return nil, err
	}
	for name, raw := range sections {
		var pretty bytes.Buffer
		if err := json.Indent(&pretty, raw, "", "  "); err != nil {
			return nil, err
		}
		if err := put(name, pretty.Bytes()); err != nil {
			return nil, err
		}
	}
	if user.AvatarFile != "" && s.images != nil && !strings.ContainsAny(user.AvatarFile, `/\`) {
		if data, err := s.images.GetImage(ctx, storage.PrefixAvatars, user.AvatarFile); err == nil {
			if err := put("files/"+user.AvatarFile, data); err != nil {
				return nil, err
			}
		}
	}
	dataRoom, err := repos.OwnedDataRoomFiles(ctx, s.pool, userID)
	if err != nil {
		return nil, err
	}
	for _, f := range dataRoom {
		data, err := s.blobs.Get(ctx, f.StorageKey)
		if err != nil {
			return nil, err
		}
		if err := put("files/dataroom/"+safeFilename(f.ProductName)+"/"+safeFilename(f.Name), data); err != nil {
			return nil, err
		}
	}
	signed, err := repos.OwnExecutedCopies(ctx, s.pool, userID)
	if err != nil {
		return nil, err
	}
	for _, c := range signed {
		file, err := readExecutedCopy(ctx, s.blobs, c)
		if err != nil {
			return nil, err
		}
		if err := put("files/signed-documents/"+c.DocumentID.String()+"-"+safeFilename(file.Filename), file.Data); err != nil {
			return nil, err
		}
	}
	proofs, err := repos.ProofDocumentsForExport(ctx, s.pool, userID)
	if err != nil {
		return nil, err
	}
	sent, err := repos.SentAttachmentsForExport(ctx, s.pool, userID)
	if err != nil {
		return nil, err
	}
	exports, err := repos.ChannelFilesForExport(ctx, s.pool, userID)
	if err != nil {
		return nil, err
	}
	for _, f := range slices.Concat(proofs, sent, exports) {
		name := "files/" + f.ID.String() + "-" + safeFilename(f.Filename)
		if err := put(name, f.Data); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// safeFilename keeps the base name and strips anything that could escape the folder.
func safeFilename(name string) string {
	base := path.Base(strings.ReplaceAll(name, `\`, "/"))
	if base == "." || base == "/" || base == "" {
		return "file"
	}
	return strings.Map(func(r rune) rune {
		if r < 32 || r == ':' || r == '"' {
			return '_'
		}
		return r
	}, base)
}

const exportReadme = `Product Exit data export

This ZIP holds the personal data Product Exit keeps about your account.

profile.json        your account details and settings (no password or third-party identifiers)
products.json       products you own
channels.json       details of the social channels you own or sold
channel_reviews.json  reviews of a channel's revenue you asked for
listings.json       listings you made, including for products you have sold
offers.json         offers you made, and offers on your listings (other people are shown by id)
bids.json           bids you placed
deals.json          deals you are a party to
conversations.json  listing conversations you took part in, with messages (not the text of removed ones)
nda_signatures.json NDA signatures you made
signatures.json     the audit record of each document you signed: time, IP address, browser and text
signed_documents.json  your executed copies of signed documents; the PDFs are in files/signed-documents/
reviews.json        reviews you wrote, and published reviews of you
blocked_people.json people you have blocked
notifications.json  notifications sent to you
entitlements.json   purchases and memberships you hold
files/              files you uploaded or sent: avatar, proof of funds, channel revenue exports, message attachments

Other people's email addresses are never included. Deal and offer records show
counterparties by id and display name only.
`
