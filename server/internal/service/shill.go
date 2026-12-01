package service

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/repos"
)

const shillFlagReason = "possible_shill"

// linkedAccounts lists signup signals shared by two accounts. The comparison
// is the same one referrals use: a company email domain (public mail providers
// are ignored), the signup IP hash, and the signup device hash. Those hashes
// are the values hashSignal stored at signup; this does not hash anything new.
// Blank hashes never match.
//
// A shared signup IP is reported on its own, without the referral 24-hour
// window. Referrals compare a live address with an account that was just
// created. Here both hashes were stored at signup, and a second account is
// often older than a day.
func linkedAccounts(a, b repos.SignupFingerprint) []string {
	var flags []string
	if d1, d2 := emailDomain(a.Email), emailDomain(b.Email); d1 != "" && d1 == d2 && !publicMailDomains[d1] {
		flags = append(flags, "same_email_domain")
	}
	if a.IPHash != "" && a.IPHash == b.IPHash {
		flags = append(flags, "same_ip")
	}
	if a.DeviceHash != "" && a.DeviceHash == b.DeviceHash {
		flags = append(flags, "same_device")
	}
	return flags
}

// notePossibleShill records a staff flag when the actor's account shares a
// signup signal with the seller. The bid or offer is still accepted. v1 flags
// instead of refusing, so a shared office address or company domain does not
// block a real buyer. The seller's own account is refused earlier and never
// reaches here.
//
// The flag is a system listing_flags row (reason possible_shill), so it shows
// on the listing admin page and in the open-flags queue count. The unique
// index keeps one open row per listing; a later match still writes
// bid.possible_shill or offer.possible_shill. Both writes are in the caller's
// transaction.
func notePossibleShill(ctx context.Context, db repos.DBTX, action, kind string, listingID, sellerID, actorID uuid.UUID, extra map[string]any) error {
	seller, err := repos.GetSignupFingerprint(ctx, db, sellerID)
	if err != nil {
		return err
	}
	actor, err := repos.GetSignupFingerprint(ctx, db, actorID)
	if err != nil {
		return err
	}
	flags := linkedAccounts(seller, actor)
	if len(flags) == 0 {
		return nil
	}
	detail := "Possible shill " + kind + " (" + strings.Join(flags, ", ") + "). Allowed so a shared office address or company domain is not a hard block."
	if _, err := repos.InsertListingFlag(ctx, db, listingID, "system", shillFlagReason, detail, nil); err != nil {
		return err
	}
	data := map[string]any{
		"flags":     flags,
		"listingId": listingID,
		"sellerId":  sellerID,
		"actorId":   actorID,
	}
	for k, v := range extra {
		data[k] = v
	}
	return repos.AddAudit(ctx, db, actorID, action, "listing", listingID, data)
}
