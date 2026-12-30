# Product Exit Admin

The iOS app (iPhone and iPad, iOS 18) for support and admin staff. SwiftUI, Swift 6, no third-party dependencies.

It does everything the web admin portal (`/admin`) does, in four tabs:

- **Inbox:** everything waiting for staff, oldest first.
- **Search:** accounts and listings from one box.
- **Browse:** every section of the portal, under the web's group names. Touch and hold one to pin it.
- **Account:** profile, push alerts and sign-out.

Support staff see only what they may open; the server enforces it. The API client, sign-in, the two-factor prompt and
shared UI come from [ProductExitKit](../shared/ProductExitKit/README.md).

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
(http://localhost:5173, account security): the server refuses every staff route without it, with `MFA_REQUIRED`.

| Problem | Likely cause |
|---|---|
| "You're offline" or "Couldn't reach Product Exit" | Wrong address, different Wi-Fi, or local network access refused. Open `http://your-mac.local:8080/health/ready` in Safari on the phone |
| "This app is for Product Exit staff" | The account isn't support or admin |
| The app stops at launch | `PE_DEBUG_API_BASE_URL` isn't a local address. The Xcode console says why |

## Push alerts

The server pushes signups, new listings, flags and (admins only) money; see "Staff alerts" in `AGENTS.md`. Account >
Alerts asks iOS for permission and has a switch for each. A tap opens the account, the listing or Revenue on top of the
Inbox (`AdminRoute(alertLink:role:)`).

- The rules for the device token are `PushRegistration`'s, in ProductExitKit.
- An app installed from Xcode gets Apple's **sandbox** tokens, in Release builds too, so the app reads which from its own
  provisioning profile (`PushEnvironment.ofThisInstall`).
- Signing needs Push Notifications on the App ID `com.productexit.admin`. Xcode's automatic signing turns it on with
  `-allowProvisioningUpdates`; a free Apple account can't have it.
- The server needs `APNS_KEY_ID`, `APNS_TEAM_ID` and `APNS_PRIVATE_KEY` in Integrations, the ones the marketplace app uses.
  The key must be from the team that signs this app, cover all its topics, and work for
  sandbox as well as production (the portal's key list shows both). "Product Exit Push" does.

## Commands

From this folder:

```sh
# Tests, on the Mac
(cd AdminCore && swift test)

# The same in an optimised build, as the phone gets from -configuration Release. Run it before installing one:
# the optimiser has broken code that passes above.
(cd AdminCore && swift test -c release -Xswiftc -enable-testing)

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

A release build (`-configuration Release`) talks to the live site, `https://productexit.com`, set as `PE_API_BASE_URL` in
`Config/Release.xcconfig`. **What you do in it is real.** It must be https and host only (`Scripts/check-api-url.sh`); plain
http works in debug builds only.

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

1. In `AdminCore/Sources/AdminCore`, add the model and an `...API` enum of calls, like `Categories.swift`. Check them against
   `server/api/openapi.yaml`, use `ServerEnum` for statuses, and test the request bodies: the server refuses unknown fields.
2. Add an `AdminSection` (a section in Browse) or an `AdminRoute` (a detail screen), and its case in `App/Destination.swift`.
3. Build the screen from the pieces in `Shared`:

   | | |
   |---|---|
   | `LoadedScreen` | Loads one thing, with errors, two-factor and pull to refresh |
   | `LoadedList`, `StaffListScreen` | Lists the server sends whole, and a page at a time |
   | `Confirmation` + `.confirmation(_:reload:)` | Asks before a change, with a reason or options. Every change that affects somebody uses it |
   | `EditorScreen` | A form. What was typed survives a failed save, and closing asks first |
   | `ActionItem` + `.actionBar(_:)` | The main action at the bottom, the rest in a menu |

   They all send through `ActionRunner`, which never sends twice and says when a change may have gone through.
4. Add the calls to `EveryCall.swift` in the tests.

`ParityTests` fails when an admin endpoint in `openapi.yaml` isn't called by the app. Add the screen, or, if the web has none
either, the exclusion.

## Check against a real server

The tests use made-up answers. `LiveTests` reads everything from a running development server instead, and with
`PE_LIVE_WRITE=1` also makes every change, **which wrecks that database, so use a throwaway one**:

```sh
PE_LIVE_API=http://localhost:8080 PE_LIVE_EMAIL=priya@productexit.invalid PE_LIVE_PASSWORD=productexit-demo \
  PE_LIVE_CODE=<current code> swift test --package-path AdminCore --filter LiveTests
```
