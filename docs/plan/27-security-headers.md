# 27 · Security headers

**Priority:** P3 · **Size:** S · **Depends on:** —

## Goal

Defence in depth against XSS, clickjacking, mixed content and downgrade attacks.

## Current state

`clients/web/nginx.conf` sets `X-Content-Type-Options: nosniff`, `Referrer-Policy: strict-origin-when-cross-origin` and `X-Frame-Options: DENY`. There is no CSP, HSTS or Permissions-Policy. `AGENTS.md` already notes the `frame-src` hosts any CSP needs.

## Stories

### 27.1 Content-Security-Policy

**Acceptance criteria**
- Ship it as `Content-Security-Policy-Report-Only` first for 2 weeks, with `report-to` pointing at `POST /api/v1/csp-report` (rate limited, logged, sampled). Then enforce it.
- The policy:
  ```
  default-src 'self';
  script-src 'self';
  style-src 'self' 'unsafe-inline';   # remove once inline styles are audited
  img-src 'self' data: blob:;
  media-src 'self' blob:;
  connect-src 'self';
  frame-src https://www.youtube-nocookie.com https://player.vimeo.com https://www.loom.com;
  frame-ancestors 'none';
  form-action 'self' https://checkout.stripe.com;
  base-uri 'self';
  object-src 'none';
  upgrade-insecure-requests
  ```
  Add any analytics host (epic 07) and the Stripe Identity or Checkout redirect origins as needed.
- An end-to-end smoke test loads the marketplace, a listing with video, the deal room and Studio with the CSP enforced, and fails on any console CSP violation.

### 27.2 Transport and isolation headers

**Acceptance criteria**
- `Strict-Transport-Security: max-age=31536000; includeSubDomains` (add `preload` after a month of no issues).
- `Permissions-Policy: camera=(), microphone=(), geolocation=(), payment=()`.
- `Cross-Origin-Opener-Policy: same-origin`.
- API JSON responses get `Cache-Control: no-store` on authenticated routes.

### 27.3 Upload hardening review

**Acceptance criteria**
- Confirm that every user-uploaded file served (avatars, logos, product images, attachments, NDA PDFs, data room) sends `X-Content-Type-Options: nosniff` and the correct `Content-Disposition`, and that SVG is either rejected or served as an attachment. Add tests.

## Out of scope

- A web application firewall (WAF).
