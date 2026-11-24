# 30 · Multi-currency and tax

**Priority:** P3 · **Size:** L · **Depends on:** 20

## Goal

Sellers and buyers outside the US see prices in a currency they understand. Platform fees carry the correct VAT or sales tax.

## Current state

- Money is `BIGINT` cents plus a `CHAR(3)` currency on listings, offers and deals. The listing default is USD. The web uses `formatMoney`.
- Escrow.com supports a limited set of currencies (USD, EUR, GBP, AUD, CAD). Confirm the current list with them.

## Stories

### 30.1 Listing currency

**Acceptance criteria**
- A seller can choose the listing currency from a supported list (`platform_settings.supported_currencies`), limited to what Escrow.com can settle.
- Offers and bids are always in the listing currency. The API rejects a mismatch (already partly enforced. Verify and test it).

### 30.2 Display conversion

*As a buyer, I want to see prices in my currency.*

**Acceptance criteria**
- `users.display_currency`, or guessed from the browser locale for visitors. Converted amounts are shown as "≈ €45,200" beside the original, always marked approximate.
- `fx_rates (base, quote, rate_numeric, as_of)` is refreshed daily from one provider (ECB reference rates are free) by a worker. Conversions use integer-safe arithmetic (`numeric` in SQL, `big.Rat` in Go). **Never floats.**
- Marketplace price filters convert the user's range into each listing's currency with that day's rate.

### 30.3 Tax on platform fees

**Acceptance criteria**
- Stripe Tax is enabled on Checkout (epic 20). Sellers and buyers enter a billing address and an optional VAT ID (validated by Stripe), and invoices show tax.
- The broker fee on Escrow.com: get guidance from an accountant on VAT for EU and UK sellers. If tax is due, issue a separate Product Exit invoice for the fee via Stripe Invoicing (not charged, just issued) when the deal completes, so sellers have a compliant document.
- `/legal/fees` (epic 08) states how tax applies.

## Out of scope

- Settling deals in a currency other than the listing's.
- Crypto.
