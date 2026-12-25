# Marketplace Android app 1.0

**Status:** approved in conversation on 2026-12-25. Builds on `2026-12-10-mobile-apps-design.md` (session, money and
privacy rules still hold) and mirrors what iPhone 1.0 ships (`clients/mobile/ios/README.md`).

## Intent

The iPhone app is out; the same app should be in Google Play. **Goal:** a buyer can do on an Android phone what iPhone
1.0 does, and the app is ready to submit. **Non-goals:** push notifications (1.1: needs Firebase and server changes),
selling, deal rooms, purchases, server changes, the EU (as on iPhone: no trader declaration). **Anti-goals:** a wrapped website, a tab
that says "not built yet", a button that leads to a purchase.

## Approaches

| Option | Trade-off |
|---|---|
| **Native, buyer-only, on the existing Compose app (picked)** | Same behaviour and rules as iPhone; the most work |
| Trusted Web Activity around the website | Days faster; the site isn't built for it and Play can reject thin wrappers |
| Native with push in 1.0 | Same app as iPhone; waits on a Firebase project, server work and a production deploy |

## What it does

Four tabs: Browse, Saved, Inbox, Offers. Account is behind the photo at the top of each. Browse, listings, public
pages, help and legal text work signed out; anything else asks for sign-in when needed, then continues.
The behaviour, wording and rules of each screen are the iPhone app's: `MarketplaceCore` is the reference for logic, and
its tests for cases. Material 3 look, the web's palette, dark mode, font scaling, TalkBack labels, 48 dp targets.

Android's own: system back everywhere, photo picker (no storage permission), files opened through a `FileProvider`,
other companies' pages in a Custom Tab, a share sheet, verified App Links for the same paths as iPhone.

## Rules

- No purchase button, link or price for anything sold to users (Play payments policy); `PurchasePages` as on iPhone.
- Account deletion in the app and at a web address; reporting and blocking wherever people's content shows.
- Screens that show two-factor keys or recovery codes set `FLAG_SECURE`.
- Only INTERNET permission. No analytics, ads or crash SDK.
- Package `com.productexit.app`, version 1.0.0 (code 1), minSdk 26, targetSdk 36.
- Signed with an upload key kept outside git; Play App Signing holds the app key.

## Left to the owner

Trader status, the reviewer's password, publishing the privacy policy that names the Android app, backing up the upload
key, merging (it deploys the site, which serves `assetlinks.json`), and pressing submit.
