# Runbook: support inbox, rota and replies

## When to use

Setting up `support@productexit.com` before launch, onboarding someone to the
support rota, and answering a ticket. Launch item F-3.

Public help lives in four guides tagged `help` (`server/content/guides/`):
`/guides/deal-room`, `/guides/escrow-steps`, `/guides/disputes` and
`/guides/contacting-support`, linked from `/help`, the deal room, the escrow
card and the "Raise an issue" form. Link them in replies instead of rewriting
them, and update them when the code they describe changes.

**Owner to decide before launch** (marked _TBD_ below): the helpdesk tool, the
names on the rota, business hours and time zone, and the response targets
(currently proposed, not confirmed).

## 1. Set up the inbox

- [ ] Choose where `support@productexit.com` lands: a shared mailbox or a
      helpdesk (_TBD_). It must give each ticket an owner and a status, keep the
      thread history, and let more than one person reply as `support@`.
- [ ] Create the mailbox or group, and route it there. If it is a forward,
      check that replies go out **from** `support@productexit.com`, not a
      personal address.
- [ ] Shared access: every person on the rota signs in with their own account
      (no shared password), with two-factor on. Remove access the day someone
      leaves the rota.
- [ ] DNS for `productexit.com`:
  - [ ] MX points at the mail provider that receives `support@`.
  - [ ] SPF lists every service that sends as `productexit.com`: the
        transactional sender behind `SMTP_*` / `EMAIL_FROM`, and the
        helpdesk or mailbox provider. One SPF record only, under 10 lookups.
  - [ ] DKIM is set up for the helpdesk/mailbox **and** the transactional sender.
  - [ ] DMARC is published (start at `p=none` with reports, move to
        `quarantine` once both senders pass).
  - [ ] Send a test from the helpdesk to a Gmail and an Outlook address and
        check SPF, DKIM and DMARC pass in the headers.
- [ ] Turn on an auto-acknowledgement (text below). Make sure it does not reply
      to bounces, auto-replies or `noreply` senders (loop protection).
- [ ] Add tags/labels: `urgent`, `deal`, `escrow`, `dispute`, `account`,
      `security`, `billing`, `listing`, `other`.
- [ ] Send a test email from outside and confirm the on-call person sees it.
- [ ] Every person on the rota has a Product Exit account with role `support`
      (or `admin`), two-factor on (H-7), and has read this runbook and the four
      help articles.

### Two-factor for support staff (H-7)

Every staff route, reading included, refuses an account without two-factor
(`403 MFA_REQUIRED`), so a new support person turns it on under **Security**
before anything opens. Changing something, and opening files with personal
data, also asks for a fresh code when the last one is over ten minutes old.
Admins are emailed when a role, a user's two-factor or an integration setting
changes: a message about a change nobody made is an incident.
The admin portal doesn't show who has it off; an engineer
can list staff without it on the production database:

```sql
SELECT u.email, u.platform_role
  FROM users u LEFT JOIN user_mfa m ON m.user_id = u.id AND m.enabled_at IS NOT NULL
 WHERE u.platform_role IN ('support', 'admin') AND m.user_id IS NULL;
```

### Auto-acknowledgement text

> Subject: We received your message [ticket number]
>
> Thanks for contacting Product Exit. A person will reply, usually within one
> business day.
>
> If this is about a deal, please include the deal reference from the top of
> the deal room. If Escrow.com holds the money and its inspection period ends
> soon, reply with "Urgent" in the subject.
>
> We will never ask for your password, a two-factor or recovery code, card
> details, or for a payment outside Escrow.com.
>
> Help articles: https://productexit.com/help
>
> Product Exit support

## 2. Rota

Business hours: _TBD_ (for example Monday to Friday, 09:00 to 17:00, time zone
_TBD_). Outside them, only the on-call person watches for `urgent` and
`security` tickets.

| Week starting | Primary (works the inbox) | Backup | Admin on call (can suspend, resolve disputes) |
|---|---|---|---|
| _YYYY-MM-DD_ | _name_ | _name_ | _name_ |
| _YYYY-MM-DD_ | _name_ | _name_ | _name_ |

- The primary checks the inbox at the start, middle and end of each business
  day, and assigns every new ticket an owner and a severity.
- The primary also works the admin queues at `/admin/queues` (disputes, message
  reports, review reports, flags); see F-22 for queue owners.
- Handover at the end of the week: list open tickets, their owner and the next
  step, in the helpdesk or the team channel.
- Only admins can resolve disputes, suspend, reset two-factor, clear email
  suppression and requeue email. Support staff can read the admin queues,
  listings and disputes, and add dispute notes. Admin -> Users is admin only.

## 3. Response targets (proposed, owner to confirm)

Targets are for the **first human reply** in business hours, not resolution.
The public text in `/guides/contacting-support` promises only "usually within
one business day", with urgent problems first. Change both together.

| Severity | Examples | First reply | Update at least |
|---|---|---|---|
| **S1 urgent** | Escrow.com holds the money and the deal is blocked or the inspection period ends within 3 days; suspected fraud or payment outside Escrow.com; suspected account takeover; a security report; personal data exposed | 4 business hours (on call checks outside hours) | daily |
| **S2 deal or account** | Can't sign, can't fund, escrow status wrong after 15 minutes, dispute raised before funding, lost two-factor, locked out, suspended account appeal | 1 business day | every 2 business days |
| **S3 general** | How-to questions, listing help, billing and plan questions, feedback | 2 business days | when there is news |

A dispute raised in the deal room counts as a ticket even when nobody emails:
work `/admin/disputes` to the same targets (S1 if funded, S2 otherwise).

## 4. Escalation

| Situation | Go to |
|---|---|
| Escrow status in the deal room doesn't match Escrow.com after a refresh | [escrow-sync-stuck.md](escrow-sync-stuck.md) |
| Funded deal under dispute, parties can't agree | [dispute-refer-to-escrow.md](dispute-refer-to-escrow.md) (admin) |
| Fraudulent seller or buyer, scam reports, payment outside escrow | [suspend-fraudulent-seller.md](suspend-fraudulent-seller.md) (admin) |
| Users not receiving platform emails | [outbox-backlog.md](outbox-backlog.md); check the user's email suppression flag (Admin -> Users) |
| Questions about the Terms, Privacy or fees text | [legal-publish.md](legal-publish.md) and the owner; never interpret the law for a user |
| Webhooks failing (Stripe, Escrow.com, Resend, GitHub, Checkr) | [webhook-secret-rotation.md](webhook-secret-rotation.md) and engineering on call |
| Data loss or a restore | [backup-restore.md](backup-restore.md) and engineering on call |
| Security report or suspected breach | Engineering on call **at once**, whatever the hour. Don't discuss details by email beyond acknowledging it. |
| Anything that would need a manual database change | Engineering. Support never edits the database or moves a deal's status by hand. |

## 5. Canned replies

Change the bracketed parts. Never paste one party's email or the other party's
details into a reply.

**Escrow status not updating**

> Thanks. Escrow.com, not Product Exit, holds the money and runs each step:
> agreeing to the terms, paying, marking shipped, marking received and
> accepting. The deal room reads the status from Escrow.com and can lag by
> about 5 minutes. Please open the deal room and use "Check status" on the
> Escrow card. If it is still out of step with Escrow.com in 15 minutes, reply
> with the deal reference and the Escrow.com transaction number from that card
> and we'll look into it. Steps: https://productexit.com/guides/escrow-steps

**Can't sign an agreement**

> The usual reasons are: your email address isn't verified yet (use the link
> we sent, or resend it from the banner); a detail in "Details for the
> agreements" is still blank; or the deal asks for a two-factor code, which
> needs two-factor turned on under Account -> Security. If the agreement says
> it still has a blank only a lawyer can fill, that's on us. Reply with the
> deal reference and we'll follow up. Guide: https://productexit.com/guides/deal-room

**Dispute raised (acknowledgement)**

> We've seen the issue on deal [reference] and someone is reviewing the deal
> room now. While it's open, the handover is paused here. It does **not**
> pause Escrow.com: [buyer] if Escrow.com holds your payment, don't accept the
> transaction there, and raise the problem with Escrow.com before its
> inspection period ends. We'll post any update in the deal room as "Product
> Exit support" and by email. How it works: https://productexit.com/guides/disputes

**Asked for the other party's email or phone**

> We can't share either party's contact details with the other. Please use
> the messages in the deal room (or the listing's message thread): they're
> kept as the record of the deal if anything goes wrong.

**Lost two-factor device and recovery codes**

> We can start a two-factor reset for the account this email came from. You'll
> get an email. Log in on the website with your password, choose "Verify your
> identity instead", and complete the identity check (Stripe Identity).
> Two-factor is only removed after that check passes. We never ask for codes by
> email.

(Admin: there is no button yet; call
`POST /api/v1/admin/users/{userId}/mfa/reset` as an admin. Only start it for a
request from the account's own address.)

**Account suspended**

> Your account was suspended for the reason in the email we sent on [date].
> If you think this is a mistake, reply with anything that shows us why, and an
> admin will review it. [Do not add anything not in the suspension reason.]

**Not receiving emails**

> Please check spam and your notification settings. If your provider bounced
> our emails, we pause sending to that address; we've [cleared it / checked
> and it isn't paused]. Password reset and address confirmation emails are
> sent even when other emails are paused.

**Listing plan refund**

> Listing plans aren't refundable once the listing is published. [If the
> listing was removed through our error: we've flagged it for a refund, which
> an admin issues through Stripe.]

**Someone asked me to pay outside Escrow.com**

> Please don't send any money. Product Exit deals are paid only through
> Escrow.com, from inside your Escrow.com account. Reply with the listing or
> deal and the messages you received, and we'll review the account. (Mark the
> ticket S1 and follow suspend-fraudulent-seller.md.)

## 6. What support must never do

- Share one party's email address, phone number or other contact details with
  the other. Escrow.com has both addresses; Product Exit never passes them on.
- Disclose anything an NDA hides on a listing (identity, description,
  financials, traction, media, tech) to someone who hasn't been unlocked, even
  if they say they are the buyer. Check in the product, not on their word.
- Open a data room or a deal room outside the audited dispute view
  (`/admin/disputes/{id}`). Every open writes `deal.staff_viewed`; don't sign
  in as a user or ask for their password to look.
- Ask for passwords, two-factor or recovery codes, card numbers or bank logins,
  or ask anyone to pay outside Escrow.com.
- Promise a dispute outcome, a timing on Escrow.com's side, or a refund that
  isn't in the fees and refund rules.
- Move money, mark a deal funded or completed, or edit the database. Escrow.com
  moves money; the deal room follows it.
- Give legal or tax advice. Point to the Terms and suggest a lawyer.
- Reveal who reported a message, review or listing.
- Use the personal details in a ticket for anything but answering it.

## Verification

- A test email to `support@productexit.com` from an outside address gets the
  auto-acknowledgement within a minute and appears in the queue with an owner.
- A reply from the helpdesk arrives from `support@productexit.com` with SPF,
  DKIM and DMARC passing.
- Every rota member has role `support` or `admin` and two-factor on.

## Related code

- `server/content/guides/` (`deal-room.md`, `escrow-steps.md`, `disputes.md`,
  `contacting-support.md`; `TestShippedGuides` in `internal/guides` requires them)
- `clients/web/src/pages/help-page.tsx` (FAQ, contact box, help article list)
- `server/internal/service/deals.go` (`RaiseIssue`, `ResolveDispute`)
- `server/internal/service/escrow.go` (Escrow.com mirror)
- `server/internal/httpserver/admin.go` (`requireStaff`, `requireAdmin`)

## Tasks the system opens (Admin -> Billing)

- **Answer the payment dispute** (`payment_dispute`): a cardholder asked their
  bank for a payment back. What it bought is suspended until the bank decides.
  Answer it in Stripe before its deadline. Winning gives the purchase back by
  itself, except a boost, which has ended for good; losing counts as a full
  refund and cancels the subscription within the hour. Don't refund a disputed payment as well.
- **Check the Escrow.com transaction** (`escrow_mismatch`): the transaction's
  parties, currency, amount or success fee differ from the deal. If the task
  says the deal won't move, it stays where it is, whatever Escrow.com reports,
  until the transaction matches again. Contact both parties and Escrow.com
  before anyone pays or hands anything over. A wrong success fee alone doesn't
  hold up the sale.
