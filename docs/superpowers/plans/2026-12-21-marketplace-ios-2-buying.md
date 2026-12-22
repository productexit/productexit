# Marketplace iPhone App, Stage 2: Buying, Before a Deal — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A buyer can do in the app everything the website lets them do before a deal opens: find, read, watch, ask, sign NDAs, offer, counter, bid and be told, including by push notification.

**Architecture:** Server work is limited to push (new) and one contract fix. Every app feature is a `MarketplaceCore` model over the existing API, tested on the Mac with the fake server from stage 1, with thin SwiftUI views on top. Screens that later stages own (deal room, Studio, purchases) are reached by link and say where to go.

**Tech Stack:** Go, Postgres, APNs (HTTP/2, token auth); Swift 6, SwiftUI, PDFKit, QuickLook, PhotosUI, UserNotifications; iOS 18.

**Spec:** `docs/superpowers/specs/2026-12-19-marketplace-ios-parity-design.md` (stage 2 and the Apple rules table). Stage 1's plan, `2026-12-19-marketplace-ios-1-foundations.md`, shows the patterns to follow.

## Global Constraints

- Work in `/Users/willdech/Documents/productexit-marketplace-ios`, branch `feat/marketplace-ios`. Don't touch `clients/admin-ios` or `clients/mobile/android`; keep `ProductExitKit`'s public signatures working for the admin app.
- No third-party Swift packages. iOS 18, Swift 6. No simulator. Logic in `MarketplaceCore` (or the kit) with tests; views hold no rules.
- The server decides: the app never hides, masks or infers what the server enforces (NDA sections, early access, reserve prices, requirements, Pro limits).
- Money is integer cents plus a currency. `displayPriceCents` is approximate and is always labelled "≈", next to the exact price in the listing's own currency.
- Decode only the fields a screen uses; unknown enum values decode to `.unknown`. Send only documented fields.
- Never log tokens, passwords, codes, message bodies, file contents or request bodies.
- 44 pt targets, Dynamic Type to the largest accessibility size, VoiceOver labels and hints, VoiceOver focus moved to the result when a control disappears.
- Every list: loading, empty (saying how to fill it), error with retry, pull to refresh. Every form: errors on their field, unsaved changes asked about before they're lost.
- Error codes are shown with the server's message, plus one action where one exists: `EMAIL_NOT_VERIFIED` and `TERMS_REACCEPTANCE_REQUIRED` are already handled app-wide (stage 1); `BUYER_REQUIREMENTS_NOT_MET` and `IDENTITY_REQUIRED` open what's missing (Task 7); `MEMBERSHIP_REQUIRED` says "This needs a Pro membership." with no price, link or button until stage 5 (guideline 3.1.1); `USER_BLOCKED`, `SANCTIONS_CHECK_FAILED`, `CURRENCY_MISMATCH`, `BID_TOO_LOW`, `OBJECTIONABLE_CONTENT` show the message on the field or form.
- Polling only while the screen is on screen and the app is active: auction 15 s, open thread 10 s, inbox 20 s, badges 30 s and on returning to the foreground.
- A path the app doesn't own yet (`/deals/*`, `/studio/*`, `/pricing`, `/account/billing`, `/account/team`, `/account/referrals`) opens `ComingNotice`: one sentence saying where it is on the website, with "Open the website" in Safari (not an in-app browser, since the website session is separate).
- Commands are in stage 1's plan and `clients/mobile/ios/README.md`. Server DB tests: `.superpowers/sdd/<plan>/testdb.sh`. A real API: `devapi.sh` with `DEVAPI_PORT=18081 DEVAPI_DB=pe_dev2` (18080 and `pe_dev` hold the owner's phone test: never touch them).
- Migration 097 is the next number. Every endpoint change updates `server/api/openapi.yaml`, then `npm run openapi:types`. New rules for contributors go in `AGENTS.md`.

## Review Focus

1. A listing whose NDA, early access or status changes while it is open on the phone (approved, under offer, sold, auction ended): the screen updates on its next load and never shows an action the server will now refuse as if it would work (Tasks 2, 4, 5, 6).
2. A buyer who taps Offer or Bid twice, or retries after a lost answer: no second offer or bid, and the app re-reads the listing before saying what happened (Tasks 5, 6).
3. Push for someone who signed out, deleted the account, or switched account on the same phone: nothing about the old account reaches the device (Tasks 1, 10).
4. A message composed offline, or with an attachment over 10 MB or of a refused type: the text and files stay, and the reason is on the composer (Task 9).
5. A notification link the app doesn't recognise, or whose listing is gone: it opens something sensible, never a blank screen (Task 10).

---

### Task 1: Push notifications on the server

**Files:** Create `server/migrations/097_push_devices.sql`, `server/internal/apns/{apns.go,apns_test.go}` (with a fake APNs server), `server/internal/service/push.go`, `server/internal/repos/push.go`, `server/internal/httpserver/push.go`. Modify `server/internal/integrations` (Defs and checks), `server/internal/app/app.go` (start the loop), `server/internal/service/account.go` (deletion and anonymising remove devices), `server/internal/service/auth.go` (logout, password reset, suspension remove the session's or all devices), `server/api/openapi.yaml`, `AGENTS.md`. Test `service/push_test.go`, `httpserver/push_test.go`.

**Produces:**
- Table `push_devices(id uuid pk, user_id fk users ON DELETE CASCADE, token text unique, environment text check in ('sandbox','production'), created_at, last_used_at, disabled_at)`; column `notifications.pushed_at timestamptz`, set to `now()` for every existing row in the migration, so nothing old is pushed.
- `PUT /api/v1/me/push-devices {token, environment}` → 204 (moves a token to the caller if another account had it); `DELETE /api/v1/me/push-devices/{token}` → 204 (only the caller's own; unknown is 204).
- Integration settings `APNS_KEY_ID`, `APNS_TEAM_ID`, `APNS_PRIVATE_KEY` (the .p8, PEM or base64), `APNS_TOPIC` (default `com.productexit.app`). Unset means no push and no error.
- `PushService.RunSender` (loop `push_sender`, every 15 s, leader-gated, `metrics.NewLoop`), `apns.Client.Send(ctx, device, Payload) error` returning `apns.ErrGone` for 410 and `BadDeviceToken`.

- [ ] **Step 1: Write failing tests:** registering twice keeps one row; a token registered by another account moves; DELETE of someone else's token changes nothing; a new notification is pushed once to each live device of its user (title and badge only, see Step 3), and `pushed_at` is set even with no devices; a notification whose email category the person turned off isn't pushed; `marketing` and `reports` kinds are never pushed; a 410 disables the device and the next notification skips it; with no credentials the loop sets nothing and errors nothing; notifications older than 1 hour are marked without sending; logout removes the device the app names, password reset, suspension and deletion remove all of the user's devices; the APNs request carries `apns-topic`, `apns-push-type: alert`, a JWT signed ES256 that is reused for 50 minutes, and the sandbox or production host by device.
- [ ] **Step 2:** Run. Expected: fail.
- [ ] **Step 3: Implement.** Claim rows with `pushed_at IS NULL` `FOR UPDATE SKIP LOCKED`, 100 per tick, mark them, then send with no transaction open. **Payload:** `aps.alert.title` is a fixed, short text per kind with no names, amounts or message text (guideline 4.5.4): a table in `push.go`, e.g. `new_message` "New message", `offer_countered` "Your offer has a reply", `outbid` "You've been outbid", `nda_approved` "Your NDA was approved"; kinds without an entry use "Product Exit has an update". `aps.badge` is the unread count, `aps.sound` default, plus `link` (the notification's path) and `id`. Category comes from the email template's `Category` for the kind (watchlist kinds map to `watchlist`) and is checked with `repos.UserWantsEmail`. Wrap each device send in `safego.Call` and count failures with `metrics.Fail`.
- [ ] **Step 4:** Server suite with a database, golangci-lint, `openapi:types` and web typecheck pass.
- [ ] **Step 5:** AGENTS.md note: what is pushed, that push text never carries content, the APNs settings, and that any new path that ends a session or account must remove devices. Commit "Send push notifications to the iPhone app".

### Task 2: The listing page, read only

**Files:** Create `MarketplaceCore/Sources/MarketplaceCore/Listing/{ListingDetail.swift,ListingDetailAPI.swift,ListingSections.swift}`, `ProductExit/Features/Listing/{ListingPage.swift,Gallery.swift,MetricsSection.swift,MRRChart.swift,AboutSection.swift,SellerCard.swift,ReportListingSheet.swift}`. Replace `Features/Browse/ListingDetailView.swift`. Test `MarketplaceCoreTests/Listing/*`.

**Produces:** `ListingDetail` (the API's `ListingDetail`, only what screens use, including `viewer`, `nda`, `buyerRequirements`, `auction`, `status`, `path`); `ListingDetailAPI.load(idOrPath:currency:counted:) -> ListingDetail` (`counted: false` sends `view=0`); `ListingSections(detail).sections: [Section]` deciding order and visibility; `ListingRoute(idOrPath)` for navigation.

- [ ] **Step 1: Write failing tests** with fixtures captured from the dev API: every section of the web page is produced when present and absent when the server masked it; an NDA-hidden name shows "A software business in {category}"; `MEMBERSHIP_REQUIRED` on the metrics CSV and 404 for early access give their messages; only the first load counts as a view; a refresh after an action uses `view=0`; the report sheet sends `reason` from misleading, scam, prohibited, ip, other and `detail` ≤ 2000, and 409 says "You've already reported this listing."
- [ ] **Step 2:** Run. Expected: fail.
- [ ] **Step 3: Implement** the page in the web's section order (`clients/web/src/pages/listing-page.tsx`): header with logo, badges and Watch (Task 8 provides the watch model; show the heart only once it exists), gallery (images full screen with zoom; video opens YouTube, Vimeo or Loom in Safari), metrics with verified or self-reported tags, SaaS metrics, traffic, MRR chart with Swift Charts (12 months, or all for Pro) and its caveats, about and sale reason, links, inclusions, tech and code card, escrow and handover terms, verification card, seller card (opens the public profile, Task 11), share via the system share sheet with the listing's public path, Report in the "More" menu. The action area (offer, bid, NDA, message) is a placeholder slot each later task fills.
- [ ] **Step 4:** Core tests and both builds pass.
- [ ] **Step 5:** Commit "iPhone app: the whole listing page".

### Task 3: Browse, filters and categories

**Files:** Create `MarketplaceCore/.../Browse/{ListingFilter.swift,Facets.swift,Categories.swift,Featured.swift}`, `ProductExit/Features/Browse/{FiltersSheet.swift,CategoryView.swift,FeaturedStrip.swift}`. Modify `ListingsAPI.swift`, `ListingSearch.swift`, `BrowseView.swift`. Test `MarketplaceCoreTests/Browse/*`.

**Produces:** `ListingFilter` (every query key of `GET /listings` in the inventory: q, category[], billingModel[], stage, listingType, min/maxPriceCents + currency, revenueVerified, codeScanPassed, maxChurn, minNrr, minGrowth, minMargin, techStack[], sort), `ListingFilter.query: [URLQueryItem]`, `ListingFilter.savedSearchQuery` (the saved-search body Task 8 posts); `ListingSearch.show(_ filter:personID:)`.

- [ ] **Step 1: Write failing tests:** each filter's query items match the website's API call for the same choices (`features/marketplace/filters.ts`); price bounds typed in the display currency send `currency`; an empty filter sends only `sort`; sort names are newest, price_asc, price_desc, mrr_desc, ending_soon, profit_desc, growth_desc; a filter change while a page loads drops the old answer; facets update with the filter; `savedSearchQuery` equals what the website saves for the same filter.
- [ ] **Step 2:** Run. Expected: fail.
- [ ] **Step 3: Implement.** A Filters button opens a sheet with the stage tabs, categories (from `GET /categories`, with counts), price range, verified-only switches, metric floors, tech stack (from facets) and sort; "Show N results" applies, Reset clears. Active filters show as removable chips under the search field. Categories open `CategoryView` with the intro text. The featured strip sits above results on the unfiltered view.
- [ ] **Step 4:** Tests and builds pass.
- [ ] **Step 5:** Commit "iPhone app: filters, sorting and categories".

### Task 4: NDAs and the listing's data room

**Files:** Create `MarketplaceCore/.../Listing/{NDA.swift,DataRoom.swift}`, `ProductExit/Features/Listing/{NDASheet.swift,DataRoomView.swift,FileViewer.swift}`. Reuse the e-sign consent from the kit if stage 1 added it; otherwise create `MarketplaceCore/.../App/ESignConsent.swift`. Test `MarketplaceCoreTests/Listing/{NDATests,DataRoomTests}.swift`.

**Produces:** `NDAFlow(listingID:)` with `load()`, `sign(name:)`; `DataRoom(listingID:)` with folders, files, `ask(question:folderID:)`, `close(questionID:)`, `file(id:) -> URL` (a protected temporary file, removed when closed).

- [ ] **Step 1: Write failing tests:** signing sends `signedName` (2–120), `electronicRecordsConsent: true`, `consentVersion` and the `documentHash` that was shown; `DOCUMENT_CHANGED` reloads the text and asks again; `ESIGN_CONSENT_OUTDATED` reloads the consent; each status (none, pending, approved, declined) gives its line and action; questions ≤ 4000 characters; `VIEW_ONLY` hides Share and says files can only be viewed; a 404 on the data room shows no section.
- [ ] **Step 2:** Run. Expected: fail.
- [ ] **Step 3: Implement.** The sheet shows the built-in text, or the custom PDF in PDFKit, then the consent text in a scrollable box, a typed-name field and "Sign NDA". After signing, the listing reloads and says it's waiting for the seller. Files open in QuickLook; PDFs arrive watermarked from the server. My signed copies open from the listing.
- [ ] **Step 4:** Tests and builds pass.
- [ ] **Step 5:** Commit "iPhone app: sign NDAs and use a listing's data room".

### Task 5: Offers and counter-offers

**Files:** Create `MarketplaceCore/.../Offers/{OfferForm.swift,Offer.swift,OffersAPI.swift,MyOffers.swift}`, `ProductExit/Features/Listing/OfferPanel.swift`, `ProductExit/Features/Deals/{DealsView.swift (replace),OfferThreadView.swift,CounterSheet.swift}`. Test `MarketplaceCoreTests/Offers/*`.

**Produces:** `OfferForm(listing:)` (`amountCents ≥ 100`, `message ≤ 2000`, `saleType` asset or share when offered, `currency` = the listing's, the required terms acknowledgement); `OffersAPI.{make, withdraw, accept, decline, counter}`; `MyOffers` over `GET /me/offers` (the latest row of each thread with its history).

- [ ] **Step 1: Write failing tests:** "Buy at asking price" fills the asking amount; amounts are typed in the listing's currency and parsed without floating point; a second tap while sending sends nothing; a lost answer re-reads the listing and says whether the offer exists; each refusal code lands on the right field; a counter sends amountCents, message ≤ 2000, inspectionDays 1–30, supportDays 0–365, termsNote, expiresInDays 1–30; accept answers with a `dealId` that opens the deal path (a `ComingNotice` until stage 3); actions shown only for `awaiting` = the viewer; the fee summary matches `clients/web/src/features/deals/fee-summary.tsx` for the same inputs.
- [ ] **Step 2:** Run. Expected: fail.
- [ ] **Step 3: Implement.** The listing's action area shows the offer form, or the pending offer with Withdraw, or the seller's counter with Accept, Counter and Decline, each confirmed with the amounts in words. The Deals tab becomes "Offers" until stage 3: every negotiation, newest first, opening its history.
- [ ] **Step 4:** Tests and builds pass.
- [ ] **Step 5:** Commit "iPhone app: make, counter and answer offers".

### Task 6: Auctions

**Files:** Create `MarketplaceCore/.../Offers/{Bidding.swift,AuctionClock.swift}`, `ProductExit/Features/Listing/AuctionPanel.swift`. Test `MarketplaceCoreTests/Offers/BiddingTests.swift`.

**Produces:** `Bidding(listing:)` with `minimumNextBid`, `place(amountCents:)`, `viewerStatus`; `AuctionClock(endsAt:now:)` giving the remaining time in words.

- [ ] **Step 1: Write failing tests:** the minimum next bid matches the server's rule for the same state; `BID_TOO_LOW` shows the new minimum after a reload; a bid in the last 10 minutes shows the extended end after the reload; leading and outbid states; the reserve shows only "Reserve met" or "Reserve not met", never an amount; polling stops when the screen goes and when the auction ends; the countdown reads well to VoiceOver and updates its spoken value at most once a minute.
- [ ] **Step 2:** Run. Expected: fail.
- [ ] **Step 3: Implement** the panel with current or starting bid, bid count, countdown, status, bid field with the minimum, confirmation, and the last 20 bids by alias.
- [ ] **Step 4:** Tests and builds pass.
- [ ] **Step 5:** Commit "iPhone app: bid on auctions".

### Task 7: Buyer profile, proof of funds and requirements

**Files:** Create `MarketplaceCore/.../Account/{BuyerProfile.swift,ProofOfFunds.swift,Requirements.swift}`, `ProductExit/Features/Account/{BuyerProfileView.swift,ProofOfFundsView.swift}`, `ProductExit/Shared/RequirementsNotice.swift`. Test `MarketplaceCoreTests/Account/{BuyerProfileTests,RequirementsTests}.swift`.

**Produces:** `BuyerProfileDraft` over `GET/PUT /me/buyer-profile` (fields in the inventory; budgets and MRR in USD); `ProofOfFunds` (`POST /me/proof-of-funds`, multipart `statement`, PDF or image ≤ 10 MB); `Requirements(error:)` turning `BUYER_REQUIREMENTS_NOT_MET` (`missing`: identity, proof_of_funds) and `IDENTITY_REQUIRED` into actions that open Identity (stage 1) or Proof of funds.

- [ ] **Step 1: Write failing tests:** the PUT sends every documented field, keeping any it doesn't show; money fields parse without floating point; a statement over 10 MB is refused before upload with the size in words; each `missing` value maps to its action; the listing's requirements notice matches `buyers/requirements.tsx` for the same inputs.
- [ ] **Step 2:** Run. Expected: fail.
- [ ] **Step 3: Implement.** Buyer profile is a row in Account. Proof of funds shows its status, tier, expiry and rejection reason, and uploads from Files, Photos or the camera.
- [ ] **Step 4:** Tests and builds pass.
- [ ] **Step 5:** Commit "iPhone app: buyer profile, proof of funds and what a listing requires".

### Task 8: Saved: watchlist, saved searches, invitations

**Files:** Create `MarketplaceCore/.../Saved/{Watchlist.swift,SavedSearches.swift,Invitations.swift}`, `ProductExit/Features/Saved/{SavedView.swift (replace),WatchlistView.swift,SavedSearchesView.swift,InvitationsView.swift,SaveSearchSheet.swift}`. Modify `server/api/openapi.yaml` (`SavedSearchQuery` gains `maxChurnBps`, `minNrrBps`, `minGrowthBps`, `minMarginBps`, as `server/internal/service/watch.go` already accepts). Test `MarketplaceCoreTests/Saved/*`.

**Produces:** `Watchlist` with `watch(listingID:)`, `unwatch(listingID:)`, `isWatched(listingID:)` (used by Task 2's heart); `SavedSearches` (≤ 20; name ≤ 100; `alertFrequency` instant, daily, weekly, off; paused state); `Invitations` with `decline(reason:)` from price, category, revenue, tech, not_buying, other.

- [ ] **Step 1: Write failing tests:** the heart changes at once and goes back on failure with the reason; `MEMBERSHIP_REQUIRED` over the free limit says so with the limit from `/settings`; a saved search round-trips the filter from Task 3 exactly; choosing instant without Pro is refused with the message; a paused search says why; sold and withdrawn watched listings stay, labelled.
- [ ] **Step 2:** Run. Expected: fail.
- [ ] **Step 3: Implement** the Saved tab with three sections (Watching, Searches, Invitations). "Save this search" sits in Browse when a filter or text is set. Opening a saved search runs it in Browse.
- [ ] **Step 4:** Tests, builds, `openapi:types` and web typecheck pass.
- [ ] **Step 5:** Commit "iPhone app: watchlist, saved searches and invitations".

### Task 9: Messages

**Files:** Create `MarketplaceCore/.../Messages/{Conversations.swift,Thread.swift,Composer.swift,MessageMarkdown.swift,Attachment.swift}`, `ProductExit/Features/Inbox/{InboxView.swift (replace),ThreadView.swift,ComposerView.swift,MessageRow.swift,ReportMessageSheet.swift}`, `ProductExit/Features/Listing/AskSellerSheet.swift`. Test `MarketplaceCoreTests/Messages/*`.

**Produces:** `Conversations` (`GET /me/conversations`, unread count); `MessageThread(id:)` with send, like, unlike, report, mark read; `Composer` (body ≤ 4000, up to 5 files of 10 MB each); `MessageMarkdown.blocks(_:)` reusing stage 1's legal-text parser where it fits.

- [ ] **Step 1: Write failing tests:** the multipart body has `body` and repeated `files`; a sixth file, or one over 10 MB, is refused before sending with the file named; a failed send keeps the text and files; sending twice quickly sends once; the thread marks read when shown; likes only on others' messages; report reasons spam, harassment, scam, inappropriate, other, details ≤ 500; `blockedByMe` replaces the composer with a line and Unblock; markdown renders bold, italic, lists and links, never images or raw HTML, and links open in Safari.
- [ ] **Step 2:** Run. Expected: fail.
- [ ] **Step 3: Implement.** Inbox tab: Messages and Activity (Task 10) as a segmented control. A thread shows the listing at the top, messages with attachments (images and PDFs preview in QuickLook, others download to Files), and a composer with a formatting bar that wraps the selection in markdown. The seller's view shows the buyer card the website shows. "Message the seller" on the listing opens `AskSellerSheet`. Put stage 1's `BlockAction` with Report in each thread's menu and on public profiles (Task 11).
- [ ] **Step 4:** Tests and builds pass.
- [ ] **Step 5:** Commit "iPhone app: messages".

### Task 10: Activity, badges, links and push on the phone

**Files:** Create `MarketplaceCore/.../Notifications/{Activity.swift,AppLink.swift,PushRegistration.swift}`, `ProductExit/Features/Inbox/ActivityView.swift`, `ProductExit/App/PushDelegate.swift`, `ProductExit/Shared/ComingNotice.swift`. Modify `RootView.swift`, `ProductExitApp.swift`, `MarketplaceCore/.../App/DeepLink.swift`, `clients/web/public/.well-known/apple-app-site-association`, `clients/web/src/nginx.test.ts`, the entitlements and Info.plists (`remote-notification` isn't needed: alerts only). Test `MarketplaceCoreTests/Notifications/*`, `App/DeepLinkTests.swift`.

**Produces:** `AppLink(path:)` → `.listing`, `.thread`, `.offers`, `.watchlist`, `.savedSearches`, `.invitations`, `.buyerProfile`, `.profile`, `.verifyEmail`, `.coming(webPath)`, `.home`; `Activity` over `/me/notifications` (cursor pages, mark read one or all); `PushRegistration` (asks permission, registers and removes the token, sends `environment`).

- [ ] **Step 1: Write failing tests:** every link in the inventory's notification list maps to the right destination, including `/listings/<uuid>`, listing paths with `?src=email`, `/messages/<id>`, and every stage 3 to 5 path to `.coming`; an unknown path opens Home; a link whose listing is gone shows the listing's 404 message; the association file and `DeepLink` add `/listings/*`, `/u/*` and `/messages/*` and still exclude everything else; permission is asked only after a first offer, NDA, bid, message or watch, never at launch, with one sentence first saying what will be sent; the token is removed before signing out and when another account signs in; tapping a push opens its link for the signed-in account, and is ignored if it was meant for another; the tab badges show unread messages and activity.
- [ ] **Step 2:** Run. Expected: fail.
- [ ] **Step 3: Implement.** The Activity list marks items read when opened, with Mark all read. The app badge follows the unread count. Account gets a "Push notifications" row showing the system state, with a link to Settings, beside the email settings from stage 1. Push needs the `aps-environment` entitlement and a key: say in the README what the owner must create (an APNs key in the developer account) and where it goes (the admin portal's integration settings).
- [ ] **Step 4:** Tests, builds, web tests and typecheck pass.
- [ ] **Step 5:** Commit "iPhone app: activity, links into the app and push notifications".

### Task 11: Public pages

**Files:** Create `MarketplaceCore/.../Public/{Profile.swift,Sold.swift,Guides.swift,Valuation.swift,Newsletter.swift}`, `ProductExit/Features/Public/{ProfileView.swift,ReviewCard.swift,SoldView.swift,SaleView.swift,StoryView.swift,GuidesView.swift,GuideView.swift,ValuationView.swift,NewsletterView.swift}`. Modify the kit's `BotCheckAction` (add `valuation_report` and `newsletter`, matching `server/internal/turnstile`). Test `MarketplaceCoreTests/Public/*`.

**Produces:** `PublicProfile` (`GET /profiles/{id}`, more reviews by cursor); review `reply(text ≤ 1000)` and `report` for the person reviewed; `SoldSales` (category filter, aggregates with medians hidden below the minimum sample, stories); `Guides` (markdown); `ValuationInputs` and `Valuation.estimate`, `Valuation.emailReport(email:consent:)`; `Newsletter.subscribe(email:)`.

- [ ] **Step 1: Write failing tests:** the valuation inputs and result match the website's for the same numbers (`pages/valuation-page.tsx`), sending cents, never floats; the report and newsletter carry the bot-check token and reset it after each try; medians absent below the minimum sample; a hidden review never appears; NDA-masked sale names stay masked.
- [ ] **Step 2:** Run. Expected: fail.
- [ ] **Step 3: Implement.** Browse's toolbar menu opens Sold, Guides and Valuation; Help (stage 1) links Guides. The public profile has Block and Report in its menu.
- [ ] **Step 4:** Tests and builds pass.
- [ ] **Step 5:** Commit "iPhone app: profiles, sold businesses, guides and valuation".

### Task 12: Parity check, README and phone checklist

**Files:** Create `MarketplaceCoreTests/App/ParityTests.swift`, `clients/mobile/ios/docs/phone-checklist-stage-2.md`. Modify `clients/mobile/ios/README.md`, `AGENTS.md` (files the Swift tests read).

- [ ] **Step 1: Write `everyBuyerEndpointIsUsedOrExcluded`:** read every path and method in `server/api/openapi.yaml`; each non-admin, non-webhook, non-Studio, non-deal path must be called by `MarketplaceCore` sources (path parameters removed) or be on a written exclusion list, each with a reason and a stage. `noPlaceholderTabsLeft`: Saved and Inbox show no "not in the app yet" text.
- [ ] **Step 2:** Run, and fix each real gap it finds in the task that owns it.
- [ ] **Step 3:** Update the README (what is real, push setup, the new links) and write the stage 2 phone checklist in the owner's style from stage 1: sittings of about ten minutes, most important first.
- [ ] **Step 4:** Every suite passes; Debug and Release compile; the admin app builds.
- [ ] **Step 5:** Commit "iPhone app: stage 2 parity check and phone checklist".
