# Product Exit Admin

The iOS app (iPhone and iPad, iOS 18) for support and admin staff. SwiftUI, Swift 6, no third-party dependencies.

Home, Users and Listings (read-only lists) are real. Disputes is a placeholder. The API client, sign-in and shared UI come from
[ProductExitKit](../shared/ProductExitKit/README.md).

## Set up

It runs on a real iPhone; the project offers no simulators. Built with Xcode 27.2.

1. **Server.** Run `make dev` at the repo root of the Mac, and let the macOS firewall accept incoming connections.
2. **Config.** From this folder, make your own copy (git-ignored) and fill in both values, as its comments explain:

   ```sh
   cp Config/Local.xcconfig.example Config/Local.xcconfig
   ```

   Keep the `$()` in `http:/$()/your-mac.local:8080`: in an xcconfig, `//` starts a comment.
3. **Phone.** Put it on the same Wi-Fi as the Mac, plug it in and trust the Mac. Turn on
   Settings > Privacy & Security > Developer Mode, which restarts the phone.
4. **Run.** Open `ProductExitAdmin.xcodeproj`, choose the phone, and press Run. With a free Apple account, also trust
   yourself under Settings > General > VPN & Device Management.
5. **Local network.** Allow it when the app asks. If you refused, turn it on in Settings > Apps > PE Admin.

Sign in as `priya@productexit.invalid` / `productexit-demo`, the dev admin. Turn on two-factor for her on the web first
(http://localhost:5173, account security): the server refuses admin-only routes without it, with `MFA_REQUIRED`.

| Problem | Likely cause |
|---|---|
| "You're offline" or "Couldn't reach Product Exit" | Wrong address, different Wi-Fi, or local network access refused. Open `http://your-mac.local:8080/health/ready` in Safari on the phone |
| "This app is for Product Exit staff" | The account isn't support or admin |
| The app stops at launch | `PE_DEBUG_API_BASE_URL` isn't a local address. The Xcode console says why |

## Commands

From this folder:

```sh
# Tests, on the Mac
(cd AdminCore && swift test)

# Check that it compiles, without signing (needs Local.xcconfig for the address)
xcodebuild -project ProductExitAdmin.xcodeproj -scheme ProductExitAdmin -configuration Debug \
  -destination 'generic/platform=iOS' -derivedDataPath build CODE_SIGNING_ALLOWED=NO build

# Build, install and launch on the phone, after running once from Xcode to set up signing
xcodebuild -project ProductExitAdmin.xcodeproj -scheme ProductExitAdmin -configuration Debug \
  -destination 'generic/platform=iOS' -derivedDataPath build build
xcrun devicectl list devices
xcrun devicectl device install app --device <name or id> build/Build/Products/Debug-iphoneos/ProductExitAdmin.app
xcrun devicectl device process launch --console --device <name or id> com.productexit.admin
```

A release build needs the production address: https, host only. Set `PE_API_BASE_URL` in `Config/Release.xcconfig`, or
add `PE_API_BASE_URL=https://example.com` to the command. Without one the build fails
(`Scripts/check-api-url.sh`). Plain http works in debug builds only.

Against production the sign-in form also shows Cloudflare's bot check (Turnstile), in a small web view under the
API's own origin.

## Layout

| | |
|---|---|
| `ProductExitAdmin/App` | Entry point, signed-in or not, tabs |
| `ProductExitAdmin/Features/<domain>` | Screens, one folder per domain |
| `ProductExitAdmin/Shared` | Views used by several features |
| `AdminCore` | Models and rules, in a package so `swift test` covers them on the Mac |
| `Config` | Build settings, and one Info.plist per configuration |

Xcode picks up new files in `ProductExitAdmin` by itself.

## Add a screen

1. In `AdminCore/Sources/AdminCore`, add a model like `StaffQueues.swift`. Check it against `server/api/openapi.yaml`,
   decode dates with `APIJSON`, and use `ServerEnum` for statuses. Test it.
2. Copy `Features/Home/HomeView.swift` into the feature's folder and change the path, the model and the list. Keep
   `StaffResult`, which explains `MFA_REQUIRED`, and the error, refresh and retry handling.
3. Pass it `model.client` from `App/MainTabs.swift`, or push it from another screen's `NavigationStack`.

Some routes are for admins only (`requireAdmin` in `server/internal/httpserver/server.go`). The server enforces it;
the app shows its message.
