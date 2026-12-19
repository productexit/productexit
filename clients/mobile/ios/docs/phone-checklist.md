# Phone checklist, stage 1

What only a real iPhone can show. Set it up as in the [README](../README.md#first-run-on-your-phone). Walk through it in
order: later steps use the account you make in the first ones. Write down what didn't happen as it says here.

Parts 1 to 9 need only `make dev`. Leave these for the parts that say how to get them:

- **An email arriving**, and the "Confirm your email" banner: part 10. `make dev` sends no email and counts every address
  as confirmed.
- **Stripe's page** (a Stripe key), **the bot check**, **updated terms**: part 11.
- **Links that open the app**, and the password saved for the website's own address: part 12, in production.

Good to know:

- The server asks for a fresh two-factor code only if the last one is over ten minutes old. Turning two-factor on and
  logging in with a code both count.
- Ten logins per email in 15 minutes, five signups an hour, one data export a day.
- "Airplane mode" below means with Wi-Fi off too: iPhones can keep it on.
- Demo buyer: `marcus@productexit.invalid` / `productexit-demo`.

## 1. Signed out

1. Open the app. No login is asked for. Browse shows listings. Saved, Inbox, Deals and Sell say what will be there and
   that it's on the website until then.
2. The photo at the top of each tab opens Account, and Done closes it. Signed out, it offers Log in, Create an account and
   Help, and the first two open over it.

## 2. Create an account

3. Submit the empty form. It scrolls to the first problem and puts the cursor there.
4. Next moves through the fields, and the keyboard never covers the one you're in.
5. Country starts empty. The picker has the phone's region under "Suggested", then all countries. Search "uk" and "cote".
   Choose one, open it again: it opens there. Everything typed is still there afterwards.
6. Open the Terms and the Privacy Policy, and follow a link from one to the other.
7. Switch to login and back: the email stays. Swiping down doesn't close the sheet once something is typed; Cancel does.
8. Finish with an address you own, or a made-up one ending in `.invalid`. The sheet closes and Account shows you.

## 3. Profile, photo and settings

9. Every row of Account opens its page and comes back.
10. Profile: type something, tap Back: it asks. Swiping the sheet down does nothing. Save, reopen: it's there.
11. Photo: from the library, the camera and Files. Try a sideways one, and one only in iCloud with no connection. Refuse
    the camera once: it leads to Settings. Dragging the crop doesn't scroll the page, and the saved photo matches the circle.
12. Emails and currency: flip two switches quickly, both stay. Leave and come back: no old "Saved" or error is left.
13. With the app in the background, turn another email off on the website. Return: the switch follows. Change a different
    one: the first stays off.
14. Change "Show prices in": Browse follows.
15. Help: your mail app opens, or without one the address is copied. The legal documents open. Guides go to the API's
    address in a Debug build and don't work there: skip them.

## 4. Two-factor

16. Turn it on. "Open in authenticator" opens Passwords or your app. Come back and enter the code.
17. While a code is being checked there is no Back and no swiping away. Both return after a wrong code. A slow connection
    (Settings > Developer > Network Link Conditioner) makes this visible.
18. Open the app switcher on the key, and again on the recovery codes: both are covered.
19. Copy the codes and paste them into Notes: they're there. Wait two minutes, paste again: nothing. Save or share offers no
    Copy of its own. Share them to Notes. Try to swipe the codes away, then to leave without keeping them: it asks.
20. Save your profile: no code is asked for.

## 5. Blocked people

21. Account > Blocked people, before blocking anyone: it says so, and how to block someone.
22. On the website (`http://localhost:5173` on the Mac), log in as the same account, open Priya's profile at
    `/u/00000000-0000-4000-8000-00000000d3e0`, and choose Block.
23. On the phone, pull down on Blocked people: Priya is there, with a photo or initials.
24. Tap Unblock. It asks and says what it does. Cancel: nothing changes. Airplane mode on, Unblock: Priya stays, with the
    reason. Airplane mode off, Unblock: the row goes, and "Priya N. is unblocked." shows. The website agrees.
25. Airplane mode on, open the page afresh: an error with Try again, which works once you're back online.

## 6. Password

Start this ten minutes after your last two-factor code.

26. Change password, with the current one wrong. The two-factor prompt shows **above** the sheet. Cancel it: your password
    hasn't changed. Again, with a code: it says the current password is wrong and nothing has changed.
27. Then with the right one: it changes, you stay logged in here, and the website is logged out.
28. "Forgot password?" on this page: the email is filled in. Back: what you typed is still there.

## 7. A copy of your data

29. Request it, leave while it builds, come back: ready. Save it to Files, open the ZIP. The share sheet does offer Copy here.

## 8. Log out and in

30. Sign out, then log in: two-factor is asked for in the sheet. Cancel there goes back, and a second try works.
31. Forgot password, then Back to log in.
32. Airplane mode on, close the app fully and open it: it says it couldn't sign you in and offers to try again. It never
    shows you as signed out. With the app open and online, open Account in airplane mode: Two-factor says "Couldn't load",
    and recovers when Account is opened online. Emails and currency says it may be out of date when you pull to refresh.

## 9. Delete the account

33. Log in as the demo buyer, try to delete: what must be finished first shows in full. Log out.
34. Log in as your account and delete it, with the password and DELETE. You're signed out, and Account says the date and how
    to keep the account.
35. Log back in: the account is still there.

## Again, with the text at its largest

Settings > Accessibility > Display & Text Size > Larger Text, at the end of the scale.

36. The signup form, the Terms, every row of Account, Two-factor, and Blocked people with someone in it: nothing is cut off
    or overlaps.

## Again, with VoiceOver

37. Signup, submitted empty: the problem is spoken, also for the country and the switches. Then fill it in by ear.
38. Account and the crop screen: every control has a name, and the crop can be moved and zoomed with actions.
39. Blocked people: each button says whose it is. After unblocking, VoiceOver goes to "… is unblocked.", also for the last one.
40. The two-factor prompt: focus moves into it and back, and nothing beneath it can be reached.

## Again, on an iPad, if there is one

41. The tabs, Account and the sheets. The app offers no second window, and can't be split with itself.

## 10. Needs email

Run `SKIP_EMAIL_VERIFICATION=false make dev`, with `SMTP_HOST`, `SMTP_PORT`, `EMAIL_FROM` and the rest set at
`/admin/integrations` to a mail server whose messages you can read. The demo admin is
`priya@productexit.invalid`, who must turn on two-factor first. Then make another account in the app.

42. The banner is under the status bar, also in landscape and at the largest text size. Resend twice within a minute: the
    long message shows in full.
43. The confirm sheet opens, also over Account. The keyboard works in "Change it". After closing it, the app takes touches as before.
44. Open the emailed link in a browser on the Mac, logged in as that account, while the sheet is open: within ten seconds
    it says confirmed and names the address. Do it again with another account and the app in the background. The banner goes.
45. Change the email from Account, with two-factor on and over ten minutes since the last code: the code prompt shows above
    the sheet, then the confirm sheet above Account.
46. With VoiceOver: focus moves into the sheet and back, nothing beneath it can be reached, and the result of Resend is spoken.
47. Reset a password from the emailed link. It opens the website.

## 11. Needs something set up on the server

48. **A Stripe key** (`STRIPE_SECRET_KEY`, a test one): Identity opens Stripe's page in the app. Finish or close it, tap Done: the
    page shows how it stands. Without a key it says it isn't available, which you can check in any run.
49. **Turnstile**, Cloudflare's bot check (`TURNSTILE_SITE_KEY` and `TURNSTILE_SECRET_KEY`; most simply in production): it
    shows on signup and login. With VoiceOver, each try without passing it is spoken, and only once, also when the problem is the same twice.
50. **A new Terms version in force that must be accepted again** (`docs/runbooks/legal-publish.md`; a real one needs 14
    days' notice, so use a throwaway database): the sheet can't be swiped away, and the documents open. Airplane mode, I
    agree: a message and a retry. Sign out works.
51. **No Terms in force** (a throwaway database): signup says it is closed. Try again shows a spinner, then says what happened.

## 12. Needs production

A signed Release build, a team with Associated Domains, and the website change live. First the checks in
[Links that open the app](../README.md#links-that-open-the-app).

52. `codesign -d --entitlements - ProductExit.app` names the right host.
53. The link in a real email opens the app: signed in, signed out, with the app not running, and as another account.
54. Open it while Account is up, with the signup form half filled in, with the password-reset page open, and while a
    two-factor code is asked for. The login form appears with the reason under its title (the code form stays, with the
    reason). VoiceOver says the reason. Back on signup, what you typed is still there.
55. Without the app, the link opens the website.
56. Signup offers a strong password and saves it with the email. Login fills it in.
57. Help > Guides opens the website's guides.
