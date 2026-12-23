package service

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/filetype"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

const (
	// MaxChannelReviewFiles is how many exports one revenue review takes, each
	// up to MaxAttachmentBytes.
	MaxChannelReviewFiles = 5
	// maxChannelCount bounds subscribers and monthly views.
	maxChannelCount = maxTractionValue
	// channelReviewMonths is the longest period one review covers.
	channelReviewMonths = 24
)

var (
	errNotAChannel = apierr.Conflict("This product isn't a social channel.")

	youtubeChannelID = regexp.MustCompile(`^UC[A-Za-z0-9_-]{22}$`)
	// Handles can use letters of any alphabet.
	youtubeHandle = regexp.MustCompile(`^@[\p{L}\p{M}\p{N}._·-]{3,30}$`)
	youtubeName   = regexp.MustCompile(`^[\p{L}\p{M}\p{N}._-]{1,100}$`)
)

// requireNotChannel refuses the software-only parts of Studio for a social
// channel, so one can never hold verified revenue, traffic or a domain. The
// caller has already checked who owns the product.
func requireNotChannel(ctx context.Context, db repos.DBTX, productID uuid.UUID) error {
	kind, err := repos.ProductAssetType(ctx, db, productID)
	if err != nil {
		return err
	}
	if kind == models.AssetSocialChannel {
		return apierr.Conflict("This isn't available for a social channel. Use the channel details instead.")
	}
	return nil
}

// requireChannel is the opposite: the product must be a social channel.
func requireChannel(ctx context.Context, db repos.DBTX, productID uuid.UUID) error {
	kind, err := repos.ProductAssetType(ctx, db, productID)
	if err != nil {
		return err
	}
	if kind != models.AssetSocialChannel {
		return errNotAChannel
	}
	return nil
}

// youtubeChannelURL normalises a YouTube channel address to
// https://www.youtube.com/<path>. The query, fragment and subpages (such as
// /videos) are dropped. ok is false for anything that isn't a channel.
func youtubeChannelURL(raw string) (address string, ok bool) {
	raw = strings.TrimSpace(raw)
	if len(raw) > 2000 {
		return "", false
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || u.Port() != "" {
		return "", false
	}
	switch strings.ToLower(u.Host) {
	case "youtube.com", "www.youtube.com", "m.youtube.com":
	default:
		return "", false
	}
	if strings.Contains(strings.ToLower(raw), "%2f") {
		return "", false // an encoded slash is never part of a channel's name
	}
	parts := strings.Split(strings.TrimPrefix(u.Path, "/"), "/")
	path := parts[0]
	if !youtubeHandle.MatchString(path) {
		if len(parts) < 2 {
			return "", false
		}
		switch kind := parts[0]; kind {
		case "channel":
			ok = youtubeChannelID.MatchString(parts[1])
		case "c", "user":
			ok = youtubeName.MatchString(parts[1]) && strings.Trim(parts[1], ".") != ""
		}
		if !ok {
			return "", false
		}
		path += "/" + parts[1]
	}
	return "https://www.youtube.com/" + path, true
}

// ChannelInput is a social channel's details as the seller sends them. Pointers
// tell a missing answer from a zero or a no.
type ChannelInput struct {
	Platform            string `json:"platform"`
	ChannelURL          string `json:"channelUrl"`
	Niche               string `json:"niche"`
	Subscribers         *int64 `json:"subscribers"`
	MonthlyViews        *int64 `json:"monthlyViews"`
	Monetized           *bool  `json:"monetized"`
	BrandAccount        *bool  `json:"brandAccount"`
	ActiveStrikes       *int   `json:"activeStrikes"`
	ContentNotes        string `json:"contentNotes"`
	MonthlyRevenueCents *int64 `json:"monthlyRevenueCents"`
	MonthlyProfitCents  *int64 `json:"monthlyProfitCents"` // nil: not stated
}

// details validates and normalises the input.
func (in ChannelInput) details() (models.ChannelDetails, error) {
	var d models.ChannelDetails
	if in.Platform != models.ChannelYouTube {
		return d, apierr.Validation("Only YouTube channels can be listed for now.")
	}
	address, ok := youtubeChannelURL(in.ChannelURL)
	if !ok {
		return d, apierr.Validation("Enter the channel's YouTube link, like https://www.youtube.com/@yourchannel.")
	}
	niche, notes := strings.Join(strings.Fields(in.Niche), " "), strings.TrimSpace(in.ContentNotes)
	if err := checkLen("Niche", niche, 1, 80); err != nil {
		return d, err
	}
	if err := checkLen("Content notes", notes, 0, 1000); err != nil {
		return d, err
	}
	for _, c := range []struct {
		label string
		v     *int64
		max   int64
	}{{"Subscribers", in.Subscribers, maxChannelCount}, {"Monthly views", in.MonthlyViews, maxChannelCount},
		{"Monthly revenue", in.MonthlyRevenueCents, MaxPriceCents}} {
		if c.v == nil {
			return d, apierr.Validation(c.label + " is required. Use 0 if there is none.")
		}
		if *c.v < 0 || *c.v > c.max {
			return d, apierr.Validation(c.label + " is out of range.")
		}
	}
	if in.Monetized == nil {
		return d, apierr.Validation("Say whether the channel is in the YouTube Partner Program.")
	}
	if in.BrandAccount == nil {
		return d, apierr.Validation("Say whether the channel is on a Brand Account.")
	}
	if in.ActiveStrikes == nil || *in.ActiveStrikes < 0 || *in.ActiveStrikes > 3 {
		return d, apierr.Validation("Active strikes must be 0 to 3.")
	}
	if p := in.MonthlyProfitCents; p != nil && (*p < -MaxPriceCents || *p > *in.MonthlyRevenueCents) {
		return d, apierr.Validation("Monthly profit can't be more than monthly revenue.")
	}
	return models.ChannelDetails{
		Platform: in.Platform, ChannelURL: address, Niche: niche, Subscribers: *in.Subscribers, MonthlyViews: *in.MonthlyViews,
		Monetized: *in.Monetized, BrandAccount: *in.BrandAccount, ActiveStrikes: *in.ActiveStrikes, ContentNotes: notes,
		MonthlyRevenueCents: *in.MonthlyRevenueCents, MonthlyProfitCents: in.MonthlyProfitCents,
	}, nil
}

// SaveChannel saves a social channel's details. On a draft they set the
// product's stage, and changing the link or revenue ends the staff review of
// the old figures. While listed or in review, what buyers and staff rely on
// (link, revenue, monetization, Brand Account) is locked.
func (s *StudioService) SaveChannel(ctx context.Context, ownerID, productID uuid.UUID, in ChannelInput) (models.StudioProduct, error) {
	next, err := in.details()
	if err != nil {
		return models.StudioProduct{}, err
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		live, err := lockOwnedContent(ctx, tx, ownerID, productID)
		if err != nil {
			return err
		}
		if err := requireChannel(ctx, tx, productID); err != nil {
			return err
		}
		stored, err := repos.GetChannelDetails(ctx, tx, productID)
		if err != nil && !errors.Is(err, repos.ErrNotFound) {
			return err
		}
		if err := requireCleanText(changedText(stored.Niche, &next.Niche), changedText(stored.ContentNotes, &next.ContentNotes)); err != nil {
			return err
		}
		reviewed := next.ChannelURL != stored.ChannelURL || next.MonthlyRevenueCents != stored.MonthlyRevenueCents
		if live {
			if reviewed || next.Monetized != stored.Monetized || next.BrandAccount != stored.BrandAccount {
				return apierr.Conflict("The channel link, monthly revenue, monetization and Brand Account answers can't change while the channel is listed or in review.")
			}
			return repos.SaveChannelDetails(ctx, tx, productID, next)
		}
		if err := repos.SaveChannelDetails(ctx, tx, productID, next); err != nil {
			return err
		}
		if reviewed {
			if err := repos.SupersedeChannelReviews(ctx, tx, productID); err != nil {
				return err
			}
		}
		stage := models.StagePreRevenue
		if next.MonthlyRevenueCents > 0 {
			stage = models.StagePostRevenue
		}
		return repos.UpdateProduct(ctx, tx, productID, repos.ProductPatch{Stage: &stage})
	})
	if err != nil {
		return models.StudioProduct{}, err
	}
	return s.Product(ctx, ownerID, productID)
}

// ChannelReviewInput is a request for staff to review a channel's revenue.
type ChannelReviewInput struct {
	PeriodFrom string // YYYY-MM-DD
	PeriodTo   string
	Files      []UploadedFile
}

// checkReviewPeriod parses the dates an export covers.
func checkReviewPeriod(from, to string, now time.Time) (time.Time, time.Time, error) {
	start, err1 := time.Parse(time.DateOnly, strings.TrimSpace(from))
	end, err2 := time.Parse(time.DateOnly, strings.TrimSpace(to))
	switch {
	case err1 != nil || err2 != nil:
		return start, end, apierr.Validation("Enter the first and last day the exports cover (YYYY-MM-DD).")
	case start.After(end):
		return start, end, apierr.Validation("The first day must be on or before the last day.")
	case end.After(now.UTC().Add(14 * time.Hour)): // today, wherever the seller is
		return start, end, apierr.Validation("The exports can't cover days in the future.")
	case !end.Before(start.AddDate(0, channelReviewMonths, 0)):
		return start, end, apierr.Validation(fmt.Sprintf("The exports can cover at most %d months.", channelReviewMonths))
	}
	return start, end, nil
}

// checkReviewFiles validates the exports. Types come from the bytes.
func checkReviewFiles(files []UploadedFile) ([]repos.NewAttachment, error) {
	if len(files) == 0 || len(files) > MaxChannelReviewFiles {
		return nil, apierr.Validation(fmt.Sprintf("Upload 1 to %d files.", MaxChannelReviewFiles))
	}
	out := make([]repos.NewAttachment, 0, len(files))
	for _, f := range files {
		name := cleanFilename(strings.Map(func(r rune) rune {
			if unicode.Is(unicode.Cf, r) { // direction marks can disguise a name
				return -1
			}
			return r
		}, f.Filename))
		if len(f.Data) == 0 {
			return nil, apierr.Validation("\"" + name + "\" is empty.")
		}
		if len(f.Data) > MaxAttachmentBytes {
			return nil, apierr.Validation("\"" + name + "\" is larger than 10 MB.")
		}
		kind, ok := filetype.Sniff(f.Data)
		if ok {
			switch kind {
			case filetype.PDF, filetype.CSV, filetype.TXT, filetype.PNG, filetype.JPEG, filetype.WEBP:
			default:
				ok = false
			}
		}
		if !ok {
			return nil, apierr.Validation("\"" + name + "\" can't be used. Upload a PDF, CSV (UTF-8), PNG, JPEG or WebP.")
		}
		out = append(out, repos.NewAttachment{Filename: name, ContentType: kind, Data: f.Data})
	}
	return out, nil
}

// SendChannelReview asks staff to check the channel's saved revenue against the
// seller's exports. It works on a draft or a live listing, where a new approval
// refreshes the date buyers see.
func (s *StudioService) SendChannelReview(ctx context.Context, ownerID, productID uuid.UUID, in ChannelReviewInput) (models.StudioProduct, error) {
	if err := requireVerifiedEmail(ctx, s.pool, ownerID); err != nil {
		return models.StudioProduct{}, err
	}
	from, to, err := checkReviewPeriod(in.PeriodFrom, in.PeriodTo, time.Now())
	if err != nil {
		return models.StudioProduct{}, err
	}
	files, err := checkReviewFiles(in.Files)
	if err != nil {
		return models.StudioProduct{}, err
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := lockOwnedContent(ctx, tx, ownerID, productID); err != nil {
			return err
		}
		if err := requireChannel(ctx, tx, productID); err != nil {
			return err
		}
		details, err := repos.GetChannelDetails(ctx, tx, productID)
		if errors.Is(err, repos.ErrNotFound) || (err == nil && details.MonthlyRevenueCents == 0) {
			return apierr.Conflict("Save the channel's details with its monthly revenue first.")
		}
		if err != nil {
			return err
		}
		id, err := repos.CreateChannelReview(ctx, tx, repos.NewChannelReview{
			ProductID: productID, Details: details, PeriodFrom: from, PeriodTo: to, Files: files,
		})
		if errors.Is(err, repos.ErrConflict) {
			return apierr.Conflict("A revenue review is already waiting. Withdraw it to send new files.")
		}
		if err != nil {
			return err
		}
		return repos.AddAudit(ctx, tx, ownerID, "channel_review.submitted", "channel_revenue_review", id,
			map[string]any{"productId": productID, "monthlyRevenueCents": details.MonthlyRevenueCents, "files": len(files)})
	})
	if err != nil {
		return models.StudioProduct{}, err
	}
	return s.Product(ctx, ownerID, productID)
}

// WithdrawChannelReview takes the pending revenue review back. It changes
// nothing buyers see, so it doesn't need an editable listing.
func (s *StudioService) WithdrawChannelReview(ctx context.Context, ownerID, productID uuid.UUID) (models.StudioProduct, error) {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		owner, _, err := repos.LockProductOwner(ctx, tx, productID)
		if errors.Is(err, repos.ErrNotFound) || (err == nil && owner != ownerID) {
			return errProductNotFound
		}
		if err != nil {
			return err
		}
		if err := requireChannel(ctx, tx, productID); err != nil {
			return err
		}
		found, err := repos.WithdrawChannelReview(ctx, tx, productID)
		if err != nil {
			return err
		}
		if !found {
			return apierr.Conflict("No revenue review is waiting.")
		}
		return repos.AddAudit(ctx, tx, ownerID, "channel_review.withdrawn", "product", productID, nil)
	})
	if err != nil {
		return models.StudioProduct{}, err
	}
	return s.Product(ctx, ownerID, productID)
}

// attachChannel loads a social channel's details and the latest revenue review
// userID sent. After a sale neither side's Studio shows the seller's review: the
// buyer didn't send it, and the archive is a copy of the listing.
func attachChannel(ctx context.Context, db repos.DBTX, userID, productID uuid.UUID, archive bool, p *models.StudioProduct) error {
	details, err := repos.GetChannelDetails(ctx, db, productID)
	if errors.Is(err, repos.ErrNotFound) {
		return nil // nothing saved, so nothing to review
	}
	if err != nil {
		return err
	}
	p.Channel = &details
	if archive {
		return nil
	}
	review, err := repos.LatestChannelReview(ctx, db, productID, userID)
	if errors.Is(err, repos.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	p.ChannelReview = &review
	return nil
}
