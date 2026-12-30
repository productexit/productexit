# Admin push notifications Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Push signups, new listings, flags and money to the admin iPhone app.

**Architecture:** Services queue one `staff_alerts` row per eligible staff member inside the event's transaction. The `push_sender` loop deletes and sends them through the existing per-device code, with the admin app's topic. The admin app reuses `PushRegistration`, moved to ProductExitKit.

**Tech Stack:** Go, Postgres, APNs, Swift 6 / SwiftUI.

**Spec:** `docs/superpowers/specs/2026-12-29-admin-push-notifications-design.md`

## Global Constraints

- Migration is `109_staff_alerts.sql`; never edit an applied one.
- `PUT /me/push-devices` without `app` means `marketplace` (installed apps). A missing field in `PUT /me/staff-alerts` means unchanged.
- Money through `moneyIn`. No names, emails or tokens in alerts or logs.
- MarketplaceCore's existing push tests pass with no change but imports.
- No new dependencies.

## Review Focus

- The same person has both apps: a staff alert reaches only the admin one, a marketplace notification only the marketplace one (Task 1).
- Demoted to support, or two-factor turned off, between queueing and sending: nothing is sent (Task 1).
- A free (100% off) purchase: no "$0" alert, but a new Pro subscriber still counts (Task 2).
- Stripe sends the same invoice twice: one renewal alert (Task 2).
- A tap while the app is closed opens the right screen after sign-in is restored; a support account tapping a Revenue link lands on Inbox (Task 4).

### Task 1: Queue, settings and sender

**Files:** Create `server/migrations/109_staff_alerts.sql`, `server/internal/repos/staff_alerts.go`, `server/internal/service/staff_alerts.go`, `staff_alerts_test.go`. Modify `repos/push.go`, `service/push.go`, `apns/apns.go`, `integrations/integrations.go`, `httpserver/push.go`, `api/openapi.yaml`.

**Produces:** `repos.QueueStaffAlert(ctx, db, repos.StaffAlert{Kind, Title, Link}) error`; kinds `AlertSignup|AlertListing|AlertFlag|AlertRevenue`; `PushService.RegisterFor(ctx, userID, token, environment, app)`; `PushService.StaffAlerts` / `SetStaffAlerts`; `apns.Device.Topic`.

- [ ] Tests: `TestStaffAlertsReachOnlyTheAdminApp`, `TestStaffAlertRecipients` (support gets no revenue; a switch off, no two-factor, demoted or suspended after queueing: nothing), `TestStaffAlertsGroup` (two flags on one listing → "Listing flagged for 2 reasons"; 5 signups → "5 new users signed up"), `TestStaffAlertsAreSentOnceAndExpire`, `TestStaffAlertEndpoints` (non-staff 403, partial PUT keeps the rest, `app: admin` by a member 403).
- [ ] Run, see them fail; implement; run, see them pass, with the old push tests; commit.

### Task 2: The events

**Files:** Modify `service/auth.go`, `watch.go`, `billing.go`, `escrow.go`, `repos/admin_listings.go` callers. Test `service/staff_alert_events_test.go`.

**Produces:** `alertSignup`, `alertListingLive`, `flagListing` (wraps `InsertListingFlag`), `alertPurchase`, `alertRenewal`, `alertSuccessFee`.

- [ ] Tests, with exact titles from the spec: signup; publish with and without an NDA hiding the name; a repeated flag alerts once; one-time, Pro, free and renewal payments; success fee from `collectedFeeSQL`.
- [ ] Fail, implement, pass, commit. Then the whole server suite and lint; regenerate web types.

### Task 3: Shared push code

**Files:** Create `ProductExitKit/Push/PushRegistration.swift`, `Push/PushDelegate.swift`. Reduce MarketplaceCore's `PushRegistration.swift` to what needs `AppLink`; delete the marketplace app's copies.

**Produces:** `PushRegistration(…, app: PushApp = .marketplace)`, `takePush() -> PushTap??`-free API `openTap() -> PushArrival?` (`link: String?`, `id: String?`, both nil when it isn't theirs), `PushEnvironment.ofProfile(_ data: Data?)`.

- [ ] Tests: the admin app sends `"app": "admin"`, the marketplace sends no `app`; a development profile is sandbox, none is production.
- [ ] Fail, implement, pass; MarketplaceCore tests pass; both apps compile; commit.

### Task 4: Admin app

**Files:** Create `AdminCore/StaffAlerts.swift`, `ProductExitAdmin/Features/Account/AlertsCard.swift`, `ProductExitAdmin/ProductExitAdmin.entitlements`. Modify `AdminRoute.swift`, app entry, `RootView`, `MainTabs`, `AccountView`, project, READMEs, `AGENTS.md`, both parity lists.

**Produces:** `AdminRoute(alertLink:role:)`: `/admin/users/{id}`, `/admin/listings/{id}`, `/admin/billing`, else nil (Inbox).

- [ ] Tests for the links, the settings bodies and support's hidden Money switch.
- [ ] Fail, implement, pass, compile, commit.

### Task 5: Prove it

- [ ] Full server suite, lint, web types and tests, Swift tests for all three packages, Android parity test.
- [ ] Install on the owner's phone and send a real push if the credentials allow; fresh review of the branch; pull request.
