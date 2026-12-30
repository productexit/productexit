# ProductExitKit

What the two Product Exit iOS apps share: the API client, sign-in and session handling, push registration, money, and a
little UI.
Swift 6, iOS 18 (and macOS 15, only so the tests run without a device). No dependencies.

```sh
swift test
PE_LIVE_API=http://localhost:18080 swift test --filter LiveAPITests  # against a development API with the demo data
xcodebuild -scheme ProductExitKit -destination 'generic/platform=iOS' CODE_SIGNING_ALLOWED=NO build
```

## Wiring up an app

```swift
import ProductExitKit
import SwiftUI

@main
struct AdminApp: App {
    @State private var model = SessionModel(
        configuration: .fromMainBundle(),
        keychainService: "com.productexit.admin",
        rejecting: { $0.platformRole.isStaff ? nil : "This app is for Product Exit staff." }
    )

    var body: some Scene {
        WindowGroup {
            ZStack { // not Group: its .task would run again each time the phase changes
                switch model.phase {
                case .restoring: ProgressView("Loading")
                case .signedOut, .mfaRequired:
                    SignInView(model: model, title: "Product Exit Admin", subtitle: "For support and admin staff.")
                case .signedIn(let user): HomeView(model: model).id(user.id)
                case .offline(let message):
                    MessageView(title: "You're offline", message: message, systemImage: "wifi.slash", retry: model.restore)
                }
            }
            .tint(.brand)
            .task { await model.restore() }
        }
    }
}
```

A screen:

```swift
struct Queues: Decodable, Sendable { let openDisputes: Int }

struct HomeView: View {
    @State private var loader: Loader<Queues>

    init(model: SessionModel) {
        let client = model.client
        _loader = State(initialValue: Loader { try await client.get("/api/v1/admin/queues") })
    }

    var body: some View {
        LoadableView(loader.state, retry: loader.load) { queues in
            List { LabeledContent("Open disputes", value: "\(queues.openDisputes)") }
        }
        .refreshable { await loader.load() }
        .task { await loader.loadIfNeeded() }
    }
}
```

- `.id(user.id)` gives a different person fresh loaders.
- The model starts as `.restoring`, so call `restore()` even where signing in is optional. Requests made before it
  finishes, or while `.offline`, are anonymous.
- A reload that fails keeps the old content and sets `loader.reloadError`; show it.

### Info.plist

`PEAPIBaseURL` is the API's origin: scheme, host and port, no path. The app stops at launch if it is missing or invalid.

- Anything but https is refused, except, **in debug builds only**, http to `localhost`, a `.local` name, or a private
  address. On a phone `localhost` is the phone: use the Mac, such as `http://192.168.1.20:8080` or `http://my-mac.local:8080`.
- Local http also needs `NSAppTransportSecurity` / `NSAllowsLocalNetworking` = YES, and a real phone needs
  `NSLocalNetworkUsageDescription`. iOS asks once; until the person allows it, requests fail as if offline.
- In an `.xcconfig`, `//` starts a comment. Write `http:/$()/my-mac.local:8080`.

## Public API

| | |
|---|---|
| `SessionModel` | `@MainActor @Observable`. `phase`, `user`, `errorMessage`, `isWorking`, `client`, `restore()`, `signIn(email:password:)`, `submit(_: SecondFactor)`, `cancelMFA()`, `clearError()`, `signUp(_: Signup)`, `changePassword(current:new:)`, `refreshUser()`, `signOut()`, `reject(message:)` |
| `APIClient` | `get` / `post` / `put` / `patch` / `delete` (typed), `request`, `send` (no content), `data` (files), `upload` (forms with files) |
| `.stepUpPrompt(client:)` | On the signed-in root: asks for a fresh code on `MFA_STEP_UP_REQUIRED`, then sends the request again. It closes if they sign out or someone else signs in. Or set your own with `client.stepUp.setPrompt` (or `usePrompt`, from a view's `.task`) and `client.confirmStepUp`; its task is cancelled when it should close |
| `client.onRefusal { code, userID in }` | Hears of every refused request, for what the whole app handles in one place, such as `.emailNotVerified` |
| `APIError` | `.response(Response)`, `.network`, `.decoding`, `.invalidRequest`, `.storage`, `.sessionChanged`; and `status`, `code`, `message`, `missing`, `retryAfter`. Cancelled requests throw `CancellationError` |
| `APIErrorCode` | `.mfaRequired`, `.mfaStepUpRequired`, `.emailNotVerified`, `.rateLimited`…, or any string: `error.code == "PURCHASE_REQUIRED"` |
| `AuthSession` | The actor underneath. Apps need only `SessionModel` |
| `BotCheck`, `BotCheckView(check:client:action:)` | Cloudflare's bot check for a form of your own (`.signup`, `.valuation`, `.valuationReport`, `.newsletter`: the actions in `server/internal/turnstile`); `SignInView` has its own. `load` it, send `token` once `allowsSubmit()`, then `reset()` |
| `Money` | `Money(cents:currency:).formatted(trimZeroFraction:locale:)`, `.formattedApproximate()` for `displayPriceCents` |
| `ServerEnum` | `enum Status: String, ServerEnum { case open, closed, unknown }`: values it doesn't know become `.unknown` |
| `Loader`, `LoadableView`, `MessageView`, `SignInView` | Screens. `SignInView(…, email:footer:)` shares the typed email and adds links under the form |
| `LabeledField`, `SubmitButton`, `LinkButton`, `NoticeView`, `ProblemText` | Parts of a form |
| `SecondFactorForm` | Asks for an authenticator or recovery code. Send the `SecondFactor` it gives as `factor.fields` |
| `.brandHeader(suffix:trailing:)` | The logo bar above a tab's first screen, with a button at its end if you give one |
| `Color.brand`, `.brandFill`, `.brandPressed`, `.brandInk`, `.brandTint`, `.buttonStyle(.brand)` | Look |

Paths are plain and unencoded (`"/api/v1/listings/\(id)"`); query items are separate and may repeat. Dates decode with
or without fractional seconds. The server refuses unknown JSON fields, so send only the ones it documents.

## Session rules

In `AuthSession`, whose comment explains how they hold across awaits. Don't work around them:

- The access token is in memory. The refresh token is in the Keychain, filed by API origin, and goes only to
  `/api/v1/auth/*`, with one exception: `POST /api/v1/me/password`, because the server ends every session but the one
  whose cookie comes with the change. `APIClient` refuses the paths that carry or write it.
- Requests that carry or write it run one at a time, and finish even if the caller is cancelled. Each new token is saved before
  it is used. Concurrent 401s share one refresh.
- Only a 401 or 403 from refresh, `ACCOUNT_SUSPENDED`, or signing out ends the session. Being offline never does.
- A password change refreshes first, so the token it sends is the live one. If it was sent and the
  answer is lost or unclear, it throws `PasswordChangeUnconfirmed`: the person stays signed in, but the password may
  have changed, so show its `message`. An `APIError`, `.network` included, means the password didn't change.
- A sign-in or sign-out beats a refresh in flight, and no request is ever retried as a different person.

iOS keeps Keychain items when an app is deleted, so reinstalling can restore a sign-in.
