# Admin iOS app: full parity and redesign

**Status:** approved in conversation on 2026-12-19. Extends `2026-12-10-mobile-apps-design.md`, whose API client
rules (tokens, rotation, retries, money, unknown enum values) still apply in full.

## Intent

Staff can run Product Exit from an iPhone or iPad without going back to a laptop. Today the admin app signs in and
shows counts and two read-only lists; nothing opens and nothing can be acted on.

**Goals:** every action and every piece of information in the web portal (`/admin`) is in the app, in a layout that is
easier to find your way around.
**Non-goals:** push notifications, Android, changes to the web portal or the server, the marketplace apps, store release.
**Anti-goals:** a web view of the portal; an action that fires without naming what it affects; hiding a server refusal.

## Approaches

| | Trade-off |
|---|---|
| **Native SwiftUI, extending `clients/admin-ios` (chosen)** | Most screens to write, but it uses the existing sign-in, kit and branding, and feels like an iPhone app |
| Web portal inside the app | Quick parity, but keeps the layout being complained about and needs a second sign-in |
| Rebuild in a cross-platform framework | Throws away working native code for an Android admin app nobody asked for |

## Navigation

Four tabs: **Inbox, Search, Browse, Account.**

- **Inbox** (opens first): one list of everything waiting, with filter chips by type. Tap an item, decide, go to the next.
  Types: listings to review, flagged listings, disputes, message reports, review reports, boosts to review, boost refunds.
  *Our call, added because they also wait on staff:* due-diligence requests; and for admins proof of funds, flagged
  referrals, rewards to pay, new managed-sale inquiries, and open staff tasks.
- **Search:** accounts and listings from one box. Support staff get listings only.
- **Browse:** every web section under the web's group names (Overview, Moderation, People, Billing, Content, Platform),
  with queue badges. Sections can be pinned to the top; pins are kept on the device.
- **Account:** profile and sign-out.

## Screens

- Every detail screen: status and key facts at the top, history below, the main action fixed at the bottom, the rest in
  a menu beside it.
- Removing, suspending, refunding, rejecting, ending, voiding, revoking, hiding, paying and publishing always ask first,
  name the thing affected, and say what happens, in the web's words.
- Support staff see only what they may open; the server still enforces it. Actions follow `canAct` / `canResolve`.
- Long editors (email templates, legal text, integrations, category intros, success stories) are full screens with
  previews where the web has them, and never lose typed text without asking.
- An action that needs a fresh two-factor code prompts for it, then carries on.
- Loading, empty, error-with-retry and pull to refresh everywhere. Dynamic Type, VoiceOver, dark mode, 44 pt targets.
- Keep the current branding. iPad uses the same screens with a readable width.

## Left out, because the web portal has no screen for them

Asking for a user's two-factor reset, re-issuing deal agreements, and cancelling a due-diligence request as staff.

## Order

Foundations; Inbox and moderation; people; billing and boosts; content and platform.
