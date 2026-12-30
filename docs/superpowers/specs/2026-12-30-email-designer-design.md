# Email page, weekly report notes, and email design

## Why

The admin Email page is one column of 80+ templates with the editor inside the list and deliveries at the bottom, so it is slow to use. The owner also wants control over how emails look, not only their wording, and wants the weekly seller report to bring in app installs and featured placements.

## Goals

- Find, edit, preview and test any email quickly.
- Set one brand design that every email uses.
- Build each email from blocks that can be added, reordered and styled.
- Weekly listing report: links to both phone apps, and an offer to feature the listing at the live price.

## Not included

- Raw HTML editing, open or click tracking, A/B tests, new emails created in the admin, per-email themes, a version history.
- Redesigning the Weekly emails page (`/admin/newsletter`).
- The block editor in the admin iPhone app.

## Must never happen

- An email that can't be sent because of a design edit. A stored design or email that fails to render falls back to the built-in one, as text edits do today.
- A person's typed text (names, listing names, messages) becoming markup, or an address hidden behind other words. A web address inside a value still becomes a link that shows the address itself, as today: the digest and the alert emails depend on it.
- An unsubscribe link removed from an email that has one today, or a security notice an admin can hide.

## Approaches

1. **Shared design only.** Simple, but every email keeps the same inside layout.
2. **Shared design plus blocks per email. Chosen by the owner.** Real layout control, output that we test for mail clients, one place for the brand. Costs a block editor, and layouts are limited to the blocks.
3. **Raw HTML per email.** Total control, but breaks easily in Outlook and Gmail, and a brand change means 80+ edits.

For the page: a list beside an editor, chosen over adding search to the current list (keeps the awkward editor) and a page per email (slow to switch).

## The Email page

- Tabs: **Templates**, **Design**, **Deliveries**.
- **Templates:** a searchable list (name, description, subject), grouped by topic, with edited ones marked. The selected email opens beside it at its own address (`/admin/emails/<key>`). On a phone the list and the editor are separate screens with a way back.
- Groups: Offers, Auctions, Deals, NDAs and data room, Messages, Listings and boosts, Seller reports, Buyer alerts and digest, Reviews, Account and security, Team, Other. The server sends the group, and a test fails when a template has none.
- Leaving an email with unsaved changes asks first.
- **Deliveries** is today's table with its filter and requeue, unchanged.
- The preview is the real HTML in a sandboxed frame, at desktop or phone width, with a switch to the plain-text version. It updates shortly after typing stops.

## Shared design

One design applies to every email. Settings:

- Logo: an uploaded PNG or JPEG with alt text and a width, or the "Product Exit" text used today.
- Colors: page background, content background, header background, header text, text, links, button, button text.
- Font: a choice of mail-safe stacks (system, Arial, Georgia, Verdana, and similar).
- Button corners and content corners; header alignment.
- Extra footer text, shown above the preference and unsubscribe links. Those links are always added by the sender.

The built-in design is today's look. Colors are checked as hex. The page warns, without blocking, when text contrast is under 4.5:1. Preview uses any email, chosen from a menu. Save, test to me, and restore the default.

**Emails sent as text only today.** Password reset, address confirmation, sign-in and two-factor notices, suspension, team invitations, valuation reports and newsletter confirmation go out with no HTML part. They get one, so the design really does cover every email.

## Blocks

| Block | Settings |
|---|---|
| Heading | text, size, alignment, color |
| Text | text with bold, italic, links and lists; alignment, color, size |
| Button | label, address, alignment, color, text color, full width |
| Image | upload, alt text, width, alignment, optional link |
| Stats | 1 to 4 pairs of value and label |
| Box | background and border color, holding heading, text, button and image blocks (not another box) |
| App badges | App Store and Google Play badges; the addresses are fixed in code |
| Divider, Spacer | color; height |

- Every block has space above and below, and an optional "Show only when ... has a value", which picks one placeholder. The report's featuring box uses it.
- Placeholders work in every text field. A button or link address is `https://` text or a placeholder that holds a link.
- Blocks are reordered with drag and with Move up / Move down buttons, so the keyboard works.
- At most 50 blocks an email.
- **Existing emails open as blocks without a migration.** Text, built-in or already edited, is converted on read: a paragraph becomes a text block. The action link becomes a button, whether it stands alone or follows a line such as "Full analytics:" (that line stays as text). Nothing is stored until someone saves.
- **An untouched email** keeps its wording, and its plain-text version stays exactly as it is today. Its HTML changes in one way: about 70 emails that show a bare link get a button instead.
- The line "Or paste this link into your browser" is a setting of the button block: on for converted emails, off for new buttons.
- **Emails with template logic** (`{{if}}`, `{{range}}`, `{{with}}`; the boost results email, and any edit that uses it) are not split. The whole body opens as one text block and works as before.
- **Plain text is derived from the blocks** and always sent beside the HTML. It is also written to the existing `body` column, so an older release, after a rollback, still sends the right words.
- `admin_security_alert` keeps its fixed text and always uses the built-in design, so no color choice can hide it. The other security emails can be edited, as today.
- The preference and unsubscribe links pick a dark or light color by themselves, so they are readable on any background.
- Uploaded images are public, at an unguessable permanent address on our site, PNG, JPEG or GIF, 1 MB at most. They are never deleted by an edit, because sent emails still point at them. SVG is refused: Gmail doesn't show it. The store badges therefore need PNG copies of the official artwork.

## Weekly listing report

Built-in text becomes blocks:

1. Heading: the listing's name and "last 7 days".
2. Stats: views, watchers, inquiries, offers and bids. A line below has unique visitors, AI agent views and new watchers.
3. The tip.
4. Button: See full analytics.
5. Box, **Get seen on the front page**: "Feature {listing} on the Product Exit homepage for {days} days for {price}." with a Feature it button. A small line says the strip shows six at a time and takes turns.
6. **Get the Product Exit app**: one line and the two badges.

Rules:

- New placeholders: `FeaturePrice`, `FeatureDays`, `FeatureURL`. They come from the catalog when the report is built: the shortest featured placement that is active and synced.
- All three are empty, and the box is hidden, when nothing is on sale or the listing is already featured in any way (a placement bought, now or upcoming; a plan's homepage days; an admin's promotion).
- The price shows cents when it has them ($9.99).
- The button opens the listing in Studio at its Feature card. It never starts a checkout by itself.
- Reports queued before the release lack the new placeholders. They must still send, with the box hidden.
- If the live site has an edited version of this email, that edit stays. The owner restores the default to get the new one.

## Constraints

- **The admin iPhone app in use sends only `subject` and `body`.** Responses keep every field it reads. It may still save an email that is plain text. For one made of blocks, saved or built in (the weekly report), that save is refused with a message to edit it on the website, so an old app can't flatten a design.
- Admin only, with two-factor and a fresh code for writes, like the page today. Previews need no fresh code. Saves, resets and uploads are audited.
- HTML is made on the server only, with inline styles and table layout, for Gmail, Apple Mail and Outlook. The website never builds email HTML.
- `openapi.yaml` and the generated types change with the endpoints. New migration, 110.
- The frame that shows the preview must work under the site's CSP.

## Order of work

1. The new Email page (tabs, search, groups, addresses, HTML preview), and the report's data and wording.
2. The shared design, including HTML for the text-only emails.
3. Blocks, the block editor, and the report rebuilt in blocks.

Each step works by itself. They ship as one branch with a commit or more each.

## Done when

- Tests cover: escaping of values in every block, fallback on a broken stored design or email, text derived from blocks, every built-in template converting without losing words, the hidden featuring box, old queued reports, and the old app's save.
- The page passes the accessibility checks and works with the keyboard alone.
- A test of the weekly report has been looked at in a real inbox.

## Left to the builder

Storage shape, endpoint names, component structure, drag library or none, and exact spacing.
