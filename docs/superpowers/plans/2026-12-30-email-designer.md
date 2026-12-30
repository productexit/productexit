# Email Designer Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A usable admin Email page, a shared email design, block-built emails, and a weekly listing report that promotes the apps and featuring.

**Architecture:** `internal/emailtpl` owns everything about how an email is made: design, blocks, conversion of text to blocks, HTML and text output (pure functions, no database). `service/email_compose.go` is the one path that loads the stored edit and design and returns subject, text and HTML; every send uses it. The website edits JSON (blocks, design) and shows HTML that only the server makes.

**Tech Stack:** Go `text/template`, Postgres, React 19, TanStack Query, Zod, Tailwind. No new dependencies.

**Spec:** `docs/superpowers/specs/2026-12-30-email-designer-design.md`

## Global Constraints

- A stored design or email that fails to render falls back to the built-in one; an email is never lost to a design edit.
- Values never become markup. A web address inside a value becomes a link showing itself.
- Response fields the admin iPhone app reads stay: `key name description variables subject body customized updatedAt`, `emailConfigured`, preview `subject body`.
- Limits: 50 blocks, 1 to 4 stats, images PNG/JPEG/GIF up to 1 MB, colors `#rrggbb`.
- `admin_security_alert`: fixed text, built-in design.
- Contract changes go in `server/api/openapi.yaml`, then `npm run openapi:types`. Migration is `110_email_design.sql`.
- Actions are audited; writes need a fresh code (the existing `/admin` group), previews don't.

## Review Focus

1. A listing named `**Free** [x](https://evil.example)` prints those characters as typed (Task 2).
2. Two quick edits: the preview of the older one arrives last and must not replace the newer one (Task 5).
3. A block whose placeholder has no value (`FeatureURL` empty, no "show only when"): a button with an empty address is left out, not rendered dead (Task 2).
4. Switching email or tab with unsaved changes asks first; saving and then switching doesn't (Task 5).
5. A stored block of an unknown type (after a rollback and roll-forward) falls back to the built-in email (Task 3).

---

### Task 1: Weekly report data and wording

**Files:** Modify `server/internal/emailtpl/{emailtpl,reports}.go`, `server/internal/service/{analytics,promotions}.go`, `clients/web/src/features/promotions/feature-card.tsx`. Test `server/internal/service/analytics_test.go`, `server/internal/emailtpl/emailtpl_test.go`, `feature-card` test.

**Produces:** `Def.Optional []string` (placeholders that may be missing from older queued data; the renderer fills them with ""). `func featureOffer(ctx, db repos.DBTX, productID, listingID uuid.UUID, now time.Time) (*models.BoostOption, error)`, nil when nothing is on sale or the listing is featured by a placement (now or upcoming), homepage days or an active promotion. Data keys `FeaturePrice`, `FeatureDays`, `FeatureURL`; constants `emailtpl.AppStoreURL`, `emailtpl.GooglePlayURL`.

- [ ] Failing tests: `TestFeatureOffer` (none on sale → nil; shortest synced active placement at 999 usd → "$9.99", 7 days; bought placement, upcoming placement, promotion, homepage days → nil); `TestOldQueuedReportRenders` (data without the three keys renders, with no "front page").
- [ ] Implement. `FeatureURL` is the origin + `/studio/listings/<product>#feature`; the card gets `id="feature"` and scrolls into view and takes focus when it loads with that hash.
- [ ] Text body gains `{{if .FeaturePrice}}…{{end}}` and the two app links, wording from the spec.
- [ ] Tests pass; commit "Weekly report: offer featuring and link the apps".

### Task 2: Design, blocks and rendering (pure)

**Files:** Create `server/internal/emailtpl/{design,blocks,convert,render}.go` and tests. Replace `html.go`.

**Produces:**
- `type Design struct` (json): `LogoURL, LogoAlt string; LogoWidth int; PageColor, ContentColor, HeaderColor, HeaderTextColor, TextColor, LinkColor, ButtonColor, ButtonTextColor, Font string; ButtonRadius, ContentRadius int; HeaderAlign, FooterText string`. `DefaultDesign()`, `(Design) Validate(origin string) error`, `Fonts() []Font{Key, Label, Stack}`.
- `type Block struct` (json, `omitempty`): `Type, Text, URL, Alt, Label, Align, Color, TextColor, BorderColor, ShowIf string; Size, Width, Height, SpaceAbove, SpaceBelow int; Full, Paste bool; Stats []Stat{Value, Label}; Blocks []Block`. Types: `heading text button image stats box apps divider spacer`.
- `type Content struct { Subject, Body string; Blocks []Block }`, `(Def) Content() Content`, `(Def) ValidateContent(Content, origin string) error`.
- `BlocksFromText(body string) []Block`, `TextTemplate([]Block) string`.
- `type Rendered struct { Subject, Text, HTML string }`, `Compose(def Def, c Content, d Design, data map[string]string, footer, origin string) (Rendered, error)`. With no `c.Blocks`, text is exactly the rendered body and HTML comes from `BlocksFromText`.

**Algorithm for values:** execute the field with values of `type mark string` whose `String()` wraps the text in U+E000/U+E001 (stripped from input first), so truth tests and `eq` still work. Swap each wrapped value for an index token, escape and apply markup (`**bold**`, `*italic*`, `[label](address)`, `- ` lists) to the rest, then put values back escaped and linkified. In an address, a value is used only if it is http(s).

- [ ] Failing tests: values with markup and HTML in every block type print as typed; `javascript:` and empty addresses give no link and no button; `ShowIf`; `BlocksFromText` on all of `All()` keeps every word and the link, and a body with `{{if` is one block; `TextTemplate` round trip through `Render`; untouched text equals today's `Render` output; preference and unsubscribe links contrast ≥ 4.5 on white and on black; design rejects `red`, foreign image hosts, unknown fonts; limits.
- [ ] Implement. Table layout, inline styles, 600 px, `bgcolor` attributes beside CSS for Outlook, stats as table cells.
- [ ] Tests pass; commit "Emails: shared design and blocks, rendered on the server".

### Task 3: Storage, one send path, endpoints

**Files:** Create `server/migrations/110_email_design.sql`, `server/internal/service/{email_compose,email_design}.go`, `server/internal/repos/email_design.go`. Modify the services that call `renderEmail`, `admin_portal.go`, `repos/admin.go`, `storage/images.go`, `httpserver/{admin,server}.go`, `openapi.yaml`, `models`.

**Produces:**
- Migration: `email_templates.blocks JSONB` (null = text) and `email_design (id BOOLEAN PRIMARY KEY DEFAULT true CHECK (id), design JSONB, updated_by, updated_at)`.
- `composeEmail(ctx, db repos.DBTX, origin, key string, data map[string]string, footer string) (emailtpl.Rendered, error)`; replaces `renderEmail` everywhere, and `mailer.Send` for templates becomes `SendMessage` with HTML.
- `GET/PUT/DELETE /admin/email-design`, `POST /admin/email-design/preview {design, key}`, `POST /admin/email-design/test {design, key}`, `POST /admin/email-images` (multipart `file` → `{url}`), public `GET /email-images/{name}` (immutable, nosniff).
- Template list items gain `group, blocks, defaultBlocks, blocksSaved, editable`; edits accept optional `blocks`; preview returns `html` too.

- [ ] Failing tests: broken stored blocks, unknown block type and broken stored design each still send the built-in email; every direct send has an HTML part; `admin_security_alert` ignores the design; `PUT` without `blocks` is `409 EMAIL_HAS_BLOCKS` for a block email (saved or built in) and still works for a text one; saved `body` equals `TextTemplate(blocks)`; image upload refuses SVG and over 1 MB; design preview needs no fresh code; `TestEveryTemplateHasAGroup`.
- [ ] Implement, regenerate types, run `make test-server` and `golangci-lint run ./...`; commit "Email design and blocks: storage, endpoints, one send path".

### Task 4: Weekly report in blocks

**Files:** `server/internal/emailtpl/reports.go`, `clients/web/public/badges/{app-store,google-play}.png` (2x PNG of the official SVGs, made with Playwright's Chromium).

- [ ] Failing test `TestWeeklyReportBlocks`: with an offer, HTML has "Get seen on the front page", `$9.99`, the Feature it link and both store links; without one, no box in HTML or text.
- [ ] Set `Def.Blocks` as listed in the spec; `Body` is `TextTemplate(Blocks)`. Commit "Weekly report: built from blocks".

### Task 5: The Email page and block editor

**Files:** Create `clients/web/src/features/emails/` (`api.ts`, `schemas.ts`, `template-list.tsx`, `template-editor.tsx`, `block-editor.tsx`, `block-fields.tsx`, `design-editor.tsx`, `email-preview.tsx`, `deliveries.tsx`, `contrast.ts`, tests). Modify `pages/admin/emails-page.tsx`, `app.tsx` (`/admin/emails`, `/admin/emails/:key`), `features/admin/api.ts` (email parts move out), `admin.test.tsx`, `e2e/a11y.spec.ts`.

- [ ] Failing tests: search narrows the list and groups show; a template opens at its address; add, move with buttons (focus stays on the moved block), edit, delete and save sends `blocks`; unsaved changes ask before leaving; a late old preview is ignored; the preview frame is sandboxed with no permissions; design save, restore and low-contrast warning; deliveries tests still pass.
- [ ] Implement. `?tab=design|deliveries`; preview debounced 400 ms; native drag and drop plus Move up / Move down; `beforeunload` and an in-page confirm guard unsaved changes.
- [ ] `npm run typecheck && npm run lint && npm test`; commit "Admin: new Email page with design and block editors".

### Task 6: Docs and checking the real thing

- [ ] AGENTS.md: a note on email design and blocks (compose through `composeEmail`, `Optional`, `Group`, the old app's rule).
- [ ] Run the stack, look at the page and rendered emails at desktop and phone width, run the accessibility checks and the admin Swift tests (`swift test` in `clients/admin-ios/AdminCore`).
- [ ] Whole-branch review, fix findings, push, open the pull request. The inbox test of the weekly report needs the live mail settings, so it is the owner's step after merging.
