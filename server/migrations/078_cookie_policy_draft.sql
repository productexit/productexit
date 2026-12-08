-- Cookie Policy draft for counsel (launch item L-7). Unpublished: an admin
-- reviews it, fills the [SQUARE BRACKETS] and publishes it from /admin/legal.
-- It lists everything the site keeps in the browser after L-7, when /r/<code>
-- stopped setting the "ref" cookie (the referral code now travels in the
-- signup URL and the tab's sessionStorage). Keep it in step with
-- clients/web/src (localStorage, sessionStorage, IndexedDB) and every
-- http.SetCookie in server/internal/httpserver.
--
-- Inserted only when the cookies kind has no draft (one draft per kind), as
-- version max + 1, with a placeholder effective date 30 days out.
INSERT INTO legal_documents (kind, version, body_markdown, effective_at, requires_reacceptance)
SELECT 'cookies',
       (SELECT COALESCE(max(version), 0) + 1 FROM legal_documents x WHERE x.kind = 'cookies'),
       $md$# Cookie Policy

> **DRAFT FOR LEGAL REVIEW. NOT IN FORCE.** Replace every item in [SQUARE BRACKETS], have counsel approve the whole text, and delete this note before publishing.

This policy explains what [COMPANY LEGAL NAME] ("Product Exit", "we", "us") stores in your browser when you use the Product Exit website, why, and for how long. It sits alongside our [Privacy Policy](/legal/privacy).

## 1. The short version

- We set **one cookie** ourselves: the sign-in cookie that keeps you logged in. It is essential, and the site cannot sign you in without it.
- The site also keeps a few small items in your browser's own storage (local storage, session storage and, for profile photos, IndexedDB). They make features work, such as keeping open tabs signed in together or remembering a link you clicked while you sign in. None of them identifies you to anyone else.
- Our visit statistics (Plausible Analytics) use **no cookies** and store nothing in your browser.
- We do **not** use advertising cookies, and we do not use cookies or browser storage to track you across other websites.
- Because everything we set is needed for the service you asked for, we show a notice about cookies rather than asking for consent. If we ever add a cookie or tracker that is not essential, we will ask for your consent first and update this policy.

## 2. What cookies and browser storage are

A cookie is a small text file a website asks your browser to keep and send back on later visits. Local storage, session storage and IndexedDB are similar stores inside your browser that only the website's own pages can read; they are not sent to our servers automatically. Session storage is cleared when you close the browser tab. Local storage and IndexedDB stay until you or your browser clear them.

## 3. The cookie we set

| Name | Type | Purpose | How long |
|---|---|---|---|
| `bts_refresh` | Essential cookie, first party | Keeps you signed in. It holds a random sign-in token and is sent only to our sign-in service (path `/api/v1/auth`), never to other pages or other sites. It is marked HttpOnly (page scripts cannot read it), Secure (sent only over HTTPS) and SameSite=Lax. The token changes every time it is used. | 30 days from the last time it was renewed. Your browser renews it while you use the site. Logging out deletes it. |

We do not set any other cookie. Referral links (`/r/...`) used to set a cookie named `ref`; they no longer do, and a visitor who still has one gets it deleted the next time they use a referral link or sign up. Your sign-in is otherwise kept only in the page's memory and is lost when you close the tab, which is why the cookie above is needed.

## 4. What we keep in browser storage

None of these is sent to us automatically, and none is used for advertising or tracking.

| Name | Type | Purpose | How long |
|---|---|---|---|
| `pe-auth-epoch` | Local storage | A counter of sign-ins and sign-outs in this browser, so that open tabs sign in and out together and an old tab cannot sign you back in. | Until you clear your browser's site data. |
| `productexit.cookieNoticeDismissed` | Local storage | Remembers that you closed the cookie notice, so it is not shown again. | Until you clear your browser's site data. |
| `productexit.onboarding.buyer.<account id>` and `productexit.onboarding.seller.<account id>` | Local storage | Remember that you hid the "getting started" panel for that account. | Until you clear your browser's site data. |
| `productexit-photos` | IndexedDB | Keeps the original of a profile photo you upload and your crop settings, so you can adjust the crop later. It never leaves this browser. | Until you clear your browser's site data. |
| `productexit.referralCode` | Session storage | If you arrived through a referral link, remembers the referral code until you create an account, so the person who referred you is credited. It is sent with your signup and then removed. | Until you sign up or close the tab. |
| `productexit.verifyEmailToken` | Session storage | Holds the email confirmation link you clicked while you sign in, so the confirmation can finish. | Until the confirmation finishes or you close the tab. |
| `productexit.teamInviteToken` | Session storage | Holds a team invitation link you clicked while you sign in, so you can accept it. | Until you accept it or close the tab. |
| `productexit.valuation-prefill` | Session storage | Holds the figures you entered in the valuation calculator, so a new listing can start with them. | Until you use them or close the tab. |
| `productexit.pendingWatch` | Session storage | Remembers a listing you asked to watch before signing in, so it is added once you have. | Until it is added or you close the tab. |
| `pe.github.return` | Session storage | Remembers the page to return to after you connect GitHub. | Until you return or close the tab. |

Open tabs of the site also talk to each other inside your browser (a broadcast channel and a browser lock) so that only one tab renews your sign-in at a time. Nothing is stored by this.

## 5. Other companies

**Security checks (Cloudflare).** Our site is served through Cloudflare, which protects it from attacks and automated abuse. On the sign-up, log-in, valuation and newsletter forms, Cloudflare Turnstile checks that a person, not a bot, is using the form. Turnstile runs in a frame loaded from `challenges.cloudflare.com` and sets no cookie on our site; it processes information about your browser and device to run the check, under Cloudflare's own privacy terms. If Cloudflare's security features ask your browser to complete a challenge, or need to tell people from bots, Cloudflare may also set its own essential security cookies on our site, such as `cf_clearance` (records that you passed a challenge, for a short period we configure) or `__cf_bm` (bot detection, 30 minutes). They are not used for advertising or to follow you across sites. [CONFIRM WHICH CLOUDFLARE SECURITY FEATURES ARE ENABLED IN PRODUCTION AND WHETHER THEY SET COOKIES]

**Visit statistics (Plausible).** On public pages we count visits with Plausible Analytics, which uses no cookies and stores nothing in your browser. It does not run on signed-in areas such as your account, Studio or deal rooms.

**Error reports (Sentry).** If something breaks in your browser, an error report may be sent to Sentry so we can fix it. This stores nothing in your browser.

**Embedded videos (YouTube, Vimeo, Loom).** A listing can include a video from YouTube, Vimeo or Loom. When the video player appears on a listing page, it is loaded from that company (YouTube through its privacy-enhanced `youtube-nocookie.com` domain, Vimeo with "do not track" turned on). The player receives your IP address and browser details, and that company may set its own cookies or use browser storage, especially once you press play. This is controlled by that company's own cookie and privacy policies, not ours. [CONSENT POSITION FOR EMBEDDED VIDEO PLAYERS, AND WHETHER A CLICK-TO-LOAD PLACEHOLDER IS NEEDED IN SOME COUNTRIES]

**Payments, verification and escrow.** When you pay, verify your identity, start a background check, fund a deal or connect an account, you go to that provider's own site (for example Stripe, Escrow.com, Checkr or GitHub). Those sites set their own cookies under their own policies. We do not load their scripts on our pages.

## 6. How to control cookies and storage

You can see and delete cookies and site data in your browser's settings, and block them for our site or for all sites. If you block or delete the `bts_refresh` cookie you will be signed out and cannot stay signed in. If you block local or session storage, the site still works, but the cookie notice may come back, open tabs may not stay in step, and links you click before signing in may need to be clicked again. Private or incognito windows delete all of this when you close them.

You can also limit what video providers store by not playing embedded videos, or by using your browser's settings or extensions to block third-party cookies.

## 7. Changes to this policy

We will update this policy when what we store in your browser changes, and show the new version and the date it takes effect on this page. If we ever want to add a cookie or tracker that is not essential, we will ask for your consent before setting it.

## 8. Contact

Questions about this policy: [PRIVACY CONTACT EMAIL].
$md$,
       now() + interval '30 days',
       false
WHERE NOT EXISTS (SELECT 1 FROM legal_documents x WHERE x.kind = 'cookies' AND x.published_at IS NULL);
