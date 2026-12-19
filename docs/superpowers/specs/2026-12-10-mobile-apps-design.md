# Mobile apps: scaffold design

Two products, fully native (decided with the user):

| App | Who | Path | Stack |
|---|---|---|---|
| Admin | support and admin staff, iOS only | `clients/admin-ios` | SwiftUI |
| Marketplace, iOS | buyers and sellers | `clients/mobile/ios` | SwiftUI |
| Marketplace, Android | buyers and sellers | `clients/mobile/android` | Kotlin, Jetpack Compose |
| Shared Apple code | both iOS apps | `clients/shared/ProductExitKit` | local Swift package |

**Goal:** each app builds, its tests pass, and the next developer can add a screen by
copying an existing one. **Non-goals:** feature parity with the web, server changes,
push notifications, signup, store release, CI, Universal/App Links.

Approaches considered: SwiftUI + Expo (recommended, one language short of sharing code),
Expo for both, and fully native. The user picked fully native: best native feel, at the
cost of building each buyer/seller feature twice.

## Scope of each scaffold

- Sign-in: email + password, then the two-factor step (code or recovery code); session
  restore at launch; sign out.
- Tab navigation. Tabs without a real screen show a clear "not built yet" placeholder.
  - Admin: Home (queue counts, real), Users, Listings, Disputes, Account. Only
    `platformRole` `support`/`admin` may enter; anyone else is told so and signed out.
    A `403 MFA_REQUIRED` from an admin route shows "turn on two-factor on the web".
    (Staff routes such as `/admin/queues` check only the role; `requireAdmin` routes,
    including `/admin/users`, need two-factor and refuse support staff.)
  - Marketplace: Browse (real, `GET /api/v1/listings`, **works signed out**), Watchlist,
    Messages, Studio, Account. Sign-in is asked for only on the other tabs.
- Real screens have loading, empty, error-with-retry and pull-to-refresh states.
- Unit tests for the API client, session and money; a README with commands.

## API contract (read from the server code on 2026-12-10)

Source of truth: `server/api/openapi.yaml`, `clients/web/src/lib/api.ts`, `server/internal/httpserver/auth.go`.

- `POST /api/v1/auth/login` `{email,password}` → session, or
  `{mfaRequired:true, mfaToken, mfaExpiresAt}`. Then `POST /api/v1/auth/login/mfa`
  `{mfaToken, code}` or `{mfaToken, recoveryCode}` → session.
- Session body: `{user, accessToken, accessTokenExpiresAt}`. Dates are RFC 3339 **with
  optional fractional seconds**.
- The refresh token is **never in the body**: it is the cookie `bts_refresh`, path
  `/api/v1/auth`, HttpOnly. `POST /api/v1/auth/refresh` and `/logout` read it.
- Errors: `{error:{code,message,missing?}}`; `429` also has `Retry-After`.

Rules every client must follow:

1. Access token in memory only. Turn off the HTTP stack's own cookie handling, read
   `bts_refresh` from `Set-Cookie` on auth responses, and keep it in the Keychain
   (`AfterFirstUnlockThisDeviceOnly`) / encrypted with an Android Keystore key and
   excluded from backup. Send it **only** to `/api/v1/auth/*` on the configured API host.
   Never log either token.
2. **Rotation:** every refresh rotates the token, and replaying an old one revokes every
   session. Save the new token before doing anything else; requests that write the cookie
   (login, mfa, refresh, logout) run one at a time; concurrent 401s share one refresh.
   A refresh that fails with a network error or 5xx is retried once after 500 ms with the
   same token (the server allows reuse for 30 s).
3. Clear the stored session only on 401/403 from refresh, on sign-out, or on
   `ACCOUNT_SUSPENDED`. Never on a network error or 5xx: an offline launch must not sign out.
4. A 401 on a normal request refreshes once and retries once, and never as a different user.
   A sign-out or sign-in during an in-flight refresh wins over that refresh's answer.
5. Money is integer cents (`Int64`/`Long`) plus a currency code; never floating point.
   `displayPriceCents` is approximate and shown as such.
6. Unknown enum values from the server must decode, not crash.
7. Nothing is hidden or decided on the client that the server enforces (NDA masking, roles).

**Known gap:** production checks a Cloudflare Turnstile token on login (503 when the secret
is unset), and a native app can't make one, so sign-in works against dev only until the
server gets a mobile path. Likewise `403 MFA_STEP_UP_REQUIRED` is surfaced as an error
with a typed case, but the step-up prompt is not built.

## Look

Brand `#5b2fe0` (pressed `#4c22c9`), ink `#16141f`, tint background `#f4f1ff`. System font,
Dynamic Type / font scaling, dark mode, accessibility labels, 44 pt / 48 dp targets.
App icon from `clients/web/public/icon-512.png` / `brand/app-icon.svg`.

## Config

**iOS runs on a physical iPhone, never a simulator** (user's decision). Unit tests live in
ProductExitKit and run with `swift test` on the Mac; apps are checked with
`-destination 'generic/platform=iOS'` and run on the plugged-in device. On a phone
`localhost` is the phone, so the iOS debug API base is the Mac's LAN address, set with the
signing team in a git-ignored `Local.xcconfig` (an example file is committed).

Bundle ids: `com.productexit.admin`, `com.productexit.app` (both platforms).
Debug API base: iOS from `Local.xcconfig`; Android emulator `http://10.0.2.2:8080`, cleartext
allowed in debug only and only for local hosts. The release base URL is a build setting with
no invented default: a release build without it fails. No third-party iOS dependencies.
Demo login: `priya@productexit.invalid` / `productexit-demo` (also the dev admin).
