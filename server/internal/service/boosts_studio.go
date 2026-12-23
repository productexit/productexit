package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/emailtpl"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/storage"
)

// --- Studio: the seller's Boost card (32.B4). Owner only; others get 404. ---

// sellerBoostID finds the owner's boost in progress on a product.
func sellerBoostID(ctx context.Context, db repos.DBTX, ownerID, productID uuid.UUID) (uuid.UUID, error) {
	owns, err := repos.OwnsProduct(ctx, db, ownerID, productID)
	if err != nil {
		return uuid.Nil, err
	}
	if !owns {
		return uuid.Nil, errProductNotFound
	}
	rows, err := repos.BoostsForProduct(ctx, db, productID)
	if err != nil {
		return uuid.Nil, err
	}
	for _, b := range rows {
		if b.UserID == ownerID && slices.Contains(models.BoostActiveStatuses, b.Status) {
			return b.ID, nil
		}
	}
	return uuid.Nil, apierr.NotFound("This listing has no boost in progress.")
}

// sellerCanEdit is when the seller may change the copy: before approval, or
// while paused for a new creative after the NDA mask changed.
func sellerCanEdit(b repos.BoostRow) bool {
	return b.Status == models.BoostPendingApproval || b.Status == models.BoostChangesRequested || awaitingNewCreative(b)
}

func sellerCanApprove(b repos.BoostRow) bool {
	return b.SellerApprovedAt == nil && b.Creative.ContentHash != "" &&
		(b.Status == models.BoostPendingApproval || awaitingNewCreative(b))
}

func sellerCanCancel(b repos.BoostRow, now time.Time) bool {
	switch b.Status {
	case models.BoostPendingApproval, models.BoostChangesRequested, models.BoostApproved:
		return true
	case models.BoostScheduled, models.BoostPaused:
		return !boostStarted(b, now)
	}
	return false
}

func (s *BoostService) previewURLs(b repos.BoostRow, admin bool) map[string]string {
	out := map[string]string{}
	if b.Creative.ContentHash == "" {
		return out
	}
	for _, f := range models.BoostFormats {
		if admin {
			out[f] = fmt.Sprintf("/api/v1/admin/boosts/%s/creatives/%s.png?v=%d", b.ID, f, b.Creative.Version)
		} else {
			out[f] = fmt.Sprintf("/api/v1/studio/products/%s/boost/creatives/%s.png?v=%d", b.ProductID, f, b.Creative.Version)
		}
	}
	return out
}

// boostView turns a row into the seller's view.
func (s *BoostService) boostView(ctx context.Context, b repos.BoostRow, packageName string, withDetail, admin bool) (models.Boost, error) {
	now := s.now()
	v := models.Boost{
		ID: b.ID, ProductID: b.ProductID, ListingID: b.ListingID, PackageKey: b.PackageKey, PackageName: packageName,
		Status: b.Status, PauseReason: b.PauseReason, PriceCents: b.PriceCents, MediaBudgetCents: b.MediaBudgetCents,
		Currency: b.Currency, DurationDays: b.DurationDays, MinReach: b.MinReach, Creative: b.Creative,
		PreviewURLs: s.previewURLs(b, admin), ReviewNote: b.ReviewNote, SellerApprovedAt: b.SellerApprovedAt,
		StaffApprovedAt: b.StaffApprovedAt, CanEdit: sellerCanEdit(b), CanApprove: sellerCanApprove(b),
		CanCancel: sellerCanCancel(b, now), StartsAt: b.StartsAt, EndsAt: b.EndsAt, PausedSeconds: b.PausedSeconds,
		EndedAt: b.EndedAt, EndReason: b.EndReason, SpendCents: b.SpendCents, Impressions: b.Impressions,
		Reach: b.Reach, Clicks: b.Clicks, LastSyncedAt: b.LastSyncedAt, Daily: []models.BoostDay{},
		RefundCents: b.RefundCents, RefundReason: b.RefundReason, RefundFlaggedAt: b.RefundFlaggedAt,
		RefundIssuedAt: b.RefundIssuedAt, RefundIssuedCents: b.RefundIssuedCents, CreatedAt: b.CreatedAt,
	}
	if v.Creative.Images == nil {
		v.Creative.Images = map[string]string{}
	}
	if (b.Status == models.BoostRunning || b.Status == models.BoostPaused) && b.EndsAt != nil {
		left := max(int(b.EndsAt.Sub(now).Hours()+23)/24, 0)
		v.DaysLeft = &left
	}
	if !withDetail || b.StartsAt == nil {
		return v, nil
	}
	var err error
	if v.Daily, err = repos.BoostDays(ctx, s.pool, b.ID); err != nil {
		return v, err
	}
	end := b.EndedAt
	if end == nil && b.Status != models.BoostRunning && b.Status != models.BoostPaused {
		end = b.EndsAt
	}
	during, err := repos.BoostWindowCounts(ctx, s.pool, b.ListingID, *b.StartsAt, end)
	if err != nil {
		return v, err
	}
	v.During = &during
	return v, nil
}

// Studio is the Boost card: the current boost (or null), the history, the
// packages on sale and whether the listing can be boosted now.
func (s *BoostService) Studio(ctx context.Context, ownerID, productID uuid.UUID) (models.StudioBoost, error) {
	out := models.StudioBoost{History: []models.Boost{}, Packages: []models.BoostPackage{}}
	owns, err := repos.OwnsProduct(ctx, s.pool, ownerID, productID)
	if err != nil {
		return out, err
	}
	if !owns {
		return out, errProductNotFound
	}
	if out.Packages, err = boostPackagesOnSale(ctx, s.pool); err != nil {
		return out, err
	}
	if out.Eligibility, _, err = boostEligibility(ctx, s.pool, productID, true); err != nil {
		return out, err
	}
	if out.Eligibility.Eligible && len(out.Packages) == 0 {
		out.Eligibility = models.BoostEligibility{Reason: models.BoostReasonDisabled, Detail: "no_packages",
			Message: "Boosts aren't on sale at the moment."}
	}
	rows, err := repos.BoostsForProduct(ctx, s.pool, productID)
	if err != nil {
		return out, err
	}
	names := map[string]string{}
	for _, b := range rows {
		if b.UserID != ownerID {
			continue // a former owner's boosts stay theirs
		}
		if _, ok := names[b.PackageKey]; !ok {
			names[b.PackageKey] = boostPackageName(ctx, s.pool, b.PackageKey)
		}
		current := out.Current == nil && slices.Contains(models.BoostActiveStatuses, b.Status)
		v, err := s.boostView(ctx, b, names[b.PackageKey], true, false)
		if err != nil {
			return out, err
		}
		if current {
			out.Current = &v
		} else {
			out.History = append(out.History, v)
		}
	}
	return out, nil
}

// EditCopy saves the seller's headline and primary text. Allowed before
// approval (and while paused for a new creative); it needs staff to review
// again.
func (s *BoostService) EditCopy(ctx context.Context, ownerID, productID uuid.UUID, headline, primaryText string) (models.StudioBoost, error) {
	if err := requireVerifiedEmail(ctx, s.pool, ownerID); err != nil {
		return models.StudioBoost{}, err
	}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		id, err := sellerBoostID(ctx, tx, ownerID, productID)
		if err != nil {
			return err
		}
		hiddenName, err := boostHiddenName(ctx, tx, id)
		if err != nil {
			return err
		}
		_, err = transitionBoost(ctx, tx, id, boostChange{actor: &ownerID, action: "copy_edited",
			decide: func(b repos.BoostRow) string {
				if b.Status == models.BoostChangesRequested {
					return models.BoostPendingApproval
				}
				return ""
			},
			apply: func(b *repos.BoostRow) error {
				if !sellerCanEdit(*b) {
					return apierr.Conflict("The ad text can't be changed once the ad is approved.")
				}
				return editBoostCopy(b, headline, primaryText, "seller", hiddenName)
			}})
		return err
	})
	if err != nil {
		return models.StudioBoost{}, err
	}
	return s.Studio(ctx, ownerID, productID)
}

// boostHiddenName is the product's real name while the boost's creative
// hides it (the NDA hides the identity), else "".
func boostHiddenName(ctx context.Context, db repos.DBTX, id uuid.UUID) (string, error) {
	b, err := repos.GetBoost(ctx, db, id)
	if err != nil {
		return "", err
	}
	if slices.Contains(b.Creative.Shown, models.NDASectionIdentity) {
		return "", nil
	}
	l, err := repos.ListingBoostState(ctx, db, b.ListingID)
	return l.Name, err
}

// editBoostCopy validates and stores new copy. A seller's edit resets the
// staff approval; a staff edit resets the seller's. A seller's edit may not
// claim revenue the listing can't (rule 3) or name a product the NDA hides
// (rule 1); staff's may, and the admin page flags it (adCopyWarnings). Any
// change makes a new creative version, so an approval names what it approves.
func editBoostCopy(b *repos.BoostRow, headline, primaryText, by, hiddenName string) error {
	rules := func(generated string) adTextRules {
		if by != "seller" {
			return adTextRules{generated: generated, revenueAllowed: true}
		}
		return adTextRules{generated: generated, priceText: b.Creative.Inputs.PriceText,
			revenueAllowed: b.Creative.Inputs.VerifiedRevenue, hiddenName: hiddenName}
	}
	h, err := checkAdTextWith("The headline", headline, models.BoostHeadlineMax, rules(b.Creative.Generated.Headline))
	if err != nil {
		return err
	}
	p, err := checkAdTextWith("The primary text", primaryText, models.BoostPrimaryTextMax, rules(b.Creative.Generated.PrimaryText))
	if err != nil {
		return err
	}
	if h == b.Creative.Copy.Headline && p == b.Creative.Copy.PrimaryText {
		return nil
	}
	b.Creative.Copy.Headline, b.Creative.Copy.PrimaryText, b.Creative.EditedBy = h, p, by
	b.Creative.Version++
	if by == "seller" {
		b.StaffApprovedAt, b.StaffApprovedBy = nil, nil
	} else {
		b.SellerApprovedAt = nil
	}
	return nil
}

// Approve records the seller's approval of the creative version they saw.
// With staff's too, the boost is approved (or, paused for a new creative,
// resumes when the listing is public).
func (s *BoostService) Approve(ctx context.Context, ownerID, productID uuid.UUID, creativeVersion int) (models.StudioBoost, error) {
	if err := requireVerifiedEmail(ctx, s.pool, ownerID); err != nil {
		return models.StudioBoost{}, err
	}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		id, err := sellerBoostID(ctx, tx, ownerID, productID)
		if err != nil {
			return err
		}
		return s.approve(ctx, tx, id, &ownerID, "seller", creativeVersion)
	})
	if err != nil {
		return models.StudioBoost{}, err
	}
	return s.Studio(ctx, ownerID, productID)
}

// errBoostCreativeChanged is the answer to an approval of a version that is
// no longer the current one.
var errBoostCreativeChanged = apierr.Conflict("The ad changed since you opened it. Review the current version and approve it again.")

// approve sets one side's approval of creative version; whichever side is
// second moves the boost on. The listing is locked FOR SHARE first (then the
// boost, the hooks' order), so a boost never resumes while the listing goes
// under offer.
func (s *BoostService) approve(ctx context.Context, tx pgx.Tx, id uuid.UUID, actor *uuid.UUID, side string, version int) error {
	now := s.now()
	listingID, err := repos.BoostListingID(ctx, tx, id)
	if errors.Is(err, repos.ErrNotFound) {
		return errBoostNotFound
	}
	if err != nil {
		return err
	}
	listing, err := repos.LockListingForBoost(ctx, tx, listingID)
	if err != nil {
		return err
	}
	cur, err := repos.LockBoost(ctx, tx, id)
	if err != nil {
		return err
	}
	newCreative := awaitingNewCreative(cur)
	if cur.Status != models.BoostPendingApproval && !newCreative {
		return apierr.Conflict("There is nothing to approve on this boost right now.")
	}
	if cur.Creative.ContentHash == "" {
		return apierr.Conflict("This boost has no ad to approve.")
	}
	if version != cur.Creative.Version {
		return errBoostCreativeChanged
	}
	if side == "seller" && cur.SellerApprovedAt != nil || side == "staff" && cur.StaffApprovedAt != nil {
		return apierr.Conflict("You have already approved this ad.")
	}
	boostable := listingBoostable(listing).Eligible
	// A boost paused for the new ad resumes on approval; one a staff pause
	// (or the ad platform) holds waits for staff's Resume.
	maskPause := newCreative && cur.PauseReason == models.BoostPauseMaskChanged
	bothApproved := false
	b, err := transitionBoost(ctx, tx, id, boostChange{actor: actor, action: side + "_approved",
		data: map[string]any{"creativeVersion": version},
		decide: func(b repos.BoostRow) string {
			other := b.StaffApprovedAt
			if side == "staff" {
				other = b.SellerApprovedAt
			}
			if other == nil {
				return ""
			}
			bothApproved = true
			if !newCreative {
				return models.BoostApproved
			}
			if maskPause && boostable {
				return resumeBoost(&b, now)
			}
			return ""
		},
		apply: func(b *repos.BoostRow) error {
			if side == "seller" {
				b.SellerApprovedAt = &now
			} else {
				b.StaffApprovedAt, b.StaffApprovedBy = &now, actor
			}
			if bothApproved && maskPause {
				if boostable {
					resumeBoost(b, now)
				} else if listing.Status == models.ListingUnderOffer {
					// Resumes when the listing is back. The wait for that starts now
					// (endStaleUnderOffer), and the pause so far is added to the end.
					resumeBoost(b, now)
					pauseBoost(b, models.BoostPauseUnderOffer, now)
				}
			}
			return nil
		}})
	if err != nil {
		return err
	}
	if side == "staff" {
		if err := repos.CloseBoostTasks(ctx, tx, b.ID, []string{models.TaskBoostReview}, "new ad approved by staff"); err != nil {
			return err
		}
	}
	if bothApproved && newCreative && (b.Status == models.BoostRunning || b.Status == models.BoostScheduled) {
		if err := repos.CloseBoostTasks(ctx, tx, b.ID, []string{models.TaskBoostPause}, "superseded: new ad approved"); err != nil {
			return err
		}
		// A Marketing API boost gets the new creative from the syncer.
		if b.Fulfilment != models.BoostMetaAPI {
			if err := repos.InsertBoostTask(ctx, tx, models.TaskBoostResume, b.ID, b.ListingID,
				"Replace the ad in "+boostCampaignName(b.ID)+" with the newly approved creative, then resume it."); err != nil {
				return err
			}
		}
		return boostResumedFollowUpEmail(ctx, tx, b)
	}
	return nil
}

func boostResumedFollowUpEmail(ctx context.Context, tx pgx.Tx, b repos.BoostRow) error {
	ends := ""
	if b.EndsAt != nil {
		ends = b.EndsAt.UTC().Format("January 2, 2006")
	}
	return notifyBoost(ctx, tx, b, emailtpl.BoostResumed, fmt.Sprintf("%d", time.Now().UnixNano()),
		"Your boost is running again", "It now ends "+ends+".", map[string]string{"Ends": ends})
}

// Cancel ends a boost before it runs, flagging a full refund.
func (s *BoostService) Cancel(ctx context.Context, ownerID, productID uuid.UUID) (models.StudioBoost, error) {
	now := s.now()
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		id, err := sellerBoostID(ctx, tx, ownerID, productID)
		if err != nil {
			return err
		}
		hadCampaign := false
		b, err := transitionBoost(ctx, tx, id, boostChange{actor: &ownerID, to: models.BoostCancelled, reason: boostCauseSellerCancelled,
			apply: func(b *repos.BoostRow) error {
				if !sellerCanCancel(*b, now) {
					return apierr.Conflict("A boost can only be cancelled before it starts running.")
				}
				hadCampaign = b.Status == models.BoostScheduled || b.Status == models.BoostPaused
				// Full refund, or unspent media until Meta's final figures
				// show the ad spent nothing (sendResults recomputes it).
				endBoost(b, boostCauseSellerCancelled, now)
				return nil
			}})
		if err != nil {
			return err
		}
		return boostEndedFollowUp(ctx, tx, b, hadCampaign)
	})
	if err != nil {
		return models.StudioBoost{}, err
	}
	return s.Studio(ctx, ownerID, productID)
}

// --- Creative images ---

// Preview returns one format of the owner's current (or latest) boost ad.
func (s *BoostService) Preview(ctx context.Context, ownerID, productID uuid.UUID, format string) ([]byte, error) {
	owns, err := repos.OwnsProduct(ctx, s.pool, ownerID, productID)
	if err != nil {
		return nil, err
	}
	if !owns {
		return nil, errProductNotFound
	}
	rows, err := repos.BoostsForProduct(ctx, s.pool, productID)
	if err != nil {
		return nil, err
	}
	for _, b := range rows {
		if b.UserID == ownerID && b.Creative.ContentHash != "" {
			return s.creativeImage(ctx, b, format)
		}
	}
	return nil, apierr.NotFound("Image not found.")
}

// AdminPreview returns one format of any boost's ad. The route requires staff.
func (s *BoostService) AdminPreview(ctx context.Context, id uuid.UUID, format string) ([]byte, error) {
	b, err := repos.GetBoost(ctx, s.pool, id)
	if errors.Is(err, repos.ErrNotFound) {
		return nil, errBoostNotFound
	}
	if err != nil {
		return nil, err
	}
	if b.Creative.ContentHash == "" {
		return nil, apierr.NotFound("Image not found.")
	}
	return s.creativeImage(ctx, b, format)
}

// creativeImage reads a stored creative, drawing (and storing) it first when
// missing. The images depend only on the snapshot's inputs (and the logo,
// shown only when the snapshot showed the identity).
func (s *BoostService) creativeImage(ctx context.Context, b repos.BoostRow, format string) ([]byte, error) {
	format = strings.TrimSuffix(format, ".png")
	if _, _, ok := adSize(format); !ok {
		return nil, apierr.NotFound("Image not found.")
	}
	if key := b.Creative.Images[format]; key != "" && s.images != nil {
		if png, err := s.images.GetAd(ctx, key); err == nil {
			return png, nil
		}
	}
	images, err := s.drawCreative(ctx, b)
	if err != nil {
		return nil, err
	}
	return images[format], nil
}

// drawCreative renders every format of a boost's creative, stores them
// content-addressed under ads/<boost id>/ and records the keys.
func (s *BoostService) drawCreative(ctx context.Context, b repos.BoostRow) (map[string][]byte, error) {
	// The logo is the copy taken with the snapshot, never the live one: a
	// logo changed after approval must not reach the approved ad.
	var logo image.Image
	if b.Creative.Inputs.ShowLogo && b.Creative.LogoKey != "" && s.images != nil {
		if raw, err := s.images.GetAd(ctx, b.Creative.LogoKey); err == nil {
			if img, _, err := image.Decode(bytes.NewReader(raw)); err == nil {
				logo = img
			}
		}
	}
	out := map[string][]byte{}
	keys := map[string]string{}
	for _, f := range models.BoostFormats {
		png, err := renderAdCreative(b.Creative.Inputs, logo, f)
		if err != nil {
			return nil, err
		}
		out[f] = png
		sum := sha256.Sum256(png)
		key, err := storage.AdKey(b.ID.String(), f+"-"+hex.EncodeToString(sum[:])[:16]+".png")
		if err != nil {
			return nil, err
		}
		if s.images != nil {
			if err := s.images.PutAd(ctx, key, png); err != nil {
				s.logger.WarnContext(ctx, "could not store a boost creative", "boost", b.ID, "err", err)
				continue
			}
			keys[f] = key
		}
	}
	if len(keys) == len(models.BoostFormats) {
		if err := repos.SetBoostImages(ctx, s.pool, b.ID, b.Creative.Version, keys); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// snapshotLogo copies the product's logo as it is now under the boost's
// ads/<boost id>/ folder and returns its key: "" when the creative shows no
// logo or there is none to copy (the ad then draws a monogram).
func (s *BoostService) snapshotLogo(ctx context.Context, boostID, productID uuid.UUID, show bool) string {
	if !show || s.images == nil {
		return ""
	}
	img := loadLogoImage(ctx, s.images, productID)
	if img == nil {
		return ""
	}
	png, err := encodePNG(img)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(png)
	key, err := storage.AdKey(boostID.String(), "logo-"+hex.EncodeToString(sum[:])[:16]+".png")
	if err != nil {
		return ""
	}
	if err := s.images.PutAd(ctx, key, png); err != nil {
		s.logger.WarnContext(ctx, "could not copy a boost's logo", "boost", boostID, "err", err)
		return ""
	}
	return key
}
