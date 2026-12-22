# Marketplace iPhone App, Stage 3: Deals — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A buyer and a seller can carry a deal from an accepted offer to completion in the app, as on the website: letter of intent, agreements and signing, escrow on Escrow.com, the handover, deal structures, the deal's data room, issues, and the reviews and sale settings afterwards.

**Architecture:** No server work is expected: the deal room's endpoints exist and the website uses them. Task 1 builds the deal model, the Deals tab and a deal room whose sections are separate files; Tasks 2–9 each fill one or more sections and can run in parallel; Task 10 proves parity and writes the phone checklist. Escrow.com and GitHub open in a system sheet, and the deal is read again when it closes.

**Tech Stack:** Swift 6, SwiftUI, SafariServices, AuthenticationServices, PDFKit, QuickLook; iOS 18. Go only if a task finds a server gap.

**Spec:** `docs/superpowers/specs/2026-12-19-marketplace-ios-parity-design.md` (stage 3, the Apple rules table, the constraints). Stage 2's plan, `2026-12-21-marketplace-ios-2-buying.md`, and its code show the patterns to follow. The website's deal room is `clients/web/src/pages/deal-page.tsx` and the features it imports; the app must let each party do what that page lets them do.

## Global Constraints

- Work in `/Users/willdech/Documents/productexit-marketplace-ios`, branch `feat/marketplace-ios`. Don't touch `clients/admin-ios` or `clients/mobile/android`; keep `ProductExitKit`'s public signatures working for the admin app.
- No third-party Swift packages. iOS 18, Swift 6. No simulator. Logic in `MarketplaceCore` (or the kit) with tests; views hold no rules.
- The server decides: the app shows the actions the deal's state and the viewer's role allow, and never moves a deal on by itself. Every action reads the deal again before saying what happened; an answer that was lost is checked on the re-read, never sent twice.
- Money is integer cents plus the deal's currency, shown with `moneyIn`'s rules (`$2,500` in USD, `EUR 2,500` otherwise). Never floats. A deal's `feeBps = 0` shows the waived wording the website uses.
- Every signature goes through stage 2's `SignatureForm` (typed name, the consent from `GET /api/v1/esign-consent`, its version) and sends back the `documentHash` that came with the text on screen. `DOCUMENT_CHANGED` re-reads and asks again; `DOCUMENT_HAS_PLACEHOLDERS` lists `error.missing` and says whether the parties can fill them; `ESIGN_CONSENT_OUTDATED` re-reads the consent.
- Decode only the fields a screen uses; unknown enum values (deal status, agreement kind, handover kind, activity kind) decode to `.unknown` and show a neutral line, never a crash. Send only documented fields.
- Files (agreements, executed copies, data-room files, deliverables) open as `ProtectedFile` (`ProtectedWrite.options`), removed when closed.
- Never log tokens, passwords, codes, message bodies, file contents, request bodies or Escrow.com/GitHub URLs (they carry credentials).
- 44 pt targets, Dynamic Type to the largest accessibility size, VoiceOver labels and hints, VoiceOver focus moved to the result when a control disappears.
- Every list: loading, empty (saying how to fill it), error with retry, pull to refresh. Every form: errors on their field, unsaved changes asked about before they're lost.
- Error codes are shown with the server's message, plus one action where one exists. Stage 1–2 handling stays (`EMAIL_NOT_VERIFIED`, `TERMS_REACCEPTANCE_REQUIRED`, `MFA_STEP_UP_REQUIRED`, `IDENTITY_REQUIRED` and `BUYER_REQUIREMENTS_NOT_MET` open what's missing, `USER_BLOCKED`, `OBJECTIONABLE_CONTENT`, `SANCTIONS_CHECK_FAILED` on the form).
- Polling only while the screen is on screen and the app is active: deal room 20 s, and once on returning to the foreground or from a system sheet.
- Escrow.com and GitHub open in a system sheet (`SFSafariViewController` for Escrow.com; `ASWebAuthenticationSession` for GitHub sign-in). Paid services (assisted due-diligence review) are bought on the website (guideline 3.1.3(e)): the app shows their state and opens the website in Safari to buy. No price, plan or purchase link for Pro anywhere (3.1.1).
- `/deals/*` links (push, notifications, Universal Links, in-app) now open the deal room; a deal the viewer isn't party to is the server's 404, shown as "This deal isn't available.", never another person's data. `ComingNotice` remains only for `/studio/*` (stage 4) and the purchase pages (no button).
- Commands are in `clients/mobile/ios/README.md`. Server DB tests: `.superpowers/sdd/<plan>/testdb.sh`. A real API: `devapi.sh` with a port from 18082 up and database `pe_dev3`. Port 18080, database `pe_dev` and the website on 15173 hold the owner's phone test: never touch them.
- Migration 098 is the next number. Every endpoint change updates `server/api/openapi.yaml`, then `npm run openapi:types`. New rules for contributors go in `AGENTS.md`.
- Parallel tasks run in worktrees `../pe-s3-tN` on branch `s3/task-N` from Task 1's merge; each merges `feat/marketplace-ios` into its branch before its final commit and reuses, never redeclares, a type that already exists there.

## Review Focus

1. A document that changes while it is on screen (the other party fills an agreement field, edits the letter of intent, proposes a seller note): the app never signs text the person didn't see, and says what changed (Tasks 2, 3, 8).
2. A deal that moves while open (the other party signs, Escrow.com secures or releases the money, a dispute opens, the deal is cancelled or walked away from): "Your next step" and every action follow the server on the next read; a refused action says why and reloads (Tasks 1–8).
3. Returning from Escrow.com or GitHub, or losing the answer to "Start escrow": the deal is read again, and a second transaction or link is never started by a retry (Tasks 4, 5).
4. Someone opening a deal link that isn't theirs, or after switching account: the server's 404, a plain "not available" screen, and nothing cached from the other account (Task 1).
5. Amounts in a seller note, earnout or installment schedule: whole cents in the deal's currency, typed amounts read with `AmountText`, totals that match the website's (Task 8).

---

### Task 1: The deal model, the Deals tab and the deal room's frame

**Files:** Create `MarketplaceCore/Sources/MarketplaceCore/Deals/{Deal.swift,DealsAPI.swift,DealRoom.swift,NextStep.swift}`, `ProductExit/Features/Deals/{DealsList.swift,DealRoomView.swift,DealTimeline.swift}` and one empty section file per later task under `ProductExit/Features/Deals/Sections/` (`AgreementsSection`, `LOISection`, `EscrowSection`, `HandoverSection`, `ActivitySection`, `DealDataRoomSection`, `StructureSection`, `AfterSaleSection`), each showing nothing until its task fills it. Modify `DealsView.swift`, `AppLink.swift`. Test `MarketplaceCoreTests/Deals/{DealTests,NextStepTests,DealRoomTests}.swift`.

**Produces:** `Deal` (status, viewer role, source, amounts and currency, fee, dates, LOI, agreements, items, escrow, activity, structure flags, sale visibility, as `deal-page.tsx` reads them); `DealsAPI` with `deals()` and `deal(id:)`; `DealRoom(dealID:)` with `deal`, `load()`, `reloaded() async -> Deal?` (nil when the read failed, as `ListingPageModel.reloaded()`), `poll` and `sections: [DealSection]`; `NextStep(deal) -> (title, detail, section)`; `AppLink.deal(id:)`.

- [ ] **Step 1: Write failing tests:** decode a deal at every status from the website's schema (`features/deals/schemas.ts`), unknown status and kinds as `.unknown`; the timeline's steps and their done/detail match `steps()` in `deal-page.tsx` for LOI and non-LOI deals; `NextStep` names what the viewer must do now for each status and role (and "Waiting for the other party" when it's theirs); a 404 is "This deal isn't available."; a read that started before an account change never applies; `/deals`, `/deals/<id>` map to the Deals tab and the deal room.
- [ ] **Step 2:** Run. Expected: fail.
- [ ] **Step 3: Implement.** The Deals tab has Offers (stage 2's list) and Deals (`GET /deals`: reference, role, counterpart, status, opened date). A deal opens on its next step, then the timeline and each section in the order the website shows them.
- [ ] **Step 4:** Core and kit suites pass; Debug and Release compile.
- [ ] **Step 5:** Commit "iPhone app: deals list and the deal room's frame".

### Task 2: Agreements, signing and signed copies

**Files:** Create `MarketplaceCore/.../Deals/{Agreements.swift,AgreementFields.swift,FeeSummary.swift,SignedDocuments.swift}`; fill `AgreementsSection`; add "Signed documents" to Account. Test `.../Deals/{AgreementsTests,AgreementFieldsTests,SignedDocumentsTests}.swift`.

**Produces:** `AgreementSigning(deal:kind:)` over `POST /deals/{id}/agreements/{kind}/sign`; `AgreementFields` over `PUT /deals/{id}/agreement-fields/{key}`; `SignedDocuments` over `/me/signed-documents`, `/deals/{id}/signed-documents`, `/signed-documents/{id}/file`.

- [ ] **Step 1: Write failing tests:** each agreement shows its text and blanks; a party blank the viewer may fill (`filler` buyer/seller/either) is editable until any signature locks it, and saving re-reads the agreements; signing sends name, consent, version and the shown `documentHash`; `blanksBlockSigning` keeps Sign disabled with the reason; `DOCUMENT_HAS_PLACEHOLDERS` lists `error.missing`; the fee summary matches `fee-summary.tsx` (including the waived fee); the executed copy is the viewer's own and opens as a protected file.
- [ ] **Step 2:** Run. Expected: fail.
- [ ] **Step 3: Implement.** Agreement text in a scrollable reader, then `SignatureForm`. Signed copies list per deal and in Account > Signed documents.
- [ ] **Step 4:** Tests and builds pass.
- [ ] **Step 5:** Commit "iPhone app: read, complete and sign deal agreements".

### Task 3: Letter of intent and exclusivity

**Files:** Create `MarketplaceCore/.../Deals/{LetterOfIntent.swift,Exclusivity.swift}`; fill `LOISection`. Test `.../Deals/{LetterOfIntentTests,ExclusivityTests}.swift`.

**Produces:** `LetterOfIntent(deal:)` with `edit(terms:)`, `sign`, `proceed`, `confirmProceed`, `walkAway`; `Exclusivity` with `propose(days:)`, `sign`.

- [ ] **Step 1: Write failing tests:** the editable terms and their limits match `loi-panel.tsx`; an edit clears signatures and the app says so before sending; signing sends the shown hash; the buyer raising the price meets `IDENTITY_REQUIRED` and opens identity; proceed then confirm carries the terms; walk-away asks for confirmation in words and then shows the cancelled deal; "Under LOI" only while due diligence and exclusivity is in the future; an extension is proposed by one party and signed by the other.
- [ ] **Step 2:** Run. Expected: fail.
- [ ] **Step 3: Implement.** The letter as text (no print; the executed PDF comes from Task 2's signed copies), the terms form, and the actions the status allows.
- [ ] **Step 4:** Tests and builds pass.
- [ ] **Step 5:** Commit "iPhone app: letters of intent and exclusivity".

### Task 4: Escrow on Escrow.com

**Files:** Create `MarketplaceCore/.../Deals/Escrow.swift`; fill `EscrowSection`; `ProductExit/Shared/SafariSheet.swift`. Test `.../Deals/EscrowTests.swift`.

**Produces:** `EscrowStep(deal:)` with `start() async -> URL?` (`POST /deals/{id}/escrow`), `refresh()` (`POST .../escrow/refresh`).

- [ ] **Step 1: Write failing tests:** the section is visible for the statuses `escrow-handoff.tsx` shows, with its copy word for word; only the buyer starts escrow and only in `awaiting_funding`; a lost answer re-reads the deal and opens the live transaction instead of starting another; an unsigned seller note blocks with the server's message; returning from the sheet calls refresh then re-reads; statuses (pending, funded, released, refunded, cancelled) give their lines; the URL is never logged or stored.
- [ ] **Step 2:** Run. Expected: fail.
- [ ] **Step 3: Implement.** "How escrow works" explainer, the status, "Continue on Escrow.com" in `SFSafariViewController`, and "Check for updates" (the lag note says up to about 5 minutes).
- [ ] **Step 4:** Tests and builds pass.
- [ ] **Step 5:** Commit "iPhone app: escrow on Escrow.com from the deal room".

### Task 5: Handover checklist and repository transfer

**Files:** Create `MarketplaceCore/.../Deals/{Handover.swift,GitHubLink.swift}`; fill `HandoverSection`. Test `.../Deals/{HandoverTests,GitHubLinkTests}.swift`.

**Produces:** `Handover(deal:)` with `send`, `unsend` (seller), `confirm`, `unconfirm` (buyer), `checkRepository(itemID:)`; `GitHubLink` over `/me/github`, `/me/github/link`, `/integrations/github/callback`.

- [ ] **Step 1: Write failing tests:** each item's state and the actions the role and status allow, as `ItemRow` in `deal-page.tsx`; a repository item needs a linked GitHub account first; linking starts with `POST /me/github/link`, and the code and state from the callback are posted to `/integrations/github/callback`; a cancelled sign-in changes nothing; the check's result re-reads the deal.
- [ ] **Step 2:** Run. Expected: fail.
- [ ] **Step 3: Implement.** The checklist with its counts, item notes (filtered text), and GitHub sign-in in `ASWebAuthenticationSession` with an `https` callback on the site's host at `/github/callback` (the GitHub App's registered callback). If iOS can't capture that callback with the entitlements the app has, stop and report: don't change the GitHub App's settings.
- [ ] **Step 4:** Tests and builds pass.
- [ ] **Step 5:** Commit "iPhone app: the handover checklist and repository transfer".

### Task 6: Activity, messages and issues

**Files:** Create `MarketplaceCore/.../Deals/{DealActivity.swift,DealIssue.swift}`; fill `ActivitySection`. Test `.../Deals/{DealActivityTests,DealIssueTests}.swift`.

**Produces:** `DealActivity(deal:)` with `send(text:)` (`POST /deals/{id}/messages`); `DealIssue` with `raise(reason:details:)` (`POST /deals/{id}/issues`).

- [ ] **Step 1: Write failing tests:** messages and events in order with their labels (every `activityKind`, `.unknown` neutral); support notes shown as "Product Exit support"; removed messages show the server's text; a message keeps its draft on failure and is checked on the re-read after a lost answer; `OBJECTIONABLE_CONTENT` on the field; raising an issue takes the website's reasons and moves the deal to disputed on re-read; the help guides for disputes and the deal room open in the app.
- [ ] **Step 2:** Run. Expected: fail.
- [ ] **Step 3: Implement.** The log with a composer, and "Report a problem" with its form.
- [ ] **Step 4:** Tests and builds pass.
- [ ] **Step 5:** Commit "iPhone app: the deal's activity, messages and issues".

### Task 7: The deal's data room and assisted review

**Files:** Modify `MarketplaceCore/.../Listing/DataRoom.swift` to take a scope (listing or deal); create `MarketplaceCore/.../Deals/AssistedReview.swift`; fill `DealDataRoomSection`. Test `.../Deals/{DealDataRoomTests,AssistedReviewTests}.swift`.

**Produces:** `DataRoom(scope: .deal(id))` over `/deals/{id}/data-room` and its questions, with the seller answering (`.../answer`) and either closing; `AssistedReview(deal:)` over `/deals/{id}/dd-review`, `/consent`, `/service-requests/{id}/cancel|deliverable|data-room`.

- [ ] **Step 1: Write failing tests:** the listing data room's tests still pass; the deal scope lists the deal's folders, including `loi` folders only for the buyer in due diligence; the seller sees and answers questions (4,000 characters); an assisted review's states and the seller's consent; the deliverable opens as a protected file; buying a review opens the website in Safari with no price in the app.
- [ ] **Step 2:** Run. Expected: fail.
- [ ] **Step 3: Implement.** Reuse stage 2's `DataRoomView` and `FileViewer` with the deal scope.
- [ ] **Step 4:** Tests and builds pass.
- [ ] **Step 5:** Commit "iPhone app: the deal's data room and assisted review".

### Task 8: Deal structures

**Files:** Create `MarketplaceCore/.../Deals/{Structure.swift,SellerNote.swift,Earnout.swift,TransitionPlan.swift}`; fill `StructureSection`. Test `.../Deals/{StructureTests,SellerNoteTests,EarnoutTests,TransitionPlanTests}.swift`.

**Produces:** `DealStructure(deal:)` over `GET /deals/{id}/structure`, `PUT .../disclosure`, `PUT .../seller-note`, `.../seller-note/accept`, `.../seller-note/countersign`, `.../installments/{id}/confirm`, `PUT .../earnout`, `.../earnout/accept`, `.../earnout-measurements/{id}/confirm`, `PUT .../transition-plan`, `.../support-sessions` and their confirm.

- [ ] **Step 1: Write failing tests:** each block appears for the role and status `deal-structure/panel.tsx` shows it; amounts in cents of the deal's currency, typed with `AmountText`; a seller note can't be proposed, accepted or countersigned while escrow is live (the server's message); the buyer countersigns with the shown hash; the schedule's totals match the website's; earnout acceptance and measurements confirm; the transition plan and support sessions.
- [ ] **Step 2:** Run. Expected: fail.
- [ ] **Step 3: Implement.** One block per part, with its form and signature where the website has one.
- [ ] **Step 4:** Tests and builds pass.
- [ ] **Step 5:** Commit "iPhone app: seller notes, earnouts and support after the sale".

### Task 9: After the sale: reviews and the sale's visibility

**Files:** Create `MarketplaceCore/.../Deals/{DealReview.swift,SaleSettings.swift}`; fill `AfterSaleSection`; modify the public profile's reviews (stage 2) to add Reply and Report. Test `.../Deals/{DealReviewTests,SaleSettingsTests}.swift`.

**Produces:** `DealReview(deal:)` over `GET|POST /deals/{id}/review`; `ReviewActions` over `/reviews/{id}/reply` and `/reviews/{id}/report`; `SaleSettings` over `PUT /deals/{id}/sale-visibility` and `PUT .../case-study-consent`.

- [ ] **Step 1: Write failing tests:** a completed deal asks each party for one review within the window; reviewing a seller needs accuracy and handover, a buyer must not send them; the other side's review is never shown before publication (double-blind, as `review-panel.tsx`); the reviewee replies once (1,000 characters) and can report a published review; the seller picks full, anonymous or hidden, and an NDA that hides identity forces anonymous with the server's reason; case-study consent for each party.
- [ ] **Step 2:** Run. Expected: fail.
- [ ] **Step 3: Implement.** The review form, the published reviews, and the sale settings, as the website's panels.
- [ ] **Step 4:** Tests and builds pass.
- [ ] **Step 5:** Commit "iPhone app: reviews and the sale's visibility".

### Task 10: Parity check, README and phone checklist

**Files:** Modify `MarketplaceCoreTests/App/ParityTests.swift` (deal, review and signed-document paths now in scope), `clients/mobile/ios/README.md`, `AGENTS.md`. Create `clients/mobile/ios/docs/phone-checklist-stage-3.md`.

- [ ] **Step 1:** Bring `/deals/*`, `/reviews/*`, `/signed-documents/*`, `/me/signed-documents`, `/me/github*`, `/integrations/github/callback` and `/service-requests/*` (buyer and seller) into the parity test; every one is called or excluded with a reason and a stage. `noComingNoticeForDeals`: no `/deals` path opens `ComingNotice`.
- [ ] **Step 2:** Run, and fix each real gap in the task that owns it.
- [ ] **Step 3:** Update the README and write the stage 3 phone checklist in stage 2's style: sittings of about ten minutes, most important first, using the seed's deals (read `server/seeds/dev.sql` for which deal is at which step) and saying what to set up on the website first.
- [ ] **Step 4:** Every suite passes; Debug and Release compile; the admin app builds.
- [ ] **Step 5:** Commit "iPhone app: stage 3 parity check and phone checklist".
