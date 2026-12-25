# Marketplace Android 1.0 Implementation Plan

> **For agentic workers:** one task per agent, each in its own git worktree; the lead merges. Steps use checkboxes.

**Goal:** the iPhone 1.0 buyer app, native on Android, ready to submit to Google Play.
**Architecture:** one `app` module. The lead builds the foundations (routes, link map, session, API client, shared UI); four
feature packages then grow side by side, each with its own module class, nav graph and tests.
**Tech stack:** Kotlin, Compose, Material 3, Navigation, OkHttp, kotlinx.serialization, Coil, Custom Tabs.
**Spec:** `docs/superpowers/specs/2026-12-25-marketplace-android-1.0-design.md`

## Global constraints

- The Swift source is the reference: port its rules, wording and test cases, not its structure. Contract: `server/api/openapi.yaml`.
- Money is `Long` cents plus currency. Unknown enum values decode to `Unknown`. Dates use `InstantSerializer`.
- Logic lives in plain Kotlin or ViewModels and is unit tested on the JVM; composables hold no rules.
- Path segments from links or the server go through `segment()`. Never log requests, replies or tokens.
- Secrets (passwords, codes, email tokens) never enter `rememberSaveable` or saved state.
- An agent edits only its own packages. A foundation change goes in its report, or is small and additive.
- No text says something is "coming soon" or "not built yet"; nothing leads to a purchase.
- Every screen: loading, empty, error with retry; pull to refresh on lists; TalkBack labels; dark mode; 200 % font.

## Review focus

1. Double tap on Send, Offer, Bid or Sign: one request.
2. Answer lost after an offer, bid or signature: say it may have worked and re-read, never resend by itself.
3. Another person signs in: nothing of the first one's stays on screen or on disk.
4. Process death in a long form: typed text that isn't secret comes back.
5. A listing removed while open: its page says so, no crash or blank screen.

## Tasks

- [ ] **0. Foundations (lead).** Routes, `AppLink`, tabs, `Core`, step-up, bot check, sign-up and password change in
  `SessionRepository`, uploads and files in `ApiClient`, shared UI, stub graph and module per feature. `testDebugUnitTest` passes.
- [ ] **1. Account and getting in** (`feature/account`, `feature/auth`). Swift: `MarketplaceCore/Account`, `Features/Account`, `Features/Auth`.
- [ ] **2. Browse and Saved** (`feature/browse`, `feature/saved`). Swift: `Browse`, `Saved`.
- [ ] **3. Listing and Offers** (`feature/listing`, `feature/offers`). Swift: `Listing`, `Offers`, `Features/Listing`, `Features/Deals`.
- [ ] **4. Inbox, blocking and public pages** (`feature/inbox`, `feature/blocks`, `feature/pages`). Swift: `Messages`, `Notifications/Activity`, `Public`, `Blocking`.
  Tasks 1-4 each end with: unit tests for every ported rule, `testDebugUnitTest lintDebug` passing, one or more commits.
- [ ] **5. Parity test (lead).** `ParityTest` ports `ParityTests.swift`: every buyer endpoint in `openapi.yaml` is called or on a list with a reason.
- [ ] **6. Emulator pass (lead).** Seeded API; sign up, sign in, browse, filter, NDA, offer, bid, message with a file, watch,
  saved search, profile edit, delete-account screen; back, rotation, dark mode, 200 % font. Fix what breaks.
- [ ] **7. Release.** Upload key outside git, `bundleRelease` against `https://productexit.com`, install the release build and
  browse live, `assetlinks.json` and nginx location, privacy policy draft migration, README.
- [ ] **8. Play Console.** App, declarations, listing, graphics, countries, release with the bundle. Stop before "Send for review".
