# Admin iOS Redesign Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Give the admin iOS app every function of the web admin portal, in a four-tab layout built around an inbox.

**Architecture:** `AdminCore` (a Swift package, tested on the Mac) holds models, API calls, form rules and navigation data, one file per domain. `ProductExitAdmin` holds SwiftUI screens over it, all built from a few shared pieces: one route enum, one detail scaffold, one action runner, one confirmation sheet. `ProductExitKit` gains two-factor step-up and file upload.

**Tech Stack:** Swift 6 (strict concurrency), SwiftUI, Swift Testing, iOS 18+, no third-party packages.

**Spec:** `docs/superpowers/specs/2026-12-19-admin-ios-redesign-design.md`

## Global Constraints

- Work in `/Users/willdech/Documents/productexit-mobile`, branch `feat/mobile-apps`. No server or `clients/web` changes.
- iOS 18 minimum; no third-party dependencies; a physical iPhone, never a simulator.
- Money is `Int64` cents plus a currency (`Money`); never floating point. Percentages are basis points.
- Every server enum uses `ServerEnum` with `unknown`; an unknown value must decode.
- Never log or print tokens, secrets or recovery codes.
- Wire shapes: the Zod schema named in each task is the contract; check nullability against `server/api/openapi.yaml`.
- Labels, help text and consequences reuse the web page's wording, unless it describes the web ("Paste these into…" stays).
- Confirm before: remove, suspend, reject, end, void, revoke, hide, pay, publish, discard, restore default, resolve.
- Tests: `(cd clients/admin-ios/AdminCore && swift test)` (called **core tests**) and `(cd clients/shared/ProductExitKit && swift test)` (**kit tests**).
- Build: the `CODE_SIGNING_ALLOWED=NO` command in `clients/admin-ios/README.md` (**app build**); expected `BUILD SUCCEEDED` with no new warnings.
- Each task ends with core tests, app build and a commit.

Paths below: `Core/` = `clients/admin-ios/AdminCore/Sources/AdminCore/`, `CoreTests/` = `clients/admin-ios/AdminCore/Tests/AdminCoreTests/`, `App/` = `clients/admin-ios/ProductExitAdmin/`, `Kit/` = `clients/shared/ProductExitKit/Sources/ProductExitKit/`, `web/` = `clients/web/src/`. API paths omit `/api/v1`.

## Review Focus

1. Someone else already handled the item (409 or 404): the server's message shows and the screen reloads to the new state. → Task 2
2. The connection drops after an action was sent: the app says it may have gone through and reloads; it never resends by itself. → Task 2
3. One inbox source fails: the others still show, with a notice naming the one that didn't load. → Task 3
4. A long edit is closed or its save fails: the text survives, and closing asks before discarding. → Task 2 (used by 11–13)
5. An amount or percentage typed with a comma decimal or grouping ("2,5", "1,000.50"): parsed exactly or refused, never misread. → Task 2

---

### Task 1: Step-up and uploads in ProductExitKit

> **Offered to the marketplace app's session** (worktree `productexit-marketplace-ios`, branch `feat/marketplace-ios`), which needs the same two features. Check with it before starting: if it has built them, merge its commit, adopt its final names in later tasks, and run the kit tests instead of writing this again.

**Files:** Modify `Kit/API/APIClient.swift`, `Kit/API/RequestBuilder.swift`, `Kit/API/APIError.swift` (comment). Create `Kit/Auth/StepUp.swift`. Test `Tests/ProductExitKitTests/StepUpTests.swift`, `UploadTests.swift`.

**Produces:**
```swift
public actor StepUpGate { public func setPrompt(_ prompt: (@Sendable () async -> Bool)?) }   // APIClient.stepUp
public func confirmStepUp(_ factor: SecondFactor) async throws                                // on APIClient; POST /me/mfa/step-up {code}|{recoveryCode}
public struct UploadFile: Sendable { public init(name: String, contentType: String, data: Data) }
public func upload(_ path: String, field: String, file: UploadFile) async throws              // on APIClient; multipart POST
```

- [ ] **Step 1: Write failing tests** (with `Rig`)
  - `aRefusedRequestIsSentAgainAfterStepUp`: first answer 403 `MFA_STEP_UP_REQUIRED`, prompt returns true, second answer OK → value returned, 2 requests.
  - `cancellingStepUpThrowsTheRefusal`: prompt returns false → code `.mfaStepUpRequired`, 1 request.
  - `aSecondRefusalIsNotPromptedAgain`: always 403 → 1 prompt, 2 requests, throws.
  - `requestsRefusedTogetherShareOnePrompt`: two concurrent requests → 1 prompt.
  - `confirmingNeverPrompts`: step-up path itself answers 403 `MFA_STEP_UP_REQUIRED` → 0 prompts.
  - `uploadSendsMultipart`: `Content-Type` starts `multipart/form-data; boundary=`; body holds `name="file"; filename="report.pdf"`, `Content-Type: application/pdf` and the bytes; quotes and line breaks in a file name are stripped.
- [ ] **Step 2:** Run kit tests. Expected: compile failure.
- [ ] **Step 3: Implement.** Retry once in `data(...)` after the 401 handling; `StepUpGate` keeps one in-flight prompt task that callers join.
- [ ] **Step 4:** Run kit tests. Expected: all pass, including the existing 91.
- [ ] **Step 5:** Commit "Ask for a fresh two-factor code when the server needs one; upload files".

### Task 2: Navigation, shared pieces and the new shell

**Files:** Create `Core/AdminSection.swift`, `Core/AdminRoute.swift`, `Core/PinnedSections.swift`, `Core/ActionRunner.swift`, `Core/FormParsing.swift`; `App/App/Destination.swift`; `App/Shared/{DetailScreen,ConfirmSheet,FactList,StepUpSheet,EditorScreen,FilterChips,PagedList}.swift`; `App/Features/Browse/BrowseView.swift`. Modify `App/App/MainTabs.swift`, `App/Shared/StaffListScreen.swift`, `App/Features/Account/AccountView.swift`. Delete `App/Shared/NotBuiltYet.swift` once unused (Task 5). Test `CoreTests/{AdminSection,ActionRunner,FormParsing}Tests.swift`.

**Produces:**
```swift
public enum AdminGroup: CaseIterable { case overview, moderation, people, billing, content, platform }   // .title, .sections
public enum AdminSection: String, CaseIterable { case kpis, listings, disputes, messageReports, reviewReports, proofOfFunds,
  accounts, managedSales, dueDiligence, valuationLeads, waitlist, referrals, revenue, catalog, boosts,
  emails, legal, successStories, categories, social, settings, integrations, apiKeys, audit }
  // .title .hint .systemImage .adminOnly .queue: StaffQueue? ; static func visible(to: PlatformRole) -> [(AdminGroup, [AdminSection])]
public enum AdminRoute: Hashable { case section(AdminSection), listing(String), user(String), dispute(String), boost(String),
  messageReport(String), reviewReport(String), managedListing(String), listings(ListingFilter), audit(AuditFilter), boosts(BoostTab) }
@MainActor @Observable public final class PinnedSections { public init(defaults: UserDefaults); public var sections: [AdminSection]; public func toggle(_:) }
@MainActor @Observable public final class ActionRunner {
  public private(set) var isRunning: Bool; public private(set) var error: String?
  public func run(reload: @MainActor () async -> Void, _ work: @MainActor () async throws -> Void) async -> Bool }
public enum FormParsing { static func cents(_ text: String, currency: String) -> Int64?; static func basisPoints(_ text: String, max: Int) -> Int?; static func wholeNumber(_ text: String) -> Int? }
// App
struct DetailScreen<Header, Content, ActionBar>; struct ConfirmSheet(title:, consequence:, confirmTitle:, role:, reason: ReasonField?, toggles: [ConfirmToggle], isAllowed:, action:)
struct EditorScreen<Content>(title:, isDirty:, saveTitle:, save:) ; extension View { func adminDestinations(_ env: AdminEnvironment) -> some View }
struct AdminEnvironment { let client: APIClient; let user: User }   // passed explicitly
```
Section titles, hints, `adminOnly` and badges copy `web/features/admin/nav.ts` exactly. `ListingFilter`, `AuditFilter`, `BoostTab` are defined here with the query fields used in Tasks 4, 9 and 13.

- [ ] **Step 1: Write failing tests**
  - Sections: support sees exactly listings, disputes, messageReports, reviewReports, dueDiligence, boosts, social; admin sees all 24; every section is in exactly one group; groups with nothing visible are dropped.
  - Pins: toggling persists across instances; a stored name that no longer exists is ignored; a pin the role may not open is not shown.
  - `ActionRunner`: a second `run` while one is running returns false and does not call `work`; success returns true with no error; a 409 or 404 keeps the server's message and calls `reload`; `.network` gives "The connection dropped, so this may have gone through. Check before trying again." and calls `reload`; 400 does not reload; cancelled step-up leaves no error.
  - `cents`: "1,000.50" USD → 100050; "2,5" → nil; "12.345" → nil; "5000" JPY → 5000; "" and "-1" → nil. `basisPoints`: "12.5" → 1250; "100" → 10000; "100.01" and "2,5" → nil. `wholeNumber`: "1,234" → 1234; "1.5" → nil.
- [ ] **Step 2:** Run core tests. Expected: compile failure.
- [ ] **Step 3: Implement the core types**, then the shared views. `ConfirmSheet` disables its button while running or while a required reason is blank, shows the error inside the sheet, and closes only on success. `EditorScreen` disables swipe-to-dismiss while dirty and asks "Discard your changes?".
- [ ] **Step 4: Replace the tabs** with Inbox (the existing `HomeView` until Task 3), Search (`ListingsView` until Task 7), Browse and Account. Each tab owns a `NavigationStack(path:)`. `adminDestinations` switches exhaustively over `AdminRoute`; sections not built yet show "Coming in this update" until their task replaces them.
- [ ] **Step 5: Register `StepUpSheet`** in `MainTabs` through `client.stepUp`: code or recovery code, an error on a wrong code, Cancel resolves false.
- [ ] **Step 6:** Core tests and app build pass. Commit "Admin app: four tabs, shared detail, confirm and editor pieces".

### Task 3: Inbox

**Files:** Create `Core/Inbox.swift`, `App/Features/Inbox/InboxView.swift`. Delete `App/Features/Home/HomeView.swift`. Test `CoreTests/InboxTests.swift`.

**Consumes:** `StaffQueues`, `AdminRoute`. **Produces:**
```swift
public enum InboxKind: CaseIterable { case listingReview, flaggedListing, dispute, messageReport, reviewReport, boostReview, boostRefund,
  dueDiligence, proofOfFunds, flaggedReferral, rewardToPay, managedLead, staffTask }   // .title .systemImage .adminOnly .section
public struct InboxItem: Identifiable { id: String /* kind + record id */, kind, title, detail, waitingSince: Date?, route: AdminRoute }
public struct InboxSnapshot { items: [InboxItem]; counts: [InboxKind: Int]; failed: [InboxKind]; needsTwoFactor: Bool }
public enum InboxAPI { static func load(_ client: APIClient, role: PlatformRole) async throws -> InboxSnapshot }
```
Sources: `GET /admin/queues`; `/admin/listings?status=pending_review`; `?flagged=true`; `/admin/disputes?status=open`; `/admin/message-reports?status=open`; `/admin/review-reports?status=open`; `/admin/boosts?tab=to_review` and `needs_refund`; `/admin/service-requests?status=requested`; `/admin/proof-of-funds?status=pending`; `/admin/referrals`; `/admin/referral-rewards?status=approved`; `/admin/leads?status=new`; `/admin/billing/report` (open tasks). Loaded concurrently. The first page of each; the count comes from `queues` where it has one.

- [ ] **Step 1: Write failing tests:** items from all sources merge oldest first with undated last; support requests no admin-only source; one source answering 500 lands in `failed` and the rest still load; every source failing throws; `MFA_REQUIRED` sets `needsTwoFactor` without hiding staff-readable items; a listing that is both flagged and in review appears once per kind with distinct ids.
- [ ] **Step 2:** Run core tests. Expected: fail.
- [ ] **Step 3: Implement** core, then the view: filter chips with counts (kinds with nothing waiting hidden), rows showing type, title, detail and age, an age over 48 h in the danger colour for disputes, "See all" to the section when the count exceeds what loaded, a notice naming failed sources, and "Nothing is waiting. Every queue is clear." Reload on return to the tab. Items with no detail screen of their own open their section.
- [ ] **Step 4:** Core tests and app build pass. Commit "Admin app: one inbox for everything waiting".

### Task 4: Listings

**Files:** Create `Core/ListingDetail.swift`, `Core/ListingActions.swift`, `App/Features/Listings/{ListingDetailView,ListingActionSheets,PromotionView}.swift`. Modify `Core/StaffListing.swift`, `App/Features/Listings/ListingsView.swift`. Test `CoreTests/ListingDetailTests.swift`. Web: `pages/admin/{listings-page,listing-page,listing-promotion}.tsx`, `features/admin/listings-api.ts`.

**Produces:** `StaffListingDetail: Decodable`; `ListingActionsAPI.{approve(id, submittedAt), requestChanges(id, note), remove(id, RemoveListing), restore(id), setPromotion(id, PromotionInput), endPromotion(id), showToEveryone(id), resolveFlag(id, status, note)}`; `StaffListingDetail.availableActions: [ListingAction]`, main action first.

- [ ] **Step 1: Write failing tests:** the detail decodes with null promotion, MRR and dates and an unknown flag reason; `availableActions` for every status matches the web (`pending_review`: approve, requestChanges, remove; `removed`: restore; draft/published/underOffer/ended: remove; sold/withdrawn: none; none when `canAct` is false); approve sends back exactly the `submittedAt` received, as text, fractional digits included; remove sends `reason, notifySeller, force, platformFault`; promotion input sends only the field its rule uses; the last day of an `endsAt` of 00:00 UTC is the UTC day before.
- [ ] **Step 2:** Run. Expected: fail.
- [ ] **Step 3: Implement.** Keep `submittedAt` as the raw string for approve, beside the parsed `Date`. Filters: status, flagged, text. Detail sections: facts, removal or review note, flags (dismiss, mark actioned), promotion (four rules, note, also end early access), stored listing, offers, deals, signatures, history, link to the audit log and the seller.
- [ ] **Step 4:** Tests and build pass. Commit "Admin app: review, remove, restore and feature listings".

### Task 5: Disputes

**Files:** Create `Core/Disputes.swift`, `Core/DealActivityText.swift`, `App/Features/Disputes/{DisputeDetailView,ResolveDisputeSheet}.swift`, `App/Shared/DocumentPreview.swift`. Replace `App/Features/Disputes/DisputesView.swift`. Delete `NotBuiltYet.swift`. Test `CoreTests/DisputeTests.swift`. Web: `disputes-page.tsx`, `dispute-page.tsx`, `features/admin/disputes-api.ts`, `features/deals/schemas.ts` (only the fields the page shows), the page's `activityText`.

**Produces:** `Dispute`, `DisputeDetail`, `DisputesAPI.{page, detail, addNote(id, body, visibility), resolve(id, outcome, note), document(disputeId, documentId, party) -> Data}`; `ResolveOptions(detail)` with `allowed: [DisputeOutcome]`, `initial`, `dealHasEnded`; `DocumentPreview(title:, filename:, load: () async throws -> Data)` (Quick Look from a temporary file with complete file protection, deleted on close), reused by Tasks 6 and 8.

- [ ] **Step 1: Write failing tests:** funded allows resume and referToEscrow, starting on referToEscrow; unfunded allows resume and cancel, starting on resume; a completed, refunded or cancelled deal has `dealHasEnded`; an open dispute at 48 h is overdue and at 47 h is not; every activity type the web handles gives the same sentence, and an unknown one gives its name; the detail decodes with no escrow.
- [ ] **Step 2:** Run. Expected: fail.
- [ ] **Step 3: Implement**, with the web's "Read-only view… Every view is logged" notice. Load the detail once per opening, not on every reappearance, because each read is audited. Sending a note to both parties is confirmed.
- [ ] **Step 4:** Tests and build pass. Commit "Admin app: read, note and resolve disputes".

### Task 6: Reports and proof of funds

**Files:** Create `Core/{MessageReports,ReviewReports,ProofOfFunds}.swift`, `App/Features/Moderation/{MessageReportsView,ReviewReportsView,ProofOfFundsView}.swift`. Test `CoreTests/ModerationTests.swift`. Web: `reports-page.tsx`, `review-reports-page.tsx`, `proof-of-funds-page.tsx`, `features/reviews/api.ts`, `features/buyers/api.ts`.

**Produces:** `MessageReportsAPI.{list(status), resolve(messageId, action, reason)}` (`dismiss|remove_message|suspend_sender`), `ReviewReportsAPI.{list(status), dismiss, hide(reason), unhide}`, `ProofsAPI.{list(status), document, verify(id, tier), reject(id, reason)}`. The report routes find their item in the open, then the closed list.

- [ ] **Step 1: Write failing tests:** the request path and body of each action; suspend and hide need a non-blank reason; reject sends no tier and verify sends no reason; tiers are `under_50k, 50k_250k, 250k_1m, 1m_plus` with the web's labels; lists decode.
- [ ] **Step 2:** Run. Expected: fail.
- [ ] **Step 3: Implement.** A report shows the thread with the reported message marked. Statements open in `DocumentPreview`.
- [ ] **Step 4:** Tests and build pass. Commit "Admin app: message reports, review reports and proof of funds".

### Task 7: Accounts and Search

**Files:** Create `Core/UserDetail.swift`, `Core/AdminSearch.swift`, `App/Features/Users/{UserDetailView,UserActionSheets}.swift`, `App/Features/Search/SearchView.swift`. Modify `Core/StaffUser.swift` (role and status filters), `App/Features/Users/UsersView.swift`. Test `CoreTests/{UserDetail,AdminSearch}Tests.swift`. Web: `users-page.tsx`, `user-page.tsx`, `features/admin/{api,labels}.ts`.

**Produces:** `StaffUserDetail`; `UsersAPI.{detail, setRole, suspend(reason) -> SuspensionResult, reinstate -> SuspensionResult, clearEmailSuppression, setReferralReward(bps: Int?), setSuccessFeeWaiver(Bool)}`; `AdminSearchResults { users: [StaffUser]; listings: [StaffListing] }`; `AdminSearch.load(client, role, text)`.

- [ ] **Step 1: Write failing tests:** suspend is unavailable for yourself and for an admin; resetting the referral share sends an explicit `"rewardBps": null`; "not emailed" text includes `emailError`; audit sentences match the web's `auditLabel` and detail lines; search asks for no accounts as support; one half failing still returns the other; blank text asks for nothing.
- [ ] **Step 2:** Run. Expected: fail.
- [ ] **Step 3: Implement.** Changing a role is confirmed; removing your own admin role warns that you lose access, and refreshes the session afterwards. Search shows recent searches (this device, last 8, clearable, removed at sign-out).
- [ ] **Step 4:** Tests and build pass. Commit "Admin app: account controls and one search".

### Task 8: Managed sales, due diligence, leads, waitlist, referrals

**Files:** Create `Core/{ManagedSales,DueDiligence,ValuationLeads,Waitlist,Referrals}.swift`, `App/Features/People/{ManagedSalesView,ManagedListingView,ManagedTermsSheet,DueDiligenceView,ValuationLeadsView,WaitlistView,ReferralsView}.swift`, `App/Shared/StaffPicker.swift`. Test `CoreTests/PeopleTests.swift`. Web: `pages/admin-{leads,managed,reviews,referrals}-page.tsx`, `pages/admin/{valuation-leads,waitlist}-page.tsx`, `features/{addons,account,valuation,waitlist}/api.ts`.

**Produces:** one `…API` enum per file covering: leads list and status; managed terms (`feeBps: Int?` 0–1000, `brokerId: String?`); broker view; service requests list, assign, deliver (`upload` to `/service-requests/{id}/deliverable`, field `file`); valuation leads (offset pages of 50); waitlist read, set and CSV; referrals list, clear, void; rewards list, pay(reference); W-9 document.

- [ ] **Step 1: Write failing tests:** each action's path and body; blank fee and broker send explicit nulls; a lead with no currency shows "currency unknown"; pay needs a reference of 1–200 characters; flag labels match the web and unknown flags show as written; deliver accepts only PDF, PNG and JPEG.
- [ ] **Step 2:** Run. Expected: fail.
- [ ] **Step 3: Implement.** `StaffPicker` searches accounts with role support or admin, replacing the web's pasted user ids; support staff, who can't search accounts, don't see Assign. Terms open from a lead or a listing, so no listing id is typed. The waitlist switch is confirmed, and its CSV goes to the share sheet. Paying relies on Task 1's step-up.
- [ ] **Step 4:** Tests and build pass. Commit "Admin app: managed sales, due diligence, leads, waitlist and referrals".

### Task 9: KPIs, revenue, catalog and entitlements

**Files:** Create `Core/{KPIs,BillingReport,BillingCatalog,Entitlements}.swift`, `App/Features/Billing/{KPIsView,RevenueView,CatalogView,ProductEditor,EntitlementsView}.swift`. Test `CoreTests/BillingTests.swift`. Web: `kpis-page.tsx`, `billing-report-page.tsx`, `billing-page.tsx`, `features/billing/api.ts`, `features/boosts/report.tsx`, `features/admin/kpis-api.ts`.

**Produces:** `KPIsAPI.load(window)`, `BillingReportAPI.{load(boostDays), completeTask(id, note)}`, `CatalogAPI.{list, save(key, ProductDraft)}`, `EntitlementsAPI.{list(userId), grant, revoke}`; `ProductDraft.init(editing: BillingProduct?)`, `.encoded`, `JSONValue` (round-trips arbitrary metadata).

- [ ] **Step 1: Write failing tests:** editing a product keeps metadata the form doesn't show (`media_budget_cents`, `seats`, a non-Pro `grants`); turning Pro on sets `grants = "buyer_pro"` only for a user subscription, and turning it off removes it; one-time days become `duration_days`, blank removes it; an amount of "19.99" sends 1999; a listing entitlement needs a product id; totals are never added across currencies.
- [ ] **Step 2:** Run. Expected: fail.
- [ ] **Step 3: Implement.** The web form drops any `grants` it doesn't know when saving; the app keeps it, so editing a boost package here can't break it. Entitlements open from an account (no pasted id) and from Catalog through a user search. Revenue tables become one card per product. Saving a price is confirmed with the old and new amounts.
- [ ] **Step 4:** Tests and build pass. Commit "Admin app: KPIs, revenue, catalog and entitlements".

### Task 10: Boosts

**Files:** Create `Core/{Boosts,BoostActions,BoostStats}.swift`, `App/Features/Boosts/{BoostsView,BoostDetailView,BoostActionSheets,BoostStatsEditor,AdPreview}.swift`. Test `CoreTests/BoostTests.swift`. Web: `boosts-page.tsx`, `boost-page.tsx`, `features/boosts/{schemas,labels,api}.ts`, `copy-editor.tsx`, `ad-preview.tsx`, `results.tsx`.

**Produces:** `Boost`, `BoostDetail`, `BoostsAPI.{list(tab), detail, perform(id, BoostAction) -> BoostDetail, creative(path) -> Data}`; `enum BoostAction` with the twelve web kinds; `BoostDetail.can(now:) -> Set<BoostActionKind>`; `BoostStatsDraft.parse() -> Result<[BoostStatsDay], …>`.

- [ ] **Step 1: Write failing tests:** a table of cases for `can` covering every status, a mask pause, a Meta launch that gave up, Meta retry after rejection, read-only support, and manual against Meta fulfilment, matching the web's `can` object; every action's method, path and body; a launch today sends `startsAt: null` and a later day sends that day's local midnight; stats refuse a blank column and turn "$12.34" into 1234; copy limits match `copy-editor.tsx`.
- [ ] **Step 2:** Run. Expected: fail.
- [ ] **Step 3: Implement.** Detail shows the ad previews, copy warnings, targeting with a copy button per value, Meta state with links to Ads Manager, results, refund, tasks and history. Reject and End state the web's refund consequence. CSV can be pasted or picked from Files.
- [ ] **Step 4:** Tests and build pass. Commit "Admin app: review, launch, report and end boosts".

### Task 11: Social posts, categories, success stories

**Files:** Create `Core/{SocialPosts,Categories,SuccessStories}.swift`, `App/Features/Content/{SocialPostsView,CategoriesView,CategoryEditor,SuccessStoriesView,SuccessStoryEditor}.swift`. Test `CoreTests/ContentTests.swift`. Web: `social-page.tsx`, `categories-page.tsx`, `admin-case-studies-page.tsx`, `features/{social,sold}/api.ts`, `features/admin/categories-api.ts`.

**Produces:** `SocialAPI.{list(status), retry, delete}`, `CategoriesAPI.{list, save(category, intro)}`, `StoriesAPI.{list, create(StoryDraft), setPublished(id, Bool)}`; `SocialPost.canRetry`, `.canDelete`.

- [ ] **Step 1: Write failing tests:** `canRetry`/`canDelete` for every status and delete-requested combination, as the web; an in-doubt post with no URL shows "May be live."; the intro limit matches `categoryIntroMax`; publish is refused without both consents but unpublish is always allowed; a deal id is taken from a bare id or a pasted `/deals/<id>` link; blank quotes are dropped, three at most.
- [ ] **Step 2:** Run. Expected: fail.
- [ ] **Step 3: Implement** with `EditorScreen`. Retrying an in-doubt post warns that it could post twice.
- [ ] **Step 4:** Tests and build pass. Commit "Admin app: social posts, category pages and success stories".

### Task 12: Email and legal

**Files:** Create `Core/{EmailTemplates,LegalDocuments}.swift`, `App/Features/Content/{EmailsView,EmailTemplateEditor,DeliveriesView,LegalView,LegalEditor,MarkdownPreview}.swift`. Test `CoreTests/DocumentsTests.swift`. Web: `emails-page.tsx`, `legal-page.tsx`, `features/admin/api.ts`, `features/legal/{api.ts,legal-markdown.tsx}`.

**Produces:** `EmailsAPI.{templates, save, reset, preview, sendTest, deliveries(template), requeue(ids:|template:)}`, `LegalAPI.{list, saveDraft, publish(id), discard(id)}`; `MarkdownBlock.parse(_:) -> [MarkdownBlock]` (headings, paragraphs, lists, quotes, tables, rules).

- [ ] **Step 1: Write failing tests:** inserting a placeholder puts `{{.Name}}` at the cursor; requeue sends either `ids` or `template`, never both; a refused publish lists `error.missing`; re-acceptance is offered only for terms and privacy; the default effective date is 15 days ahead; unsaved changes block Publish (it publishes the saved draft, so the app asks to save first); every block kind in migration 095's legal text parses with no text lost.
- [ ] **Step 2:** Run. Expected: fail.
- [ ] **Step 3: Implement.** Turn off smart quotes, smart dashes and autocorrect in both editors, since they would corrupt placeholders. Preview uses `renderedBody` when the text equals the saved draft. Publishing names the document, version and effective date, says it is permanent, and, with re-acceptance, that every active member is emailed.
- [ ] **Step 4:** Tests and build pass. Commit "Admin app: email templates, deliveries and legal documents".

### Task 13: Settings, integrations, API keys, audit log

**Files:** Create `Core/{PlatformSettings,Integrations,APIKeys,AuditLog}.swift`, `App/Features/Platform/{SettingsView,IntegrationsView,IntegrationEditor,APIKeysView,AuditView,AuditEntryView}.swift`. Test `CoreTests/PlatformTests.swift`. Web: `settings-page.tsx`, `integrations-page.tsx`, `api-keys-page.tsx`, `audit-page.tsx`, `features/admin/{settings-api,audit-api,api}.ts`, `features/apikeys/api.ts`.

**Produces:** `SettingsAPI.{threshold, setThreshold(cents)}`, `IntegrationsAPI.{list, save([String: String]), metaAds}`, `IntegrationEdits` (edits, cleared, `.values`), `APIKeysAPI.{list, issue, revoke}`, `AuditAPI.page(filter, cursor)`.

- [ ] **Step 1: Write failing tests:** `IntegrationEdits.values` holds only edited keys, with cleared ones as ""; clearing a key drops its edit; a secret's current value is never pre-filled; `String(describing:)` and `dump` of `IntegrationEdits` and the issued key show no secret; the threshold accepts 0 as off and follows `parseThresholdDollars`; audit dates send the same `from`/`to` instants as `audit-api.ts`; user and listing entries with a UUID give a route and others don't.
- [ ] **Step 2:** Run. Expected: fail.
- [ ] **Step 3: Implement.** Secret fields use `SecureField`. The issued key is shown once, with Copy (expires from the pasteboard after two minutes, not shared to other devices) and a "won't be shown again" notice, and closing asks first. Cover the app's snapshot while an integration editor or an issued key is open.
- [ ] **Step 4:** Tests and build pass. Commit "Admin app: settings, integrations, API keys and the audit log".

### Task 14: Prove parity, then run it on the phone

**Files:** Create `CoreTests/ParityTests.swift`. Modify `clients/admin-ios/README.md`.

- [ ] **Step 1: Write `everyAdminEndpointIsUsed`:** read every `/api/v1/admin/` path and method from `server/api/openapi.yaml`; each must be called by `Core/` sources (match on the path with parameters removed) or be one of exactly three exclusions: `POST /admin/users/{userId}/mfa/reset`, `POST /admin/deals/agreements/reissue`, `POST /admin/service-requests/{requestId}/cancel`. Also `everySectionHasAScreen`: no placeholder text is left in `App/`.
- [ ] **Step 2:** Run. Expected: pass, or a list of real gaps; fix each one.
- [ ] **Step 3: Decode check against the dev server:** with `make dev` running, call every GET in `Core/` as the dev admin and confirm it decodes, through a test that skips unless `PE_LIVE_API` is set.
- [ ] **Step 4:** Update the README (tabs, layout, "Add a screen" on the new pieces, no more "read-only lists" or "placeholder").
- [ ] **Step 5:** Kit tests, core tests, the marketplace `MarketplaceCore` tests (it shares the kit), and both iOS app builds pass. Build, install and launch on the connected iPhone with the README's commands. Walk through as admin and as support; large text, dark mode and VoiceOver on Inbox, a listing and a dispute.
- [ ] **Step 6:** Commit "Admin app: parity check and README".
