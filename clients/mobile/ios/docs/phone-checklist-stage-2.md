# Phone checklist, stage 2: buying

What a buyer does before a deal opens, on a real iPhone: finding, watching, asking, signing NDAs, offering, bidding and
being told. No test can tell how these look, sound and feel. [Stage 1's checklist](phone-checklist.md) covers the account.

**With the phone** is for anyone: six sittings of about ten minutes, the most important first. You can stop after any
of them. **Developer only**, at the end, needs a special build or server setup.

For each step, do what it says and check that you see what comes after "**You should see**". If you see something else,
write down the step's number and what happened, with a screenshot if you can. Then go on.

# With the phone

## Before you start

Someone has to have put the newest app on the phone and started the website and its API on the Mac, as in the
[README](../README.md#first-run-on-your-phone). The phone and the Mac must be on the same Wi-Fi. "The website" below means
`http://localhost:15173` in the Mac's browser.

You need three accounts. All demo passwords are `productexit-demo`.

- **Your account**: the one you made in stage 1 (password C), or a new one made in the app. It has no identity check, so
  it can offer and bid only below $10,000. That is enough here.
- **Marcus**: `marcus@productexit.invalid`, a demo buyer whose identity is checked, for the larger offer.
- **Priya**: `priya@productexit.invalid`, the demo seller of Formwell, and an admin. You use her **on the website**, to
  answer as the seller. The admin pages want two-factor on her account: turn it on at `http://localhost:15173/account/security`
  the first time they ask.

If two-factor is on for an account, the app sometimes asks for a code. Enter one, as in stage 1.

**Going offline** means: open Control Centre, turn on airplane mode, and check that Wi-Fi is off too. **Going online**
means turning both back.

The first time you offer, bid, sign an NDA, send a message or tap a heart, the app asks whether to turn on notifications
(step 9). Steps before that may already have asked: then say **Not now** there, and do step 9 with another account later.

## Sitting 1: finding and watching

Start signed in as **your account**.

1. Open Browse. **You should see** "Featured" listings that slide sideways, the categories, then "SaaS for sale" with a
   heart at the top right of every card, the featured ones included.
2. Tap a heart on a card. **You should see** it turn red at once, and the listing **not** open. Tap the card beside the
   heart: the listing opens, and its own heart is red too. Go back.
3. Open Saved. **You should see** that listing under Watching. Tap its heart: it goes from the list after you pull down.
   Back in Browse, its card's heart is empty again.
4. In Browse, tap a category under "Categories". **You should see** its own page, with a heart on each card and "Save this
   search" under the introduction. Tap that button, keep the name and "Daily", and tap "Save search".
5. **You should see** "Saved. We'll tell you when a new listing matches." and a button "Your saved searches". Tap it.
   **You should see** the sheet close and Saved open at Searches, with the search you just saved.
6. Back in Browse, search for `zzzz`. **You should see** "No listings match these filters" and "Save this search" above
   the results. Clear the search.
7. Open Saved, then Invitations. **You should see** a heart on each invitation card, if there are any. Tap "Change what
   you buy or turn invitations off". **You should see** Account open straight at your buyer profile, not at the top of
   Account. Close it.
8. Sign out (round picture at the top right, then "Sign out"). Tap a heart in Browse. **You should see** the login sheet.
   Log in as your account: **you should see** the heart red afterwards.

## Sitting 2: an offer, and being asked about notifications

9. Still as **your account**, open PagePulse (search `pagepulse`; it costs $8,000). Tap "Make an offer", type `7,000`,
   tick what the form asks you to accept, and send it. Confirm the amount when asked. **You should see**, once, "Turn on
   notifications?" with one sentence about what is sent, then iOS's own question. Allow it.
10. **You should see** that the offer was sent, and the buttons replaced by where it stands. Make an offer again on any
    listing: the notification question doesn't come back.
11. Open the Offers tab. **You should see** the PagePulse offer at the top, with its history. Tap it, then "Withdraw offer",
    and confirm. **You should see** it withdrawn.
12. Sign out, and log in as **Marcus**. Open Formwell. Tap "Make an offer", type `140,000`, and send it.
13. On the website, log in as Priya and open `http://localhost:15173/studio/offers`. Counter Marcus's offer with
    `145,000`.
14. On the phone, pull down in Offers. **You should see** the counter-offer waiting for Marcus, with Accept, Counter and
    Decline. Tap Decline and confirm. **You should see** the result stay on screen after the buttons go.
15. Make Marcus's offer on Formwell again and, while it is sending, tap the send button again quickly. **You should see**
    one offer only, in Offers and on the website.
16. Go offline. Make an offer on another listing, then go online. **You should see** a message that Product Exit can't be
    reached and, if the app can't tell whether it went, only "Check again". Tap it: it says where the offer stands.

## Sitting 3: an NDA and the data room

First, on the website as Priya: open `http://localhost:15173/studio`, then Formwell. Under the listing's NDA, tick
"Require an NDA", choose "Product Exit's NDA", hide the financials, and save. Then the "Data room" tab: add a folder,
set "Who can open it" to "After an NDA", tick "View only", and upload a PDF. Add a second folder, also "After an NDA" but
**not** view only, with another PDF.

17. On the phone, as **Marcus**, open Formwell and pull down. **You should see** that the financials are hidden, and
    "Review and sign the NDA". Tap it, read to the end, agree to signing electronically, type your name, and tap "Sign
    NDA".
18. **You should see** that it was signed and is waiting for the seller, and "Your signed copy" with "Open PDF". Open it:
    **you should see** the signed NDA, and Done closes it.
19. On the website, open `http://localhost:15173/studio/ndas` and tap "Approve and share details" for Marcus. On the
    phone, without leaving the listing, pull down. **You should see** the financials, and a Data room section with both
    folders. You shouldn't have to leave the page.
20. In the view-only folder, **you should see** a callout: "View only. Downloading and sharing are turned off. This is a
    deterrent, not a lock…". Open its PDF. **You should see** the file, with Done but **no** Share button, also in
    QuickLook's own toolbar and its menus.
21. Open the PDF in the other folder. **You should see** a Share button. Tap it and save the file to Files. **You should
    see** the share sheet over the file, the file still open after it closes, and the saved copy in Files.
22. On the website, upload a third file into the second folder. On the phone, pull down on the listing. **You should
    see** the new file, marked new.
23. Tap "Ask the seller a question" and type. **You should see** "N of 4,000" under the field, counting as you type.
    Paste a very long text: typing stops at 4,000. Shorten it and send. **You should see** "Question sent to the seller."
    and the question in the list.
24. Tap Cancel on a new question after typing a word. **You should see** "Discard" and "Keep writing".

## Sitting 4: messages, the Inbox badge and taps on notifications

For steps 27 to 31 notifications must reach the phone. That needs Apple's push settings in the website's admin portal
(README, "Push notifications"). If nobody has set them up, do steps 25, 26 and 32 only.

25. As **Marcus**, open Formwell and tap "Message the seller". Write a few lines and send. **You should see** the
    conversation, and it in Inbox > Messages. In the conversation, attach a photo and send again: it shows in the thread.
26. On the website as Priya, open `http://localhost:15173/studio/messages` and reply. Keep the app open on another tab.
    **You should see** a badge on the Inbox tab within about half a minute, and the reply in the conversation once you
    open it. The badge goes once it's read. The app icon's badge on the Home Screen matches.
27. Go to the Home Screen and have Priya reply again. **You should see** a notification with a plain title, never her
    name or her words. Tap it: the conversation opens, and the badge goes.
28. Lock the phone. Have Priya counter an offer of Marcus's (as in step 13; make one first if needed). Tap the notification
    on the lock screen. **You should see** Offers open at that negotiation.
29. Open Inbox > Activity. **You should see** the same news, unread ones marked. Tap one: it opens its page. "Mark all
    read" clears the rest, and the badge with them.
30. Sign out of Marcus in the app and log in as **your account**. **You should see** Marcus's notifications gone from
    Notification Center and no badge. Have Priya send Marcus another message. **You should see** nothing arrive on the
    phone.
31. If a notification of Marcus's is still showing anywhere (a late one), tap it. **You should see** Browse, and nothing
    of Marcus's.
32. Go offline in a conversation, type a message and attach a file larger than 10 MB, and send. **You should see** your
    text and files still there, with the reason on the composer. Go online and send without the big file.

## Sitting 5: an auction, by ear

Find an auction: Browse > Filters > Format "Auction". Snipcap usually has no bids and starts at $8,000; if it has ended,
take another whose minimum bid is below $10,000.

33. As **your account**, open the auction. **You should see** "Time left", counting down, the minimum bid and "Place bid".
    Type the minimum, tap "Place bid" and confirm. **You should see** that you are the highest bidder.
34. Leave the page open. **You should see** the time left keep counting while you watch, and on the website, as Priya, the
    new bid at the listing.
35. Turn on VoiceOver (three clicks on the side button, as set up in stage 1). Swipe to the countdown. **You should hear**
    the time left in words, which changes at most once a minute, not every second.
36. Bid again with VoiceOver on. **You should hear** the result once, and focus should land on it, not at the top of the
    page. Type an amount below the minimum and press "Place bid". **You should hear** what is wrong, and focus should be on
    the amount.
37. As **Marcus**, with VoiceOver on, make an offer and decline a counter-offer as in sitting 2. **You should hear** the
    result after the sheet closes or the buttons go, and focus should be on that note.
38. Turn VoiceOver off. Set the largest text size (stage 1, step 47) and look at Browse's cards with their hearts, a
    category page, the listing page, the auction panel, the offer form, the NDA, the data room and Inbox. **You should
    see** all text in full, the heart never covering the stage, and nothing overlapping. Put the text size back.

## Sitting 6: a suspended account

39. In the app, be signed in as **your account**, with notifications allowed.
40. On the website as Priya, open `http://localhost:15173/admin/users`, find your account and suspend it with a reason.
41. In the app, pull down in Browse or open Inbox. **You should see** yourself signed out, and Account saying why. **You should
    see** no Product Exit notifications from now on.
42. On the website, reinstate your account. Log in on the phone again. **You should see** your Saved and Inbox as
    before, and, after Priya sends you a message, its notification again: the phone registered itself anew.

# Developer only

## Universal Links

Needs a signed Release build, a team with the Associated Domains capability, and the website live (see [Links that open
the app](../README.md#links-that-open-the-app); Debug builds never open these links). Reinstall after any change.

43. A listing link (`/listings/<slug>-<id>`) in a real email opens the listing in the app; a profile link (`/u/<id>`) the
    profile; a message notification email's link (`/messages/<id>`) the conversation. Logged out, the conversation link
    asks you to log in first.
44. A link to a listing that has been removed opens its page, which says so. A link the app doesn't have yet, such as a
    deal room from an email, opens the website, not the app.

## Push

45. A Debug build registers as `sandbox` and a TestFlight build as `production`: on the website's database, the
    `push_devices` row has the right `environment`, and a push arrives on each.
46. Turn notifications off in iOS Settings, then on: the app's Account > Preferences says so, with a link to Settings.
47. Sign out with the phone offline: the device stays registered until the server's session ends, so one more push may
    arrive; it opens Browse when tapped, never the old account's page.

## A slow connection

48. Settings > Developer > Network Link Conditioner, "Very Bad Network". Send an offer, a bid and a message, and sign an
    NDA: each says it's sending, never sends twice, and says where it stands when the answer is lost.
49. Open a large data-room file: it says it is loading, and Done while it loads leaves nothing behind: the next file opens normally and nothing appears in Files.
