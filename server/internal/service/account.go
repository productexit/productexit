package service

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/auth"
	"github.com/productexit/productexit/server/internal/emailtpl"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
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
	avatarDir string
	webOrigin string
	now       func() time.Time
}

// NewAccountService creates the service. blobs holds the export ZIPs.
func NewAccountService(pool *pgxpool.Pool, authSvc *AuthService, blobs storage.Store, avatarDir, webOrigin string) *AccountService {
	return &AccountService{pool: pool, auth: authSvc, blobs: blobs, avatarDir: avatarDir,
		webOrigin: strings.TrimRight(webOrigin, "/"), now: time.Now}
}

// RequestDeletion schedules the account for deletion after the grace period.
// It needs the password, a fresh second factor when two-factor is on, and the
// word DELETE. It revokes every session, so the owner has to log in to stop it.
func (s *AccountService) RequestDeletion(ctx context.Context, userID uuid.UUID, password, confirm string) (time.Time, error) {
	if strings.TrimSpace(confirm) != deleteConfirm {
		return time.Time{}, apierr.Validation(`Type DELETE to confirm.`)
	}
	user, err := repos.GetUserByID(ctx, s.pool, userID)
	if err != nil {
		return time.Time{}, apierr.Unauthorized("Account not found.")
	}
	if err := requireStepUp(ctx, s.pool, userID, 0); err != nil {
		return time.Time{}, err
	}
	ok, err := auth.VerifyPassword(password, user.PasswordHash)
	if err != nil {
		return time.Time{}, err
	}
	if !ok {
		return time.Time{}, apierr.Validation("Password is incorrect.")
	}
	blockers, err := repos.DeletionBlockers(ctx, s.pool, userID)
	if err != nil {
		return time.Time{}, err
	}
	if len(blockers) > 0 {
		return time.Time{}, apierr.New(http.StatusConflict, CodeDeleteBlock, strings.Join(blockers, " "))
	}
	when := s.now().Add(deletionGrace)
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := repos.ScheduleDeletion(ctx, tx, userID, when); err != nil {
			return err
		}
		if err := repos.RevokeAllRefreshTokens(ctx, tx, userID); err != nil {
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

// RunDeleter anonymises accounts whose grace period has passed. Every instance
// runs it, and the claim skips rows another instance has locked.
func (s *AccountService) RunDeleter(ctx context.Context, every time.Duration) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			for {
				found, err := s.purgeOne(ctx)
				if err != nil {
					slog.ErrorContext(ctx, "account deletion failed", "err", err)
					break
				}
				if !found {
					break
				}
			}
		}
	}
}

// purgeOne deletes one due account. It reports whether one was due.
func (s *AccountService) purgeOne(ctx context.Context) (bool, error) {
	var (
		found       bool
		snapshot    models.User
		blocked     []string
		removeFiles []string
	)
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		id, ok, err := repos.ClaimDueDeletion(ctx, tx)
		if err != nil || !ok {
			return err
		}
		found = true
		user, err := repos.LockUser(ctx, tx, id)
		if err != nil {
			return err
		}
		// Re-checked at the end: a deal or listing that appeared during the
		// grace period means the account is not safe to remove yet.
		blocked, err = repos.DeletionBlockers(ctx, tx, id)
		if err != nil {
			return err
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
	if err != nil || !found {
		return found, err
	}
	if len(blocked) > 0 {
		return true, nil
	}
	// The file and the notice go out after the change is committed.
	if snapshot.AvatarFile != "" && !strings.ContainsAny(snapshot.AvatarFile, `/\`) {
		_ = os.Remove(filepath.Join(s.avatarDir, snapshot.AvatarFile))
	}
	for _, name := range removeFiles {
		if name != "" && !strings.ContainsAny(name, `/\`) {
			_ = os.Remove(filepath.Join(s.avatarDir, name))
		}
	}
	s.auth.sendAsync(ctx, snapshot, emailtpl.AccountDeleted, nil)
	return true, nil
}

// RequestExport queues a data export. One is allowed per 24 hours.
func (s *AccountService) RequestExport(ctx context.Context, userID uuid.UUID) (uuid.UUID, error) {
	id, ok, err := repos.RequestExport(ctx, s.pool, userID)
	if err != nil {
		return uuid.Nil, err
	}
	if ok {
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
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.ExportPending(ctx)
			s.expireExports(ctx)
		}
	}
}

// ExportPending builds every queued export. Exposed for tests.
func (s *AccountService) ExportPending(ctx context.Context) {
	for {
		e, ok, err := repos.ClaimQueuedExport(ctx, s.pool)
		if err != nil {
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
	data, err := s.buildZIP(ctx, e.UserID)
	if err == nil {
		key := "exports/" + e.ID.String() + ".zip"
		if err = s.blobs.Put(ctx, key, data, "application/zip"); err == nil {
			expires := s.now().Add(exportLifetime)
			if err = repos.MarkExportReady(ctx, s.pool, e.ID, key, int64(len(data)), expires); err == nil {
				s.emailExportReady(ctx, e.UserID, e.ID)
				return
			}
		}
	}
	// The reason is logged, never stored with personal data.
	slog.ErrorContext(ctx, "data export failed", "export_id", e.ID, "err", err)
	_ = repos.MarkExportFailed(ctx, s.pool, e.ID, "build failed")
}

func (s *AccountService) emailExportReady(ctx context.Context, userID, exportID uuid.UUID) {
	user, err := repos.GetUserByID(ctx, s.pool, userID)
	if err != nil {
		return
	}
	s.auth.sendAsync(ctx, user, emailtpl.DataExportReady, map[string]string{
		"Link": s.webOrigin + "/account/export/" + exportID.String(),
	})
}

func (s *AccountService) expireExports(ctx context.Context) {
	expired, err := repos.ExpireDueExports(ctx, s.pool)
	if err != nil {
		slog.ErrorContext(ctx, "expire exports failed", "err", err)
		return
	}
	for _, e := range expired {
		if e.FileKey != "" {
			if err := s.blobs.Delete(ctx, e.FileKey); err != nil {
				slog.WarnContext(ctx, "delete export file failed", "export_id", e.ID, "err", err)
				continue
			}
		}
		_ = repos.ClearExportFile(ctx, s.pool, e.ID)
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
	if user.AvatarFile != "" && !strings.ContainsAny(user.AvatarFile, `/\`) {
		if data, err := os.ReadFile(filepath.Join(s.avatarDir, user.AvatarFile)); err == nil {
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
	proofs, err := repos.ProofDocumentsForExport(ctx, s.pool, userID)
	if err != nil {
		return nil, err
	}
	sent, err := repos.SentAttachmentsForExport(ctx, s.pool, userID)
	if err != nil {
		return nil, err
	}
	for _, f := range append(proofs, sent...) {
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
listings.json       listings for those products
offers.json         offers you made, and offers on your listings (other people are shown by id)
bids.json           bids you placed
deals.json          deals you are a party to
conversations.json  listing conversations you took part in, with messages
nda_signatures.json NDA signatures you made
reviews.json        reviews you wrote or received
notifications.json  notifications sent to you
entitlements.json   purchases and memberships you hold
files/              files you uploaded or sent: avatar, proof of funds, message attachments

Other people's email addresses are never included. Deal and offer records show
counterparties by id and display name only.
`
