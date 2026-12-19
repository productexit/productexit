package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/mail"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/checkr"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/storage"
)

const (
	maxAboutLen     = 2000
	maxExpertise    = 12
	maxExpertiseLen = 80
	maxAvatarBytes  = 2 << 20
	maxWorkCityLen  = 80
)

// ProfileOptions configures photo storage and Checkr.
type ProfileOptions struct {
	// AvatarDir is the local directory for photos when Images is not set.
	// Empty uses a directory under the system temp dir.
	AvatarDir             string
	Package               string
	Node                  string
	WebhookSecret         string
	AllowUnsignedWebhooks bool
}

// ProfileService owns profile edits, photos, and Checkr background checks.
type ProfileService struct {
	pool                  *pgxpool.Pool
	checkr                *checkr.Client
	images                *storage.Images
	pkg                   string
	node                  string
	webhookSecret         string
	allowUnsignedWebhooks bool
	settings              Settings
	checkrCache           cachedClient[*checkr.Client]
}

// NewProfileService creates a ProfileService. A nil Checkr client disables
// starting new checks; webhooks still apply when they arrive.
func NewProfileService(pool *pgxpool.Pool, client *checkr.Client, opts ProfileOptions) *ProfileService {
	pkg := opts.Package
	if pkg == "" {
		pkg = "tasker_standard"
	}
	return &ProfileService{
		pool:                  pool,
		checkr:                client,
		images:                storage.NewImages(opts.AvatarDir, nil),
		pkg:                   pkg,
		node:                  opts.Node,
		webhookSecret:         opts.WebhookSecret,
		allowUnsignedWebhooks: opts.AllowUnsignedWebhooks,
	}
}

// WithSettings makes the Checkr key, package, node and webhook secret follow
// live settings, so an admin's change applies without a restart.
func (s *ProfileService) WithSettings(settings Settings) *ProfileService {
	s.settings = settings
	return s
}

// WithImages stores photos through the shared image store, so S3 settings
// apply without a restart. Nil keeps the store from NewProfileService.
func (s *ProfileService) WithImages(images *storage.Images) *ProfileService {
	if images != nil {
		s.images = images
	}
	return s
}

// checkrConfig returns the current client (nil when no API key is set), package,
// node and webhook secret.
func (s *ProfileService) checkrConfig() (client *checkr.Client, pkg, node, secret string) {
	if s.settings == nil {
		return s.checkr, s.pkg, s.node, s.webhookSecret
	}
	pkg = s.settings.Get("CHECKR_PACKAGE")
	if pkg == "" {
		pkg = "tasker_standard"
	}
	key, base := s.settings.Get("CHECKR_API_KEY"), s.settings.Get("CHECKR_API_BASE")
	client = s.checkrCache.get(key+"\x00"+base, key != "", func() *checkr.Client { return checkr.New(key, base) })
	return client, pkg, s.settings.Get("CHECKR_NODE"), s.settings.Get("CHECKR_WEBHOOK_SECRET")
}

// Public returns the profile other people can see.
func (s *ProfileService) Public(ctx context.Context, id uuid.UUID) (models.PublicProfile, error) {
	p, err := repos.GetPublicProfile(ctx, s.pool, id)
	if errors.Is(err, repos.ErrNotFound) {
		return models.PublicProfile{}, apierr.NotFound("Profile not found.")
	}
	if err != nil {
		return models.PublicProfile{}, err
	}
	if err := AttachPublicBuyer(ctx, s.pool, &p); err != nil {
		return models.PublicProfile{}, err
	}
	if err := AttachTrackRecord(ctx, s.pool, &p); err != nil {
		return models.PublicProfile{}, err
	}
	return p, nil
}

const (
	reviewPageDefault = 20
	reviewPageMax     = 50
)

// ProfileReviewPage is one page of a profile's reviews. NextCursor is empty on the last page.
type ProfileReviewPage struct {
	Reviews    []models.Review `json:"reviews"`
	NextCursor *string         `json:"nextCursor"`
}

// Reviews returns a page of a user's published, unhidden reviews, newest first.
// limit <= 0 means the default; the cursor comes from a previous page.
func (s *ProfileService) Reviews(ctx context.Context, id uuid.UUID, limit int, cursor string) (ProfileReviewPage, error) {
	if limit <= 0 {
		limit = reviewPageDefault
	}
	if limit > reviewPageMax {
		limit = reviewPageMax
	}
	var at time.Time
	var after uuid.UUID
	hasCursor := cursor != ""
	if hasCursor {
		raw, err := base64.RawURLEncoding.DecodeString(cursor)
		micros, idText, ok := strings.Cut(string(raw), "|")
		var n int64
		if err == nil && ok {
			n, err = strconv.ParseInt(micros, 10, 64)
		}
		if err == nil && ok {
			after, err = uuid.Parse(idText)
		}
		if err != nil || !ok {
			return ProfileReviewPage{}, apierr.Validation("Invalid cursor.")
		}
		at = time.UnixMicro(n).UTC()
	}
	if _, err := repos.GetPublicProfile(ctx, s.pool, id); errors.Is(err, repos.ErrNotFound) {
		return ProfileReviewPage{}, apierr.NotFound("Profile not found.")
	} else if err != nil {
		return ProfileReviewPage{}, err
	}
	rows, err := repos.ProfileReviewsAfter(ctx, s.pool, id, limit+1, at, after, hasCursor)
	if err != nil {
		return ProfileReviewPage{}, err
	}
	page := ProfileReviewPage{Reviews: rows}
	if len(rows) > limit {
		page.Reviews = rows[:limit]
		last := page.Reviews[limit-1]
		if last.PublishedAt == nil {
			return ProfileReviewPage{}, errors.New("review without publish time")
		}
		next := base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatInt(last.PublishedAt.UnixMicro(), 10) + "|" + last.ID.String()))
		page.NextCursor = &next
	}
	return page, nil
}

// CheckText refuses a profile edit with objectionable new text. The HTTP
// handler calls it before an email change, which is saved first, so a refused
// edit changes nothing. Update checks again.
func (s *ProfileService) CheckText(ctx context.Context, userID uuid.UUID, first, last, about string, expertise []string) error {
	stored, err := repos.GetUserByID(ctx, s.pool, userID)
	if errors.Is(err, repos.ErrNotFound) {
		return apierr.Unauthorized("Account not found.")
	}
	if err != nil {
		return err
	}
	first, last, about = strings.TrimSpace(first), strings.TrimSpace(last), strings.TrimSpace(about)
	display := fullName(first, last)
	var name []string
	if stored.FirstName == "" && stored.LastName == "" {
		// The account has only a display name, which may be saved again in two parts.
		name = []string{changedText(stored.DisplayName, &display)}
	} else {
		name = []string{changedText(stored.FirstName, &first), changedText(stored.LastName, &last)}
		if first != stored.FirstName && last != stored.LastName {
			name = append(name, display) // a phrase can span the two
		}
	}
	items := make([]string, len(expertise))
	for i, item := range expertise {
		items[i] = strings.TrimSpace(item)
	}
	return requireCleanText(slices.Concat(name, addedText(stored.Expertise, items), []string{changedText(stored.About, &about)})...)
}

func fullName(first, last string) string { return first + " " + last }

// Update saves the owner's profile. The display name becomes "First Last".
func (s *ProfileService) Update(ctx context.Context, userID uuid.UUID, first, last, email, about string, expertise []string) (models.User, error) {
	fields, err := cleanProfile(first, last, email, about, expertise)
	if err != nil {
		return models.User{}, err
	}
	if err := s.CheckText(ctx, userID, fields.first, fields.last, fields.about, fields.expertise); err != nil {
		return models.User{}, err
	}
	user, err := repos.UpdateProfile(ctx, s.pool, userID, fields.first, fields.last, fields.display, fields.email, fields.about, fields.expertise)
	if errors.Is(err, repos.ErrConflict) {
		return models.User{}, apierr.Conflict("An account with that email already exists.")
	}
	if errors.Is(err, repos.ErrNotFound) {
		return models.User{}, apierr.Unauthorized("Account not found.")
	}
	return user, err
}

// SaveAvatar stores a JPEG, PNG, or WebP and points the profile at it.
func (s *ProfileService) SaveAvatar(ctx context.Context, userID uuid.UUID, data []byte) (models.User, error) {
	name, err := saveImage(ctx, s.images, storage.PrefixAvatars, userID.String(), data)
	if err != nil {
		return models.User{}, err
	}
	return repos.SetAvatarFile(ctx, s.pool, userID, name)
}

// OpenAvatar returns the user's photo.
func (s *ProfileService) OpenAvatar(ctx context.Context, userID uuid.UUID) ([]byte, string, error) {
	user, err := repos.GetUserByID(ctx, s.pool, userID)
	if errors.Is(err, repos.ErrNotFound) {
		return nil, "", apierr.NotFound("Profile photo not found.")
	}
	if err != nil {
		return nil, "", err
	}
	return readImage(ctx, s.images, storage.PrefixAvatars, user.AvatarFile, "Profile photo not found.")
}

// StartBackgroundCheck opens a Checkr invitation. A clear result, delivered
// later by webhook, is what adds the green check.
func (s *ProfileService) StartBackgroundCheck(ctx context.Context, userID uuid.UUID, workState, workCity string) (models.User, string, error) {
	checkrClient, pkg, node, _ := s.checkrConfig()
	if checkrClient == nil {
		return models.User{}, "", apierr.Unavailable("Background checks are not configured. Add a Checkr API key to enable them.")
	}
	state, city, err := cleanWorkLocation(workState, workCity)
	if err != nil {
		return models.User{}, "", err
	}

	var user models.User
	var invitationURL string
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		u, err := repos.LockUser(ctx, tx, userID)
		if errors.Is(err, repos.ErrNotFound) {
			return apierr.Unauthorized("Account not found.")
		}
		if err != nil {
			return err
		}
		if u.FirstName == "" || u.LastName == "" {
			return apierr.Validation("Save your first and last name before starting a background check.")
		}
		switch u.BackgroundCheckStatus {
		case models.BackgroundClear:
			return apierr.Conflict("Your background check is already clear.")
		case models.BackgroundSuspended:
			return apierr.Conflict("Checkr is waiting on more information for your current background check.")
		}
		if u.BackgroundCheckStatus == models.BackgroundPending && u.CheckrInvitationURL != "" &&
			u.CheckrInvitationExpiresAt != nil && time.Now().Before(*u.CheckrInvitationExpiresAt) {
			user = u
			invitationURL = u.CheckrInvitationURL
			return nil
		}
		if u.BackgroundCheckStatus == models.BackgroundPending && u.CheckrReportID != "" {
			return apierr.Conflict("Checkr is running your background check.")
		}
		if err := payForBackgroundCheck(ctx, tx, u); err != nil {
			return err
		}

		candidateID := u.CheckrCandidateID
		if candidateID == "" {
			candidateID, err = checkrClient.CreateCandidate(ctx, u.FirstName, u.LastName, u.Email, u.ID.String())
			if err != nil {
				return checkrFailure(ctx, err)
			}
		} else if err := checkrClient.UpdateCandidate(ctx, candidateID, u.Email); err != nil {
			// The apply link still works if Checkr refuses the email sync.
			var apiErr *checkr.APIError
			if errors.As(err, &apiErr) {
				slog.ErrorContext(ctx, "checkr candidate email update failed", "status", apiErr.Status)
			} else {
				slog.ErrorContext(ctx, "checkr candidate email update failed", "err", err)
			}
		}
		inv, err := checkrClient.CreateInvitation(ctx, candidateID, pkg, node, state, city)
		if err != nil {
			return checkrFailure(ctx, err)
		}
		if !checkrHostedURL(inv.URL) {
			slog.ErrorContext(ctx, "checkr invitation url rejected", "url", inv.URL)
			return apierr.New(http.StatusBadGateway, "BAD_GATEWAY", "Checkr returned an unexpected invitation link.")
		}
		user, err = repos.SaveCheckrInvitation(ctx, tx, userID, candidateID, inv.ID, inv.URL, inv.ExpiresAt)
		if err != nil {
			return err
		}
		invitationURL = inv.URL
		return repos.AddAudit(ctx, tx, userID, "user.background_check_started", "user", userID, map[string]any{
			"status": models.BackgroundPending,
		})
	})
	return user, invitationURL, err
}

// HandleCheckrWebhook applies a signed Checkr event. A clear report result is
// the only outcome that marks the profile verified. The body is not stored.
func (s *ProfileService) HandleCheckrWebhook(ctx context.Context, body []byte, signature string) error {
	_, _, _, webhookSecret := s.checkrConfig()
	if webhookSecret == "" {
		if !s.allowUnsignedWebhooks {
			return apierr.Unauthorized("Webhook signature is not configured.")
		}
	} else if !checkr.ValidSignature(webhookSecret, signature, body) {
		return apierr.Unauthorized("Invalid Checkr signature.")
	}
	ev, err := checkr.ParseEvent(body)
	if err != nil {
		return apierr.BadRequest("Invalid Checkr event.")
	}
	if ev.CandidateID == "" {
		return nil
	}
	user, err := repos.GetUserByCheckrCandidateID(ctx, s.pool, ev.CandidateID)
	if errors.Is(err, repos.ErrNotFound) {
		slog.InfoContext(ctx, "checkr webhook for unknown candidate", "type", ev.Type)
		return nil
	}
	if err != nil {
		return err
	}
	if ev.InvitationID != "" && user.CheckrInvitationID != "" && ev.InvitationID != user.CheckrInvitationID {
		return nil
	}
	next, changed := checkr.NextStatus(user.BackgroundCheckStatus, ev)
	if !changed && (ev.ReportID == "" || ev.ReportID == user.CheckrReportID) {
		return nil
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		updated, err := repos.ApplyBackgroundCheck(ctx, tx, ev.CandidateID, next, ev.ReportID)
		if errors.Is(err, repos.ErrNotFound) {
			return nil
		}
		if err != nil || !changed {
			return err
		}
		return repos.AddAudit(ctx, tx, updated.ID, "user.background_check", "user", updated.ID, map[string]any{
			"from": user.BackgroundCheckStatus,
			"to":   next,
		})
	})
}

func checkrFailure(ctx context.Context, err error) error {
	var apiErr *checkr.APIError
	if errors.As(err, &apiErr) {
		body := apiErr.Body
		if len(body) > 200 {
			body = body[:200]
		}
		slog.ErrorContext(ctx, "checkr request failed", "status", apiErr.Status, "body", body)
		if apiErr.Status >= 400 && apiErr.Status < 500 {
			return apierr.Validation("Checkr couldn't start the background check. Check the work location and try again.")
		}
	} else {
		slog.ErrorContext(ctx, "checkr request failed", "err", err)
	}
	return apierr.New(http.StatusBadGateway, "BAD_GATEWAY", "Checkr couldn't start the background check. Try again shortly.")
}

func checkrHostedURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "checkr.com" || host == "checkr-staging.com" ||
		strings.HasSuffix(host, ".checkr.com") || strings.HasSuffix(host, ".checkr-staging.com")
}

type profileFields struct {
	first, last, display, email, about string
	expertise                          []string
}

func cleanProfile(first, last, email, about string, expertise []string) (profileFields, error) {
	first = strings.TrimSpace(first)
	last = strings.TrimSpace(last)
	email = normalizeEmail(email)
	about = strings.TrimSpace(about)
	if first == "" || utf8.RuneCountInString(first) > maxDisplayNameLen {
		return profileFields{}, apierr.Validation(fmt.Sprintf("First name is required (max %d characters).", maxDisplayNameLen))
	}
	if last == "" || utf8.RuneCountInString(last) > maxDisplayNameLen {
		return profileFields{}, apierr.Validation(fmt.Sprintf("Last name is required (max %d characters).", maxDisplayNameLen))
	}
	display := fullName(first, last)
	if utf8.RuneCountInString(display) > maxDisplayNameLen {
		return profileFields{}, apierr.Validation(fmt.Sprintf("First and last name together must be %d characters or fewer.", maxDisplayNameLen))
	}
	if _, err := mail.ParseAddress(email); err != nil || !strings.Contains(email, "@") {
		return profileFields{}, apierr.Validation("Enter a valid email address.")
	}
	if utf8.RuneCountInString(about) > maxAboutLen {
		return profileFields{}, apierr.Validation(fmt.Sprintf("About you must be %d characters or fewer.", maxAboutLen))
	}
	cleaned := make([]string, 0, len(expertise))
	seen := map[string]struct{}{}
	for _, item := range expertise {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		if strings.ContainsAny(item, "\r\n") || utf8.RuneCountInString(item) > maxExpertiseLen {
			return profileFields{}, apierr.Validation(fmt.Sprintf("Each qualification must be %d characters or fewer.", maxExpertiseLen))
		}
		if _, ok := seen[item]; ok {
			continue
		}
		seen[item] = struct{}{}
		cleaned = append(cleaned, item)
	}
	if len(cleaned) > maxExpertise {
		return profileFields{}, apierr.Validation(fmt.Sprintf("List up to %d qualifications.", maxExpertise))
	}
	return profileFields{first: first, last: last, display: display, email: email, about: about, expertise: cleaned}, nil
}

func cleanWorkLocation(state, city string) (string, string, error) {
	state = strings.ToUpper(strings.TrimSpace(state))
	city = strings.TrimSpace(city)
	if !validUSState(state) {
		return "", "", apierr.Validation("Choose a US state. Checkr needs a work location to run the check.")
	}
	if utf8.RuneCountInString(city) > maxWorkCityLen {
		return "", "", apierr.Validation(fmt.Sprintf("City must be %d characters or fewer.", maxWorkCityLen))
	}
	return state, city, nil
}

func validUSState(code string) bool {
	switch code {
	case "AL", "AK", "AZ", "AR", "CA", "CO", "CT", "DE", "DC", "FL", "GA", "HI", "ID", "IL", "IN",
		"IA", "KS", "KY", "LA", "ME", "MD", "MA", "MI", "MN", "MS", "MO", "MT", "NE", "NV", "NH",
		"NJ", "NM", "NY", "NC", "ND", "OH", "OK", "OR", "PA", "RI", "SC", "SD", "TN", "TX", "UT",
		"VT", "VA", "WA", "WV", "WI", "WY":
		return true
	default:
		return false
	}
}

func sniffImage(b []byte) (string, bool) {
	if len(b) >= 3 && b[0] == 0xFF && b[1] == 0xD8 && b[2] == 0xFF {
		return ".jpg", true
	}
	if len(b) >= 8 && bytes.Equal(b[:8], []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A}) {
		return ".png", true
	}
	if len(b) >= 12 && bytes.Equal(b[:4], []byte("RIFF")) && bytes.Equal(b[8:12], []byte("WEBP")) {
		return ".webp", true
	}
	return "", false
}

func contentType(name string) string {
	switch strings.ToLower(path.Ext(name)) {
	case ".png":
		return "image/png"
	case ".webp":
		return "image/webp"
	default:
		return "image/jpeg"
	}
}

// ReadAvatar limits how much of an upload is kept in memory.
func ReadAvatar(r io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxAvatarBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxAvatarBytes {
		return nil, apierr.Validation("Use a JPEG, PNG, or WebP image under 2 MB.")
	}
	return data, nil
}
