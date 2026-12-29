# Weekly digest: easier to find and measure

**Why:** the digest (epic 31) works, but its only regular links are low on the homepage and in the footer. Most visitors won't create an account, yet many will leave an email. Wanted before the Product Hunt launch on 2027-01-13.

**Goals**
- A one-field signup on the homepage, `/listings`, listing pages, guides and `/sold`, with words that fit the page.
- The valuation report form offers the digest (unticked).
- Admins see signups by the page they came from, how many people the next issue would reach, and the last issue (web and the iPhone admin app).
- The digest's guide is never a help article.

**Non-goals:** a second newsletter, separate buyer and seller lists, popups, adding past valuation leads, changes to the marketplace phone apps.

**Rules**
- Double opt-in stays, for the valuation box too.
- Signed-in people don't see the forms (they have the setting), except the homepage strip, which always shows so the page doesn't flicker, nor does anyone in waitlist mode. Help articles have no form.
- Cloudflare's bot check loads only when someone starts using an inline form.
- The valuation box is a new optional field, `subscribeDigest`. Installed apps still send `consentMarketing` for "occasional tips", which isn't consent to a digest. The website now sends `consentMarketing: false`.
- A digest failure never fails the valuation report.

**Approaches**
1. *Inline forms on the existing digest (chosen):* one list and one email; little to build.
2. *An outside newsletter tool:* better editing, but a second list to keep in step with accounts, unsubscribes and the privacy policy.
3. *Popups:* more signups, but they interrupt people reading a listing.
