# Marketplace iPhone App, Stage 1: Foundations — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A person can create an account, confirm it, manage and delete it, and block someone, all in the app.

**Architecture:** Server rules (blocking, text filter) go in `service/` with one helper each, called where text or
contact enters. Cross-app session features go in ProductExitKit; marketplace logic in `MarketplaceCore`; SwiftUI views on top.

**Tech Stack:** Go, Postgres, React; Swift 6, SwiftUI, iOS 18.

**Spec:** `docs/superpowers/specs/2026-12-19-marketplace-ios-parity-design.md`

## Global Constraints

- Work in `/Users/willdech/Documents/productexit-marketplace-ios`, branch `feat/marketplace-ios`. Don't touch `clients/admin-ios` or `clients/mobile/android`.
- No third-party Swift packages. iOS 18, Swift 6. No simulator.
- Existing public signatures in ProductExitKit keep working.
- The refresh token goes only to `/api/v1/auth/*` and, in Task 2, `/api/v1/me/password`. Never log tokens, passwords, codes or request bodies.
- The server refuses unknown JSON fields: send only documented ones.
- Migration number 096. Never edit an applied one. Every endpoint change updates `server/api/openapi.yaml`, then `npm run openapi:types`.
- Copy, exact: `403 USER_BLOCKED` "You can't contact this person." · `400 OBJECTIONABLE_CONTENT` "Remove the offensive language and try again."
- 44 pt targets, Dynamic Type, VoiceOver labels on every control.

Commands: kit `cd clients/shared/ProductExitKit && swift test` · core `cd clients/mobile/ios/MarketplaceCore && swift test` ·
app build: the "Compile only" command in `clients/mobile/ios/README.md` · server `go test -short ./...` in `server/`, and `make test-server` (needs `make db`) ·
web `npm run typecheck && npm run lint && npm test`.

## Review Focus

1. The session ends or the person switches account while the two-factor prompt is open: the prompt closes and the request is never resent as someone else (Task 1).
2. New Terms take effect while the signup form is open: agreement is cleared, the new versions load, and typed fields stay (Task 3).
3. The confirmation link is opened signed out, or as another account: it isn't spent, and the app says which to do (Task 4).
4. The response to a password change is lost: the app isn't signed out, and retrying explains itself (Task 2).
5. Innocent words that contain a listed one (Scunthorpe, "class", "assassin"), and evasion with zero-width or full-width letters (Task 7).

---

### Task 1: Step-up and uploads in ProductExitKit

> **Handed to the session "Admin mobile app parity"** on 2026-12-19, which builds it on `feat/mobile-apps` as its own commit. Merge that commit, adopt its final names in later tasks, and run the kit tests; add here only what it left out (the decoding `upload`, the sign-out test, `stepUpPrompt`). Tasks 6 and 7 don't depend on it, so start there if it isn't ready.

**Files:** Modify `API/APIClient.swift`, `API/RequestBuilder.swift`, `API/APIError.swift` (comment). Create `Auth/StepUp.swift`, `UI/StepUpSheet.swift`. Test `StepUpTests.swift`, `UploadTests.swift`.

**Produces:**
```swift
public actor StepUpGate { public func setPrompt(_ prompt: (@Sendable () async -> Bool)?) }  // APIClient.stepUp
public func confirmStepUp(_ factor: SecondFactor) async throws            // APIClient; POST /api/v1/me/mfa/step-up
public struct UploadFile: Sendable { public init(name: String, contentType: String, data: Data) }
public func upload(_ path: String, field: String, file: UploadFile) async throws           // multipart POST
public func upload<T: Decodable>(_ path: String, fields: [String: String], field: String, files: [UploadFile], as: T.Type) async throws -> T
extension View { public func stepUpPrompt(client: APIClient) -> some View }                 // installs the sheet
```

- [ ] **Step 1: Write failing tests** with the existing `Rig` support: `aRefusedRequestIsSentAgainAfterStepUp` (403 then 200 → value, 2 requests); `cancellingStepUpThrowsTheRefusal` (1 request, `.mfaStepUpRequired`); `aSecondRefusalIsNotPromptedAgain` (1 prompt, 2 requests); `requestsRefusedTogetherShareOnePrompt`; `confirmingNeverPrompts`; `aSignOutDuringThePromptStopsTheRetry` (throws `.sessionChanged`, 1 request); `uploadSendsMultipart` (boundary header, `name="file"; filename="report.pdf"`, part type, bytes, text fields; quotes and line breaks stripped from names).
- [ ] **Step 2:** Run kit tests. Expected: compile failure.
- [ ] **Step 3: Implement.** Retry once in `data(...)` after the 401 handling. The gate keeps one in-flight prompt that callers join. The sheet matches the web: title "Confirm it's you", code or recovery code, Cancel answers false.
- [ ] **Step 4:** Kit tests pass, including the existing 91; both iOS apps still build.
- [ ] **Step 5:** Merge its commit, then commit any additions.

### Task 2: Signup and password change in the session

**Files:** Modify `Auth/AuthSession.swift`, `Auth/SessionModel.swift`, `Auth/Turnstile.swift`, `UI/BotCheckView.swift`. Test `AuthSessionTests.swift`, `SessionModelTests.swift`, `TurnstileTests.swift`.

**Produces:**
```swift
public struct Signup: Encodable, Sendable { displayName, email, password, acceptedTermsVersion: Int,
    acceptedPrivacyVersion: Int, country, eligibilityAttested: Bool, turnstileToken: String?, referralCode: String? }
public func signUp(_ signup: Signup) async throws -> User                           // AuthSession
public func changePassword(current: String, new: String) async throws               // AuthSession
public func signUp(_ signup: Signup) async throws(APIError)                         // SessionModel; phase → .signedIn
public func refreshUser() async                                                     // SessionModel; GET /api/v1/me
public enum BotCheckAction: String, Sendable { case login, signup }                 // BotCheckView(check:client:action:) is now public
```

- [ ] **Step 1: Write failing tests:** signup saves the refresh token before announcing the user; nil optional fields are left out of the JSON; a refused signup leaves the phase signed out; a sign-out during signup wins; `changePassword` sends the cookie on `/api/v1/me/password` only, keeps the session on 204, and still holds the token after a network error; no other `/me` path ever carries the cookie; the bot-check page uses `action: 'signup'` for signup.
- [ ] **Step 2:** Run kit tests. Expected: compile failure.
- [ ] **Step 3: Implement.** Both run in the existing serial gate. The server keeps a session on password change only if it sees that session's refresh cookie (`ChangePassword`'s `keepRefresh`), so this one request carries it; a step-up refusal goes through Task 1's gate outside the serial gate, or it would deadlock with a refresh.
- [ ] **Step 4:** Kit tests pass. Against `make dev`, change the demo password and back, with the app's session surviving (check with a refresh afterwards).
- [ ] **Step 5:** Commit "Create accounts and change passwords without losing the session".

### Task 3: Signup, login and password reset screens

**Files:** Create `MarketplaceCore/Sources/MarketplaceCore/Account/{SignupForm,LegalAPI,Countries}.swift`, `ProductExit/Features/Auth/{AuthSheet,SignUpView,ForgotPasswordView,LegalDocumentView}.swift`. Modify `App/RootView.swift`, `Shared/SignedInContent.swift`. Test `MarketplaceCoreTests/Account/{SignupFormTests,CountriesTests}.swift`.

**Consumes:** Task 2. **Produces:** `AuthSheet(start: .login | .signup)`; `LegalAPI.{current() -> [LegalSummary], document(kind:version:)}`; `SignupForm.problems: [Field: String]`; `SignInPrompt.require(_ action: @escaping @MainActor () -> Void)`, which runs the action at once when signed in, else after signing in.

- [ ] **Step 1: Write failing tests:** password under 12 characters, missing country, age and agreement each give one problem on their field; `TERMS_NOT_ACCEPTED` clears agreement, reloads versions and keeps typed fields; `Countries` codes equal the list parsed from `clients/web/src/features/auth/countries.ts`; `require` runs its action once after sign-in and never after Cancel.
- [ ] **Step 2:** Run core tests. Expected: fail.
- [ ] **Step 3: Implement.** Fields and wording follow `signup-page.tsx`, including "I confirm that I am at least 18 years old and eligible to use Product Exit." Terms and Privacy open inside the app. Use `.newPassword` and `.username` content types so iOS offers a strong password. Forgot password posts `/api/v1/auth/password-reset` and always shows the same "Check your email" result.
- [ ] **Step 4:** Core tests and app build pass.
- [ ] **Step 5:** Commit "iPhone app: create an account, log in, reset a password".

### Task 4: Email confirmation, updated terms, and links into the app

**Files:** Create `clients/web/public/.well-known/apple-app-site-association`, `MarketplaceCore/.../App/DeepLink.swift`, `ProductExit/Features/Auth/{ConfirmEmailView,VerifyBanner,UpdatedTermsView}.swift`, `ProductExit/ProductExit.entitlements`. Modify `clients/web/nginx.conf`, `Config/Base.xcconfig`, `App/ProductExitApp.swift`. Test `DeepLinkTests.swift`, `clients/web/src/nginx.test.ts`.

**Produces:** `enum DeepLink { case verifyEmail(token: String); init?(_ url: URL, host: String) }` (stage 2 adds listings and messages).

- [ ] **Step 1: Write failing tests:** only https on the configured host parses; a missing or empty token is nil; the association file is valid JSON served as `application/json` with no redirect, names `5HUWV9W4G7.com.productexit.app` and claims only `/verify-email`.
- [ ] **Step 2:** Run. Expected: fail.
- [ ] **Step 3: Implement.** Signed out: keep the token in memory, ask for sign-in, then confirm. `VERIFY_ACCOUNT_MISMATCH` shows the server's message and offers to switch account; `VERIFY_TOKEN_INVALID` offers Resend. The banner shows while `emailVerified` is false, with Resend, and re-reads the user when the app returns to the foreground. `EMAIL_NOT_VERIFIED` anywhere opens the same sheet; `TERMS_REACCEPTANCE_REQUIRED`, or a non-empty `/me/legal/pending` at sign-in, shows the updated-terms screen with "I agree" and "Sign out".
- [ ] **Step 4:** Tests and build pass. Universal Links can only be checked after the web change is live: note that in the README.
- [ ] **Step 5:** Commit "iPhone app: confirm an email address and accept updated terms".

### Task 5: Tab shell and Account area

**Files:** Modify `App/RootView.swift`, `Features/Account/AccountView.swift`. Create `MarketplaceCore/.../Account/{AccountAPI,ProfileDraft,NotificationSettings,DataExport}.swift`, `ProductExit/Features/Account/{EditProfileView,PhotoPicker,SecurityView,TwoFactorSetupView,ChangePasswordView,NotificationSettingsView,IdentityView,YourDataView,DeleteAccountView,HelpView}.swift`, `ProductExit/Shared/BrowserSheet.swift`. Test `MarketplaceCoreTests/Account/{ProfileDraftTests,AccountAPITests}.swift`.

**Consumes:** Tasks 1–4. **Produces:** tabs `browse, saved, inbox, deals, sell`; `AccountButton` for every tab's toolbar; `AccountAPI` over `/me`, `/me/avatar`, `/me/settings`, `/me/mfa*`, `/me/identity-verification*`, `/me/export*`, `/me/delete`; `BrowserSheet(url:allowedHosts:onClose:)`.

- [ ] **Step 1: Write failing tests:** the PATCH body holds only documented profile fields, and `currentPassword` only when the email changed; settings save all ten fields, keeping any this screen doesn't show; avatars are re-encoded as JPEG under 2 MB; an export answers building (202) or a file; deletion needs the password and the same typed confirmation as `account-data-page.tsx`; `BrowserSheet` refuses hosts other than `stripe.com` and its subdomains.
- [ ] **Step 2:** Run core tests. Expected: fail.
- [ ] **Step 3: Implement.** Deletion is two taps from the photo: Account > Delete account. It shows the server's blockers in full, says what is kept and for how long as the web does, and signs out when scheduled. Two-factor setup offers "Open in authenticator" (`otpauthUrl`) and Copy before the QR code, since the phone can't scan itself; recovery codes can be copied or shared. Identity opens Stripe in `BrowserSheet`, then posts `/refresh`. Help links `support@productexit.com`, guides and legal. Saved, Inbox, Deals and Sell keep an honest placeholder until their stage.
- [ ] **Step 4:** Tests and build pass.
- [ ] **Step 5:** Commit "iPhone app: new tabs and the whole account area".

### Task 6: Blocking on the server and website

**Files:** Create `server/migrations/096_user_blocks.sql`, `server/internal/{repos/blocks.go,service/blocks.go,httpserver/blocks.go}`, `clients/web/src/features/blocks/{api.ts,block-button.tsx,blocked-list.tsx}`. Modify `service/{messages,offers,counter,auctions,nda,dataroom,matching}.go`, `service/account.go` (export), `httpserver/server.go`, `openapi.yaml`, the web conversation and public profile pages, `security-page.tsx` (list). Test `service/blocks_test.go`, `features/blocks/blocks.test.tsx`.

**Produces:** table `user_blocks(blocker_id, blocked_id, created_at, PRIMARY KEY (blocker_id, blocked_id), CHECK (blocker_id <> blocked_id))`, both `ON DELETE CASCADE`, indexed on `blocked_id`; `repos.Blocked(ctx, db, a, b uuid.UUID) (bool, error)` (either direction); `requireNotBlocked(ctx, db, a, b) error`; `GET /api/v1/me/blocks` → `{blocks: [{userId, displayName, avatarUrl, createdAt}]}`, `PUT` and `DELETE /api/v1/me/blocks/{userId}` → 204, idempotent; conversation field `blockedByMe: boolean`.

- [ ] **Step 1: Write failing tests:** in both directions, `Inquire`, `Reply`, `MakeOffer`, `Counter`, `PlaceBidIn`, `NDAService.Sign` and `Ask` return 403 `USER_BLOCKED`, and write nothing; `Invite` skips a blocked pair; accept, decline and withdraw on a pending offer, and deal messages, still work; `blockedByMe` is false for the person who was blocked; blocking yourself is 400, an unknown user 404; unblocking restores contact; the export lists people you blocked, never who blocked you.
- [ ] **Step 2:** Run `make test-server`. Expected: fail.
- [ ] **Step 3: Implement.** Check inside each action's transaction after its existing locks, adding no new lock. Web: Block and Unblock on a conversation and a public profile with a confirmation stating what it does, and the list under Security.
- [ ] **Step 4:** Server, web tests and `npm run openapi:types` clean.
- [ ] **Step 5:** Add an `AGENTS.md` note: any new path where one member contacts another calls `requireNotBlocked`. Commit "Let people block each other".

### Task 7: Refuse objectionable text

**Files:** Create `server/internal/textfilter/{textfilter.go,terms.txt,textfilter_test.go}`. Modify `service/{messages,offers,counter,profile,studio,reviews,dataroom}.go`, `service/auth.go` (display name at signup), `openapi.yaml`. Test `service/textfilter_test.go`.

**Produces:** `textfilter.Objectionable(text string) bool`; `requireCleanText(fields ...string) error`.

- [ ] **Step 1: Write failing tests:** every listed term is refused alone, capitalised, next to punctuation, full-width and with zero-width characters inside; "Scunthorpe", "class", "assassin", "Dickens" and "analysis" pass; ordinary swearing passes; each covered entry point returns 400 `OBJECTIONABLE_CONTENT` and writes nothing; saving an unrelated field of a listing whose stored text predates the filter still works.
- [ ] **Step 2:** Run. Expected: fail.
- [ ] **Step 3: Implement.** NFKC, drop format characters, lower-case, split on non-letters, match whole words and listed phrases. Check only fields whose value changed. Errors never quote the text.
- [ ] **Step 4:** `go test -short ./...`, `make test-server` and lint pass; the dev seed loads.
- [ ] **Step 5:** Add an `AGENTS.md` note: new text shown to other people goes through `requireCleanText`. Commit "Refuse slurs, threats and sexual solicitation in public text and messages". **The owner reviews `terms.txt`.**

### Task 8: Blocking in the app, and a run on the phone

**Files:** Create `MarketplaceCore/.../Account/BlocksAPI.swift`, `ProductExit/Features/Account/BlockedPeopleView.swift`, `ProductExit/Shared/BlockAction.swift`. Modify `clients/mobile/ios/README.md`. Test `BlocksAPITests.swift`.

**Produces:** `BlocksAPI.{list, block(userID), unblock(userID)}`; `BlockAction(userID:name:)`, a menu item with confirmation that stage 2 puts on conversations and profiles.

- [ ] **Step 1: Write failing tests:** paths and methods; unblocking removes the row only after the server agrees; `USER_BLOCKED` shows the server's message.
- [ ] **Step 2:** Run. Expected: fail.
- [ ] **Step 3: Implement**, and update the README (tabs, what is real, no "Not built" step-up note).
- [ ] **Step 4:** All kit, core, server and web tests pass; Debug and Release compile; the admin app builds.
- [ ] **Step 5:** Install on the connected iPhone against `make dev`. Walk through: create an account, edit the profile and photo, turn two-factor on, change the password (stays signed in, asks for a code), unblock someone blocked on the website, schedule deletion, log back in to cancel it. Repeat the signup form with VoiceOver and the largest text size.
- [ ] **Step 6:** Commit "iPhone app: blocked people, and stage 1 checked on a phone".
