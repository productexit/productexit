# Phone checklist, stage 1

How the app looks, sounds and feels on a real iPhone, which no test can tell.

**With the phone** is for anyone: four sittings of about ten minutes, the most important first. You can stop after any
of them. **Developer only**, at the end, needs a server or an app set up in a special way.

For each step, do what it says and check that you see what comes after "**You should see**". If you see something else,
write down the step's number and what happened, with a screenshot if you can. Then go on.

# With the phone

## Before you start

Someone has to have put the app on the phone and started the website on the Mac, as in the
[README](../README.md#first-run-on-your-phone). The phone and the Mac must be on the same Wi-Fi. "The website" below
means `http://localhost:5173` in the Mac's browser.

You also need pen and paper for three passwords. Make them up, at least 12 characters each. Common ones are refused.

- **Password A**: for creating the account.
- **Password B**: from step 13 on.
- **Password C**: from step 21 on.

No email arrives from this test setup. That's expected, also where the app says it sent one.

**Two-factor codes.** Once two-factor is on (step 10), logging in always asks for a code. A few other actions ask for
one too, but only if you haven't entered a code **in the last ten minutes**, on the phone or the website. The steps say
what to expect. Each code works once: if one was just used, wait for the next.

**Going offline** means: open Control Centre, turn on airplane mode, and check that Wi-Fi is off too, because iPhones
often leave it on. **Going online** means turning both back.

## Sitting 1: an account, from nothing

1. Open the app. **You should see** listings, without being asked to log in.
2. Tap Saved, Inbox, Deals and Sell at the bottom. **You should see** one sentence on each about what will be there, and
   that it's on the website until then.
3. Tap the round picture at the top right. **You should see** Account, with "Log in" and "Create an account". If
   somebody is already logged in there, sign out first.
4. Tap "Create an account", then scroll down and tap "Create account" with nothing filled in. **You should see** the
   form jump back to the first empty field, with a red message there and under everything else that is missing.
5. Fill in a name, an email address (a made-up one such as `test1@example.com` will do) and password A. Use the
   keyboard's Next key to move on. **You should see** the keyboard never covering the field you're in.
6. Tap "Country of residence" and choose yours. **You should see** your phone's region at the top under "Suggested", and
   after choosing, everything you typed still there.
7. Tap "Read the Terms", look, and go back. Turn on both switches and tap "Create account". **You should see** the form
   close and your name in Account.
8. Tap your name, then "Add a photo" and "Choose from your photos". Pick one, drag it and pinch to zoom, then tap "Use
   this photo". **You should see** the photo move with your finger, not the page, and afterwards exactly the part that
   was inside the circle.
9. Still there, fill in first and last name and something under "About you", and tap "Save profile". Go back, then open
   it again. **You should see** "Profile saved.", and later what you typed.
10. Back in Account, tap Two-factor, then "Turn on two-factor". Tap "Open in authenticator": Passwords or your own
    authenticator app opens. Save it there, return to Product Exit, type the 6-digit code and tap "Turn on two-factor".
    **You should see** a list of recovery codes.
11. Tap Copy, then try to swipe the page down. **You should see** that it won't go away. Paste the codes into Notes:
    they're there. Return to Product Exit and tap "I've saved them" and "Yes, I'm done". **You should see** "Two-factor
    is on".
12. Back in Account, tap your name, change a word and save. **You should see** no request for a code.
13. Back in Account, tap Password. Enter password A, then password B twice, and tap "Change password". **You should
    see** "Password changed." and still be logged in. No code is asked for, because you entered one a moment ago.
14. Back in Account, scroll down and tap "Sign out", twice. Then "Log in" with your email and **password B**. **You
    should see** a request for a code, and after it your account, with the photo.

## Sitting 2: blocking, the code prompt, and deleting

Start at least ten minutes after the last code you entered. Your password is now **B**.

15. Open Account, then "Blocked people". **You should see** "You haven't blocked anyone", and how to block someone.
16. Go back and tap Password. Type a wrong current password, then password C twice, and tap "Change password". **You
    should see** "Confirm it's you" slide up **on top of** everything, asking for a code.
17. Tap Cancel there. **You should see** the form again with a message to confirm it's you, and what you typed still
    there.
18. Tap "Change password" again and enter a code. **You should see** "Current password is incorrect." at the first
    field.
19. Tap "Forgot password?" below it. **You should see** your email already filled in. Don't send it, go back. **You
    should see** what you typed still there.
20. On the Mac, log in to the website with your email, **password B** and a code.
21. On the phone, **clear "Current password"**, which still has the wrong one, and type password B there. The other two
    fields still have password C. Tap "Change password". **You should see** "Password changed." with no code asked for,
    and still be logged in. It is **password C** from now on.
22. Reload the website on the Mac. **You should see** that it has logged you out. Log in again with password C and a
    code.
23. On the website, open `http://localhost:5173/u/00000000-0000-4000-8000-00000000d3e0`, the page of Priya, a made-up
    seller. Click Block, and Block again.
24. On the phone, open Account, "Blocked people". **You should see** Priya, with initials or a photo and a button
    "Unblock".
25. Tap Unblock. **You should see** a question that says what it does. Tap Cancel: nothing changes.
26. Go offline. Tap Unblock, and Unblock again. **You should see** Priya still there, and a red message that says so and
    why.
27. Go online. Tap Unblock, and Unblock again. **You should see** Priya disappear, and "Priya N. is unblocked."
28. Back in Account, tap "Delete account". Type password C and the word DELETE, then tap "Forgot password?" instead of
    deleting. **You should see** your email filled in. Go back. **You should see** password and DELETE still there.
29. Tap "Delete my account". **You should see** yourself logged out, and the date the account will go, with how to keep
    it. If it's more than ten minutes since your last code, it asks for one first.
30. Log in with password C and a code. **You should see** your account as before. Logging in cancelled the deletion.

## Sitting 3: the details

Your password is **C**, and you're logged in on the phone.

31. Account > your name: type something, then tap Back. **You should see** "Leave without saving?". Tap "Keep editing",
    then try to swipe the sheet down: it stays. Go back and tap "Discard changes".
32. Tap "Change photo" and try a picture taken sideways, then one from the camera and one from Files. **You should see**
    them the right way up. If you like, refuse the camera when iOS asks: **you should see** a way to Settings.
33. Account > "Emails and currency": flip two switches quickly. **You should see** both stay as you put them, also after
    going back and opening it again, with no old "Saved" left on screen.
34. Go to the Home Screen. On the Mac, log in to the website again with password C and a code: step 29 logged it out
    too. There, open `http://localhost:5173/studio/settings` and turn a **different** email off, and save. Return to
    the app. **You should see** that switch now off too. Flip another one: the first stays off.
35. Choose another currency under "Show prices in", and look at Browse. **You should see** prices in it, marked
    approximate. If they don't change, the Mac may have no exchange rates yet.
36. Account > "Help and legal". Tap "Email support". **You should see** your mail app, or "Address copied" if there is
    none. Open the Privacy Policy. The Guides don't work in this test app: skip them.
37. Account > Identity, then "Verify with Stripe". **You should see** that it isn't available at the moment. That's
    right for this setup.
38. Account > "Download your data", then "Request my data". Go back while it builds, and open it again after a minute.
    **You should see** "Your copy is ready." Save the ZIP to Files and open it there. You can ask once a day.
39. Account > Two-factor > "Replace recovery codes", and enter a code. With the new codes on screen, swipe up slowly to
    the app switcher. **You should see** the codes covered there.
40. Return and tap Copy. Wait a little over two minutes, then paste into Notes. **You should see** that nothing is
    pasted. Tap "Save or share": **you should see** no Copy among the choices. Finish with "I've saved them".
41. Tap "Turn off two-factor", go offline, enter a code and tap the button. **You should see** a message that Product
    Exit can't be reached, and the way back still working. Go online. Leave two-factor on.
42. Go offline, close the app completely (swipe it up in the app switcher), open it and tap the picture at the top.
    **You should see** "Couldn't sign you in" with "Try again", and not that you're logged out. Go online and tap "Try
    again": your account is back.
43. Go offline with the app open, close Account and open it again. **You should see** "Couldn't load" beside Two-factor.
    Open "Emails and currency" and pull down: it says it may be out of date. Open "Blocked people": an error with "Try
    again". Go online, tap that: it loads.
44. Sign out. Tap "Log in", enter your email and password C, and at the code tap "Back to log in". Enter them again, now
    with the code. **You should see** your account.
45. Sign out. Tap "Log in", type your email, tap "Forgot password?", then go back. **You should see** your email still
    there. Tap "New here? Create an account" and type a name, then switch to login and back. **You should see** the name
    still there. In the list of countries, search "uk", then "cote": the United Kingdom and Côte d'Ivoire come up. In
    the Terms, tap a link to another document: it opens. Swipe the sheet down: it stays. Cancel closes it.
46. Log in as `marcus@productexit.invalid` with the password `productexit-demo`, and try to delete **that** account,
    with the same password and DELETE. **You should see** "Something to finish first" and a list, and that nothing has
    changed. Sign out.

## Sitting 4: large text, and by ear

In the app, log in with your own account, password C and a code. On the Mac, the website is still logged in from step
34; if not, log in there the same way. Then block Priya again, as in step 23.

47. In iOS Settings > Accessibility > Display & Text Size > Larger Text, turn on the larger sizes and slide to the end.
    In the app, look at Account and every page in it, "Blocked people" too. **You should see** all text in full, with
    nothing overlapping.
48. Sign out and look at "Create an account" and its Terms. **You should see** the same. Put the text size back and log
    in again.

VoiceOver reads the screen aloud. First set Settings > Accessibility > Accessibility Shortcut to VoiceOver: three clicks
on the side button then turn it on and off. With it on, swipe right to move to the next thing, and double-tap to press
it.

49. In Account, swipe through the whole page. **You should hear** a name for everything you can press.
50. Open "Blocked people". **You should hear** "Unblock Priya N." on the button. Unblock Priya. **You should hear**
    "Priya N. is unblocked."
51. Change the photo, and on "Adjust your photo" swipe up or down on the picture. **You should hear** ways to move it.
    Double-tap does the one you heard.
52. At least ten minutes after your last code, open Password. With VoiceOver off, type password C as the current one,
    and any new password of at least 12 characters twice. Turn VoiceOver on and press "Change password". **You should
    hear** "Confirm it's you", and not be able to reach anything behind it. Press Cancel: your password is still C.
53. Sign out, open "Create an account" and press "Create account" with nothing filled in. **You should hear** how many
    things to fix, and the first one. Swipe through the form: the missing country and switches say what is wrong too.

**With an iPad**, if it has the app too:

54. Log in there with password C and a code. Look at the tabs, Account, and the login form after signing out, upright
    and sideways. **You should see** nothing cut off. Try to open a second Product Exit window beside the first. **You
    should see** that iPadOS doesn't offer one.

# Developer only

## Email

Run `SKIP_EMAIL_VERIFICATION=false make dev`. As `priya@productexit.invalid`, who must turn on two-factor first, set the
`SMTP_*` and `EMAIL_FROM` values at `/admin/integrations` to a mail server whose messages you can read. Then create an
account in the app.

55. The "Confirm your email" banner sits under the status bar, also in landscape, **on an iPad**, and at the largest
    text size. Resend twice within a minute: the long message shows in full.
56. Tapping the banner opens the confirm sheet, and so does "Confirm your email" over Account. The keyboard works in
    "Wrong address? Change it". After closing it, the app takes touches and typing as before.
57. Open the emailed link in a browser logged in as that account, with the sheet open: within ten seconds it says
    confirmed and names the address. Again with another account and the app in the background. The banner goes.
58. Change the email from Account, with two-factor on and more than ten minutes since the last code: the code prompt
    shows above the sheet, then the confirm sheet above Account.
59. With VoiceOver, focus moves into the confirm sheet and back, nothing beneath can be reached, and the result of
    Resend is spoken.
60. Reset a password from the emailed link. It opens the website. The app is logged out, and two-factor is off.

## A slow connection

61. Settings > Developer > Network Link Conditioner, "Very Bad Network". Turn two-factor on, and replace the recovery
    codes: while the code is checked there is no Back and no swiping away. Both return after a wrong code. Turn it off
    again.
62. With the phone off every network, add a profile photo that is only in iCloud: it says the photo couldn't be loaded.

## Special server setups

63. **A Stripe test key** (`STRIPE_SECRET_KEY`): Identity opens Stripe's page inside the app. Finish or leave it, tap
    Done: the page shows how it stands.
64. **Cloudflare's bot check** (`TURNSTILE_SITE_KEY`, `TURNSTILE_SECRET_KEY`; most simply on the live website): it shows
    on signup and login. With VoiceOver, **every** try that doesn't pass is spoken, once each, also when it is the same
    problem twice in a row.
65. **New Terms that must be accepted again**, in a throwaway database (a real version needs 14 days' notice, see
    `docs/runbooks/legal-publish.md`): the sheet can't be swiped away, and the documents open. "I agree" in airplane
    mode gives a message and a retry. Sign out works.
66. **No Terms in force**, in a throwaway database: signup says you can't create an account right now. "Try again" shows
    a spinner, then says what happened.

## The live website

Needs a signed Release build, a team with Associated Domains, and the website change live. **A password on the whole
site (Caddy's `basic_auth`, which `docs/DEPLOYMENT.md` suggests before launch) stops links from opening the app**:
Apple's servers must be able to fetch `/.well-known/apple-app-site-association`, so leave that path out of it. Do the
checks in [Links that open the app](../README.md#links-that-open-the-app) first, and reinstall the app after any change.

67. `codesign -d --entitlements - ProductExit.app` names the right host.
68. The link in a real email opens the app: logged in, logged out, with the app not running, and as another account.
69. Open it while Account is up, with the signup form half filled in, with the password-reset page open, and while a
    code is asked for. The login form appears with the reason under its title; the code form stays, with the reason.
    VoiceOver says the reason. Back on signup, what was typed is still there.
70. Without the app, the link opens the website.
71. Signup offers a strong password and saves it with the email. Login fills it in.
72. The guides in "Help and legal" open the website.
