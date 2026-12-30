# Product Exit for iOS

The marketplace app, for buyers. SwiftUI, Swift 6, iOS 18, iPhone and iPad, no third-party code.

| | In the app now | For the rest |
|---|---|---|
| **Browse** | Real, and works signed out: search, filters and sorting (removable chips under the search field), stage tabs, the result total, categories with their own pages, and the featured strip; each listing's whole page to read: figures, MRR chart, photos, links, tech, seller, share and report; signing its NDA, and its data room; the watch heart, on every listing card too (Browse, category pages, the featured strip, invitations); "Save this search" once something narrows the results, "Get listing alerts" while nothing is for sale, and on every category page ("Alert me about …" while it is empty); making an offer or buying at the asking price, and answering the seller's counter; bidding on an auction | |
| **Inbox** | Real: messages about listings, with files, likes, reporting and blocking. "Message the seller" on a listing opens `AskSellerSheet`. Activity: the website's notifications, read when opened, with Mark all read. The tab's badge, like the app icon's, is the larger of unread conversations and unread activity: a message counts once, and an unread conversation always shows | |
| **Push** | Real: alerts with a fixed title (never what anyone wrote), the app icon's badge, taps that open the notification's page | |
| **Saved** | Real: Watching (sold and withdrawn listings stay, labelled), Searches (open one in Browse, rename, change alerts, delete; "Your saved searches" after saving one opens it) and Invitations (say why one isn't for you; its link opens the buyer profile). Invitations are also linked from the buyer profile | |
| **Offers** (the Deals tab until stage 3) | Real: every negotiation, newest first, with its history; withdraw, accept, counter back or decline | Deal rooms: accepting opens `ComingNotice` for `/deals/<id>` |
| **Account**, behind the photo at the top of every tab | Real: profile, photo, email, identity, buyer profile and proof of funds, password, two-factor, blocked people, emails and currency, a copy of their data, deletion, help and legal | |
| **Getting in** | Real: signup, login, password reset, confirming an email address, agreeing to updated terms | The link in a reset email opens the website |

People can be unblocked in Account, and blocked from a public profile or a conversation's "More" menu (`BlockAction`).

It runs on a real iPhone, never a simulator, so only devices are offered as destinations.

## First run on your phone

1. **Your settings.** `Config/Local.xcconfig` is yours alone; git ignores it.

   ```sh
   cd clients/mobile/ios
   cp Config/Local.xcconfig.example Config/Local.xcconfig
   ```

   - `DEVELOPMENT_TEAM`: your 10-character team id. It must be allowed to register `com.productexit.app`.
   - `PE_DEBUG_API_BASE_URL`: the API on this Mac. Use its name (`scutil --get LocalHostName`, plus `.local`) or
     its address (`ipconfig getifaddr en0`), because on a phone `localhost` is the phone. `//` starts a comment in
     an `.xcconfig`, so write `http:/$()/my-mac.local:8080`.

2. **The phone.** Plug it in, trust the Mac, and turn on Settings > Privacy & Security > Developer Mode.
   Put it on the same Wi-Fi as the Mac.
3. **The server.** Run `make dev` at the repository root. Check it from the phone's Safari:
   `http://my-mac.local:8080/api/v1/listings` should show JSON.
4. **Run.** Open `ProductExit.xcodeproj`, choose your phone, press Run. Allow local network access when asked; if
   you missed it, it's in Settings > Privacy & Security > Local Network.

Demo sign-in: `priya@productexit.invalid` / `productexit-demo`. Against production the login and signup forms also
show Cloudflare's bot check (Turnstile), in a small web view under the API's own origin.

## Commands

| Task | Command (in `clients/mobile/ios`) |
|---|---|
| Tests, on the Mac | `cd MarketplaceCore && swift test` |
| Compile only (needs no team) | `xcodebuild -project ProductExit.xcodeproj -scheme ProductExit -destination 'generic/platform=iOS' CODE_SIGNING_ALLOWED=NO build` |
| Compile Release | the same, with `-configuration Release`. It talks to the live site, `https://productexit.com` (`Config/Release.xcconfig`), so **what you do in it is real**; add `PE_RELEASE_API_BASE_URL=https://example.com` for another server |

Without `Local.xcconfig`, add `PE_DEBUG_API_BASE_URL=http://my-mac.local:8080` to compile. A build whose address is
missing or can't work stops with an explanation; for Release that means anything but `https://` and a host name, with no
port or trailing slash.

To run from the command line, find the phone with `xcrun devicectl list devices`, then:

```sh
PHONE=<identifier>
xcodebuild -project ProductExit.xcodeproj -scheme ProductExit -destination "id=$PHONE" \
  -derivedDataPath .build/xcode -allowProvisioningUpdates build
xcrun devicectl device install app --device "$PHONE" .build/xcode/Build/Products/Debug-iphoneos/ProductExit.app
xcrun devicectl device process launch --console --device "$PHONE" com.productexit.app
```

`-allowProvisioningUpdates` lets Xcode register the app and the phone with your team.

## Layout

```
Config/                    build settings, Info.plist keys, the API address check
ProductExit/               the app; Xcode picks up new files here by itself
  App/                     launch and tabs
  Shared/                  SignedInContent (asks for sign-in), ComingNotice, FormScreen, SearchPicker,
                           BrowserSheet, ShareSheet, BlockAction, and covers for secrets
  Features/<domain>/       one folder per domain
MarketplaceCore/           models and logic with no UI, tested on the Mac; a folder per domain
../../shared/ProductExitKit  API client, session, sign-in form, money, brand; shared with the admin app
```

Debug and Release have separate Info.plists because only Debug may use plain http, and only on the local network.

[docs/phone-checklist.md](docs/phone-checklist.md) is what to try on a phone before calling stage 1 done, and
[docs/phone-checklist-stage-2.md](docs/phone-checklist-stage-2.md) the same for buying (stage 2): nothing about how the
app looks, sounds or moves has a test.

## Parity with the website

`ParityTests` (MarketplaceCoreTests/App) reads `server/api/openapi.yaml` and fails when an endpoint a buyer can reach
(anything but admin, webhooks, Studio and deal rooms) is neither called from MarketplaceCore or ProductExitKit nor on its
`notCalled` list, each with a reason and the stage it belongs to: deal rooms and GitHub handover are stage 3, Studio and
selling stage 4, billing, background checks, paid add-ons, referrals and Pro teams stage 5; crawler, browser and email
pages stay on the website, and images are loaded from the addresses answers carry. A path built from parts goes in
`builtFromParts`. It matches paths; a called path with several methods also needs each method's call in `methodCalls`. A new endpoint for buyers therefore needs a call in the app or a line
there, and the list fails when it goes stale. The same file checks that nothing on screen
says it is still to come, which App Review refuses.

Also not in the app, by choice: the website's launch waitlist (shown instead of the marketplace while `waitlist_mode` is
on), and the password reset, newsletter confirmation and unsubscribe pages that emails link to.

## Version 1.0 is for buyers

Selling (Studio) and deal rooms are on the website and the app doesn't promise them: there is no Sell tab, and
`ComingNotice` says plainly where a deal room or Studio is. Nothing is sold in the app, so it has no purchase code and points
to no page where something is bought (`PurchasePages`). `PrivacyInfo.xcprivacy` declares what the app collects and why
it uses UserDefaults: keep it the same as the App Privacy answers in App Store Connect and the privacy policy.

## Links that open the app

`AppLink(path:)` (MarketplaceCore/Notifications) is the one map from a website path to a place in the app, for
notification links, push taps, universal links and links on public pages (`PublicLinkTarget` uses it). Anything it
doesn't know opens Browse, never a blank screen; a page of the website the app doesn't have yet opens `ComingNotice`;
a listing that has gone says so on its page; pages the app has in Account (`/profile`, `/help`, `/legal/*`, notification
settings) open the account sheet there. `AppLink.tab(openedFrom:)` says which tab; `AppNavigation` (MarketplaceCore,
in the environment) switches to it and keeps the one link for that tab, which takes it in `onChange(of: navigator.request,
initial: true)` with `navigator.take(.saved)` and so on, as Browse, Saved, Inbox and Offers do. A link its tab never takes
is dropped when another tab is chosen.

A Release build opens these links on the API's own host: the one that confirms an email address
(`/verify-email?token=…`), `/listings/*`, `/u/*` and `/messages/*`. Without the app, or in a Debug build, the website
opens as before. Three places must agree:

- `clients/web/public/.well-known/apple-app-site-association`: the app's id, team included, and the links it takes
  (`DeepLinkTests` and `clients/web/src/nginx.test.ts` check it).
- `ProductExit/ProductExit.entitlements`, in Release only: the host, from `PE_RELEASE_API_BASE_URL`. Signing needs a team
  with the Associated Domains capability, and the team in the file above.
- `DeepLink` in MarketplaceCore: which links it takes.

**It can only be checked once the website change is live**, on a phone with a signed Release build. Apple's servers fetch
the file, so it must be public: no password, redirect or bot challenge in front of it. First look at
`https://<host>/.well-known/apple-app-site-association` and at what Apple has:
`https://app-site-association.cdn-apple.com/a/v1/<host>`. iOS reads it when the app is installed, so reinstall after a
change. Then tap the link in a real email; typing it into Safari's address bar never opens an app.

## Push notifications

The server sends them (see `AGENTS.md`, push notifications): a fixed title per kind, the unread count as the badge, and the
notification's `link` and `id`. `PushRegistration` holds the rules and `PushDelegate` passes iOS's
calls to it; both are in ProductExitKit, shared with the admin app.

- **Asking.** Never at launch. After a first offer, NDA signature, bid, message sent or watch, call
  `await push.offerAfterAction()` (`@Environment(PushRegistration.self)`): it shows one sentence on what is sent, then
  iOS's question, and never asks again once answered. Offers and counter-offers, messages, NDA signatures, bids and the watch heart call it. If the alert can't be shown,
  nothing is recorded (`explanationNotShown()`).
  Account > Preferences shows the state, with a link to Settings.
- **The token** goes to `PUT /me/push-devices` with `sandbox` (Debug) or `production` (Release, so TestFlight and the App
  Store). It is removed before every sign-out the app makes (`SessionModel.beforeSigningOut`, at most 4 seconds, after any
  registration still on its way), and
  registering it from the next account moves it there. Signing out, or another account signing in, clears what was
  shown in Notification Center and the badge.
- **A tap** opens its link only for the account it came for: `PushAccount` records who the phone is registered for, and
  since when; a push delivered before that, or tapped signed out, opens Browse and says nothing. With the app in front,
  a push is shown only for that account.

**What the owner must set up, once:**

1. In the Apple Developer account, Identifiers > `com.productexit.app`: turn on **Push Notifications** (Xcode's automatic
   signing does this for development profiles; App Store profiles need it on the App ID).
2. Keys > **+**: an **Apple Push Notifications service (APNs)** key. Download the `.p8` (only once) and note its Key ID and
   the Team ID.
3. On the website, admin portal > **Integrations**: `APNS_KEY_ID`, `APNS_TEAM_ID`, `APNS_PRIVATE_KEY` (the `.p8`'s text) and
   `APNS_TOPIC` (`com.productexit.app`). One key serves both sandbox and production.

The entitlements carry `aps-environment` (`ProductExit-Debug.entitlements`: development; `ProductExit.entitlements`:
production). The compile-only commands above need no profile; signing for a phone needs a team whose App ID has Push.
Without APNs settings the server sends nothing and the app works as before.

## One window

The app has one window, on iPad too: `UIApplicationSupportsMultipleScenes` is false in both Info.plists. The sheets of
`AccountNotices` are shared by the whole app, so with two windows one could open where nobody is looking. Settle that
before allowing more.

## The account sheet

`AccountView` is one sheet over the tabs, laid out like iOS Settings; `AccountPage` lists what it leads to. `.tabHeader()`
puts the photo that opens it above a tab. A new page gets a case there and a row with its current state, at most two taps
from the top. Leave out what doesn't work yet.

- A view can't present over its own sheet, so `.signInSheet(_:session:isHere:)` is on both the tabs and the account, and
  only the one in front shows it. Another sheet from `RootView` needs the same.
- `.asksBeforeLeaving(hasChanges)` on a pushed form asks before typing is lost. Settings save at once instead.
- Two-factor keys and recovery codes stay in memory. Wrap what shows them in `.coveredInAppSwitcher()`, copy them with
  `SecretPasteboard`, and make their types `Secret`, so they never print.
- Another company's page opens in `BrowserSheet`, which refuses every host but the ones you name. Stripe's identity page
  works once: never store or log its address. When it closes, the server is asked how it went.
- `BlockAction(userID:name:)` is a person's "More" menu: Report, if you give it one, and Block or Unblock. Put it in a
  toolbar, pass a conversation's `blockedByMe` as `isBlocked`, and read the screen again in `onChange`. Don't put it
  inside another menu, whose items are gone before they can ask. Profiles have it; when conversations do, change what
  `BlockedPeopleView` says when empty.
- Public pages (`Features/Public`, models in `MarketplaceCore/Public`) work signed out: profiles, recently sold, success
  stories, guides, the valuation calculator and the weekly digest. Browse's header has `PublicMenu` (Sold, Guides,
  Valuation, the digest), and `.publicMenu()` puts it in a navigation bar's toolbar; `ProfileRoute(userID:)` is someone's profile, for any
  `NavigationLink`. Both work in a stack whose `path` is typed. `PublicLinkTarget` says where a link on a public page goes
  (`PublicLinks` does it for markdown): the app's own page, a listing, `ComingNotice` for the rest of the website, Safari
  for other sites. A profile's Report emails support, signed in or not: there is no endpoint for reporting a person yet.
- Message attachments are fetched with the person's sign-in and written to a file of their own
  (`AttachmentFile`, complete file protection) only for Quick Look or for moving to Files, then removed. A thread's
  listing opens the listing page through `ListingRoute(inApp:)`.
- `NotificationSettings` is one model for the whole app, because the currency someone chose there changes Browse.

## Add a screen

Copy Browse. For the watchlist, say:

1. **Model and endpoint** in `MarketplaceCore/Sources/MarketplaceCore/<Domain>/`: a `Decodable` struct with only the
   fields you use (`ServerEnum` for enums), checked against `server/api/openapi.yaml`.
2. **Wording and rules** there too, as plain functions like `ListingPresentation`, with tests in `MarketplaceCoreTests/<Domain>/`.
3. **View** in `ProductExit/Features/Saved/`: `Loader` and `LoadableView` for one thing, or a model like
   `ListingSearch` for pages. Keep it inside `SignedInContent` if it needs an account, which also gives each person
   fresh state.

For one action that needs an account on a screen that doesn't, such as Save on a listing, use
`@Environment(SignInPrompt.self)`: `prompt.require { save() }` runs it at once when signed in. Otherwise it opens the
sign-in sheet (`Features/Auth/AuthSheet`), and runs it after they log in or sign up, or never if they cancel.

Requests refused with `EMAIL_NOT_VERIFIED` or `TERMS_REACCEPTANCE_REQUIRED` need nothing from your screen but the usual
error message: `AccountNotices` hears of them and opens the right sheet, above any sheet of yours. The request isn't sent
again, so leave the form as it was for another tap.

To try that against a local server, run `SKIP_EMAIL_VERIFICATION=false make dev`.

`USER_BLOCKED` needs nothing at all: show the error's `userMessage`, and don't guess who blocked whom.

`BUYER_REQUIREMENTS_NOT_MET` and `IDENTITY_REQUIRED` (an NDA, an offer or a bid): `Requirements(error:)` is nil for any other
error; when it isn't, show `RequirementsFailure(requirements:)` in place of the message, which opens Identity or Proof of
funds in a sheet. On a listing, `RequirementsNotice(requirements:)` takes its `buyerRequirements` and says what the seller
asks, never whether this buyer has it.

Signup needs Terms and a Privacy Policy in force on the server; without both the form says it is closed.
`LegalDocumentView(client:kind:)` shows any legal document.

What a listing sells is its `AssetType`, apart from its category; a server older than types says nothing, and the app then
shows and offers none. A YouTube channel (`socialChannel`) has a section of its own (`ListingSections.Channel`) in place of
MRR, SaaS metrics, tech and code. Its revenue is never called MRR or verified: staff only reviewed the seller's exports on a
date. The filters offer channels only while `channelListingsEnabled` is on (`/settings`), and keep a type chosen before, or
one the app doesn't know, so a saved search never gets wider.

Browse prices: a search asks for the person's currency once (`ListingsAPI.priceCurrency`) and sends it on every page,
so a list is never half converted. Price bounds carry the currency they were typed in (`ListingFilter.currency`, set by
`FilterDraft`), and saved searches keep it. Unlike the website's category pages, the app's send the currency too, for
converted prices.

`@Environment(SessionModel.self)` gives any view the session and its `client`. ProductExitKit's README has the rest.
Never hide or decide on the phone what the server enforces, such as what an NDA hides.

## The listing page

`ListingPage` opens any `ListingRoute`: a full id, a short id or a `/listings/<slug>-<shortId>` path, as links and
notifications have them, keeping a path's `share` token (sent on every load) and `src` tag (sent on the visit that
counts). `ListingSections` decides what it shows and in what order, from the server's answer alone: a section the NDA
hides arrives empty and is left out. A listing counts as a visit for the seller's analytics once while the app runs
(`ListingVisits.shared`), with `ref=internal` when it was opened from inside the app (`ListingRoute(inApp:)`); call
`reload()` after an action, which sends `view=0`. The page reads itself again when the app comes back to the
foreground, and redraws on a clock while an auction runs (`isLive`), so bidding goes when it ends.

The action area (`ListingSections.ActionArea`, `ListingActions` in the view) is where making an offer, bidding,
signing the NDA, asking the seller and watching go. It already says what the server's state allows, such as "Under
offer" or "This is your listing", so a new button goes in the case that allows it.

Offers live in `MarketplaceCore/Offers`: `OfferForm`, `CounterForm` and `OfferResponse` ignore a second tap, and when an
answer may have been lost (`mayHaveWorked`) they read where the negotiation stands (`OfferStanding`, from the listing's
`viewer` or from `MyOffers`) before anything can be sent again; while nobody can tell, the only button is "Check again".
The listing page hands them the listing and a non-counting re-read through `\.offerContext` (`OfferPanel.swift`).

**NDAs and the data room.** The NDA card's button comes from `NDANotice.action`, which follows the server's state
(no button once the listing has ended, or once they signed). `NDASheet` signs through `NDAFlow` and then reads the listing
again through `@Environment(\.reloadListing)`; their signed copy (`SignedNDACopies`, from `/me/signed-documents`) opens
from the card. The data room is its own section (`.dataRoom`) for a signed-in buyer, read again whenever the listing
changes; the server's 404 means nothing is shared with them, and the section shows nothing.

**Signing anything.** `SignatureForm` (`MarketplaceCore/App/ESignConsent.swift`) holds the consent from
`GET /api/v1/esign-consent` and the typed name, and `ConsentBox` shows it. Agreeing counts only for the wording and the
document on screen: send the `documentHash` that came with the text, read the document again on `DOCUMENT_CHANGED`, and
the consent on `ESIGN_CONSENT_OUTDATED`, and have them agree again. A custom NDA's PDF is the document: `NDAFlow` checks its SHA-256
against `documentHash` and allows no agreement until it has loaded and matches. Never send a name, consent or hash the person didn't see.

**Files.** A file someone opens is a `ProtectedFile`: complete file protection, in a folder of its own under
`tmp/protected/`, removed when `FileViewer` closes, or at once if the screen that asked for it has gone by the time it
arrives. `ProtectedFile.removeAll()` runs at launch and whenever the person changes, for what a crash left. `FileViewer` shows QuickLook without its own share button, and adds Share only when
the file allows it; from a data room that fetches a download copy, which the server refuses for a view-only folder.

Bidding is `AuctionPanel`, in the `.bidding` case, over `Bidding` (MarketplaceCore `Offers/`). It takes the listing and
the page's reload from `\.auctionPanel`, which `ListingPage` sets. The minimum is always the server's
`minNextBidCents`, never worked out on the phone. After every bid, whatever the answer, the listing is read again
before the panel says what happened, and a bid whose answer was lost is looked for on the listing, never sent again.
The page's reload for it is `ListingPageModel.reloaded()`, which is nil when the read failed, so the old listing is never
taken for a fresh one. While the page is on screen and the app is active it reads the listing every 15 s (`view=0`) and
once more when the phone's clock reaches the end, and stops only when the server says the auction is closed, so a bid at
the end that moves it on is seen. The form goes when the phone's clock says it ended. `AuctionClock` gives the time
left, the page's only countdown while bidding, and its spoken words change at most once a minute.

A page of the website the app doesn't have yet, such as a deal room or Studio, opens `ComingNotice`
(`.comingNotice($page)`): one sentence on where it is, and "Open the website" in Safari, because the website has its own
sign-in. Give `ComingPage` a sentence for a new path.

## Saved

`Watchlist` and `SavedSearches` are one each for the whole app (`RootView` puts them in the environment), so a heart on
the listing page and the Saved tab agree, and a search saved in Browse is in Saved. A listing card gets its heart from
`WatchableListingCard(listing:value:)`, which lays the heart over the link rather than inside it; the hearts on cards fill
from the watchlist, which `RootView`, Browse and category pages load once per person (`Watchlist.loadIfNeeded()`), and
read again on pulling down and on coming back to the app (`refreshHearts()`), so a failure recovers and a watch made on the
website shows. `SaveSearchOffer` says where
Browse and category pages offer to save a search and in what words, and `SaveSearchButton(title:filter:categoryName:)`
is the button. Each forgets everything when someone
else signs in (`personChanged()`) and drops an answer that arrives for the person before. `WatchHeart(listingID:name:)`
is the heart anywhere: it fills when tapped and goes back with the reason if the server refuses; the listing page tells
the watchlist what each load said (`heard(listingID:watching:)`).

`@Environment(\.openInBrowse)` runs a filter in the Browse tab: that is how a saved search opens. A saved search sends
the price bounds' currency and the four metric floors in basis points; `ListingFilter(saved:)` reads one back.

`MEMBERSHIP_REQUIRED` says `ProMembership.required` ("This needs a Pro membership.") and the free plan's limit from
`FreeLimits` (`/settings`), never a price, a link or a button, and never the server's "Upgrade to Pro" sentence
(guideline 3.1.1).
