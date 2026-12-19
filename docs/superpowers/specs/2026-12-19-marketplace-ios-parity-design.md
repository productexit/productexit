# Marketplace iPhone app: parity and App Store approval

**Status:** direction approved in conversation on 2026-12-19. Builds on `2026-12-10-mobile-apps-design.md`, whose
session, money and privacy rules still hold. Its non-goals (parity, server changes, push, signup, store release,
Universal Links) are lifted for this app only.

## Intent

Buyers and sellers can do on an iPhone what they can do on the website, without instructions, and Apple approves the app.

**Goals:** every buyer and seller feature; native screens; approval. **Non-goals:** staff tools (the admin app's
session owns those), Android (after approval), new product features the website lacks, except what Apple requires.
**Anti-goals:** wrapped web pages, a tab that says "use the website", submitting before stage 5.

## Approaches

| Decision | Options | Picked |
|---|---|---|
| Screens | Native SwiftUI; web pages in a wrapper (fast, fails guideline 4.2) | Native |
| Digital purchases | Apple in-app purchase; US-only links to web checkout (less work, riskier in review, fee still in court) | In-app purchase |
| Delivery | One release built in five stages; submit early and grow | Five stages, submit after the fifth |

## Navigation

Five tabs. Profile, security, notification settings, billing, team, referrals, data and deletion sit behind the photo
at the top of every tab.

| Tab | Holds |
|---|---|
| Browse | search, filters, categories, sold, featured; listing page with NDA, offer, bid, question |
| Saved | watchlist, saved searches and alerts, invitations |
| Inbox | conversations, notifications |
| Deals | offers made, deals as buyer and seller; each opens on "your next step" |
| Sell | Studio: listings table, editor, readiness, offers, NDAs, analytics, archive |

Browse, listings, guides, help and legal text work signed out. Anything else asks for sign-in at the moment it's needed
and then continues what the person was doing.

## Rules from Apple's guidelines

Read 2026-12-19 (page dated 2026-10-16). 4.8 and 5.1.1(v) were read as summaries: re-read both before submitting.

| Guideline | What we do | Stage |
|---|---|---|
| 1.2 filter | Server refuses objectionable text where people write to others or publish | 1 |
| 1.2 report | Message, listing and review reports exist on the server; reachable wherever that content shows | 1–4 |
| 1.2 block | New on the server and the website too | 1 |
| 1.2 contact | `support@productexit.com` in Account > Help | 1 |
| 5.1.1(v) deletion | In-app, using the existing 14-day flow | 1 |
| 4.8 | Email and password only, so no third-party sign-in duty. Don't add one without revisiting this | – |
| 4.5.4 push | Optional, no confidential content in the text, marketing only by opt-in | 2 |
| 3.1.1 | Pro, extra seats, listing plans and featuring through StoreKit. The server verifies every transaction and grants the same entitlements Stripe does | 5 |
| 3.1.3(e) | Escrow, background checks and due-diligence reviews are services outside the app: paid on the web | 3–5 |
| 2.1 | Demo account with a listing, an offer and a deal at each step | 5 |

**Open for stage 5, not settled here:** whether boosts (ads shown on Facebook and Instagram, not in the app) and the
valuation report count as in-app purchases; App Store price points; refunds started by Apple.

## Blocking

- A person blocks or unblocks from a conversation, a public profile, or Account > Blocked people.
- While either has blocked the other, neither can start or continue a conversation, make or counter an offer, bid on
  the other's listing, sign the other's NDA, ask a data-room question, or be invited to the other's listing.
- **Open deals are unaffected**: signed obligations, the deal log and disputes go on. Pending offers can still be
  accepted, declined or withdrawn.
- The other person isn't notified. They get `403 USER_BLOCKED`, "You can't contact this person.", the same text in
  both directions, so it doesn't say who blocked whom.
- Old conversations stay readable. Blocking is not a report; the sheet offers both.

## Objectionable text

A short embedded list of slurs, sexual solicitation and threats, matched on whole words after the same folding the ad
checks use. Refused with `400 OBJECTIONABLE_CONTENT`, "Remove the offensive language and try again." Ordinary rude words
pass: a false refusal in a negotiation costs more than a swear word. It covers messages, offer notes, profiles, listing
text, reviews and replies, and data-room questions. Staff removal and suspension remain the stronger tool.

## Stages

Each gets its own plan, ends with a build on the owner's phone, and is usable by itself.

1. **Foundations:** kit additions, signup, email confirmation, full Account area, blocking, filter, the new tab shell.
2. **Buying, before a deal:** filters, full listing page, NDA, offers, bids, watchlist, saved searches, invitations,
   messages, notifications, push, public profiles, sold, guides, help, valuation.
3. **Deals:** agreements and signing, letter of intent, data room, escrow, handover, structures, disputes, reviews.
4. **Selling:** create, edit, media, verification, connectors, NDA settings, data room, publish, offers, analytics, archive.
5. **Purchases and submission:** StoreKit and server verification, background checks, team, referrals, accessibility
   pass, privacy manifest and nutrition labels, screenshots, demo account, review notes.

Parity is proved by a test listing every non-admin, non-webhook path in `server/api/openapi.yaml`: each is either
called by the app or on a written exclusion list with a reason.

## Constraints

- Swift 6, iOS 18, iPhone and iPad, no third-party packages. Physical phone, never a simulator.
- Logic in `MarketplaceCore` and `ProductExitKit`, tested with `swift test`; views hold no rules.
- The server decides; the app never hides or infers what it enforces.
- Every server change also lands in `openapi.yaml`, the website where people would expect it, and `AGENTS.md`.
- The kit is shared with the admin app: public signatures keep working.
- Stripe, Escrow.com and GitHub open in a system browser sheet; the app re-reads state from the server when it closes.

## Left to the builder

Layout within each screen, animation, file names inside a feature folder, wording not fixed above.
