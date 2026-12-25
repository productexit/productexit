# Product Exit for Android

The marketplace app for buyers: Kotlin and Jetpack Compose, one `app` module. It
does what the iPhone app (`clients/mobile/ios`) does, except push notifications.
Selling and deal rooms are on the website.

The rules the app must follow are in
[`docs/superpowers/specs/2026-12-10-mobile-apps-design.md`](../../../docs/superpowers/specs/2026-12-10-mobile-apps-design.md).

## You need

- JDK 17 or newer (21 is what it was built with).
- The Android SDK with **platform 37.1** and **build-tools 36.0.0** or newer.
  Point to it with `ANDROID_HOME`, or a `local.properties` holding
  `sdk.dir=/Users/you/Library/Android/sdk` (not committed; Android Studio writes it).

Gradle comes from `./gradlew`. Versions are in `gradle/libs.versions.toml`.

## Commands

| Task | Command |
|---|---|
| Unit tests | `./gradlew testDebugUnitTest` |
| Lint | `./gradlew lintDebug` (report in `app/build/reports/`) |
| Debug APK | `./gradlew assembleDebug` |
| Install on an emulator or phone | `./gradlew installDebug` |
| Release APK, unsigned | `./gradlew assembleRelease -Pproductexit.apiBaseUrl=https://…` |

A release build fails without `productexit.apiBaseUrl`, and when it isn't an https
origin.

## Release

1. Raise `versionCode` (every upload to Google Play needs a new one) and `versionName`
   in `app/build.gradle.kts`.
2. Build the signed bundle:

   ```bash
   ./gradlew bundleRelease -Pproductexit.apiBaseUrl=https://productexit.com -Pproductexit.signing=/path/to/upload.properties
   ```

   It is written to `app/build/outputs/bundle/release/`.
3. Upload it in Play Console, under Product Exit > Production.

`upload.properties` and the upload key it names are kept **outside the repository**:
never commit either. Google Play holds the key that signs what people install, so a
lost upload key can be replaced by asking Google, in Play Console under App signing.

Links to `productexit.com` open the app only while
`clients/web/public/.well-known/assetlinks.json` names the package and the SHA-256 of
**Google's** signing keys (Play Console > App signing), not the upload key's. There are
three: current, post-quantum and previous. List all of them, because which one a phone
sees depends on its Android version, and the snippet on that page holds only one.

The store graphics are in `store/`.

## Running against the dev API

Run `make dev` at the repo root. Sign in as `priya@productexit.invalid` with
`productexit-demo`.

- **Emulator:** nothing to do. The debug app calls `http://10.0.2.2:8080`, which is
  your machine.
- **Phone over USB:** `adb reverse tcp:8080 tcp:8080`, then
  `./gradlew installDebug -Pproductexit.debugApiBaseUrl=http://localhost:8080`.

Debug builds allow plain http to `10.0.2.2`, `localhost` and `127.0.0.1` only.

## Where things are

```
app/src/main/kotlin/com/productexit/app/
  AppContainer.kt     everything that lives as long as the app, wired by hand
  core/net/           HttpTransport (one host, no cookies), ApiClient, ApiException, JSON rules
  core/session/       SessionRepository (sign-in, refresh, sign-out), token storage
  core/Money.kt       cents to text
  model/              what the API returns
  feature/<name>/     a screen and its ViewModel
  ui/                 AppNavigation, theme
```

## Adding a screen

Copy `feature/browse`.

1. **Model:** add the fields you need to `model/`, from `server/api/openapi.yaml`. Use
   `InstantSerializer` for dates, `Long` for cents, and a `WireEnumSerializer` for enums,
   so a value the app doesn't know becomes `Unknown` instead of a crash.
2. **Repository:** `api.get<T>("/api/v1/…")` or `api.post`, and add it to `AppContainer`.
   Calls need a sign-in unless you pass `Access.Public`.
3. **ViewModel:** a `StateFlow` of one state class. Catch `ApiException` and show
   `userMessage()`. Key anything personal on who is signed in, as `BrowseViewModel` does.
4. **Screen:** start with `TitledScreen`; wrap it in `SignInRequired` if it needs a sign-in.
   Use `Loading` and `Message` for the loading, empty and error states.
5. **Route:** in `ui/AppNavigation.kt`, add a `@Serializable` route and a `composable`,
   or swap out a `PlaceholderTab`.

## Careful with

- **The refresh token.** The server replaces it on every use and signs the person out
  everywhere if an old one comes back. Only `SessionRepository` may touch it, and it goes
  only to `/api/v1/auth/*`.
- **Changing the password** (`POST /api/v1/me/password`) ends every session except the one
  whose refresh cookie comes with the request. The app doesn't send one there, so it ends
  the app's too: work that out before building the screen.
- **Logging.** Never log requests, replies or parser errors: they hold tokens.
- **Saved state.** `rememberSaveable` writes to disk, so keep passwords and codes out of it.
- **`targetSdk` is 36.** 37 puts the local network behind a permission, which would cut
  the debug app off from the dev API until it asks for it.
