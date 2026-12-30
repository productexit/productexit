# Push notifications in the admin app

Approved by the owner in chat on 2026-12-29.

**Why:** follow the business from the phone without opening the app to check.

## What it does

| Event | Alert | Opens |
|---|---|---|
| Someone signs up | New user signed up | the account |
| A listing goes live (early access included) | New listing: *name*, $12,000 | the listing |
| A listing is flagged | Listing flagged: price looks high | the listing |
| Money comes in | New Pro subscriber: $49 / Renewal: $49 / Listing plan sold: $99 / Success fee: $1,250 | Revenue |

- Never a person's name or email: alerts show on a locked screen. A listing whose NDA hides its identity gets its generic name.
- Several flags on one listing at once are one alert. More than three of one type at once are one ("5 new users signed up").
- Admins get all four; support gets everything but money.
- Account tab: a switch per type, all on by default. iOS is asked for permission when alerts are first turned on there.
- Not in the website's bell, nor the marketplace app.
- Signing out, suspension, losing the staff role or turning two-factor off stops them.

**Not included:** weekly digest signups, refunds, disputes, an icon badge, listings waiting for review.

## Approaches

1. **A small queue of its own (chosen).** `staff_alerts` holds one row per recipient until it is sent; the existing push sender delivers it. Nothing leaks into the bell or the marketplace app, and nothing is stored while no staff phone is registered.
2. Reuse `notifications`. Less code, but every alert would show in the website's bell and be pushed to the marketplace app.
3. Poll from the app in the background. No server work, but iOS runs it when it likes, so alerts would be hours late.

## Decisions

- `push_devices.app` (`marketplace` | `admin`) says which app a token belongs to; each has its own APNs topic (`APNS_ADMIN_TOPIC`, default `com.productexit.admin`), with the same key.
- Alerts are written in the transaction of the event, so a rolled-back event sends nothing. At most once, dropped after an hour, like the marketplace's.
- Role, two-factor, preference and session are checked again just before each send.
- Settings live at `/me/staff-alerts`, not `/admin`: a switch must not ask for a two-factor code. It still needs staff and two-factor.
- The admin app is installed from Xcode, so the APNs environment comes from its provisioning profile, not from Debug or Release.
- `PushRegistration` moves to ProductExitKit so both apps share the sign-out rules.
