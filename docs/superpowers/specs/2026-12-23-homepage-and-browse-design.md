# Homepage and browse page

Approved in conversation on 2026-12-23. Mockup: "Product Exit homepage draft" (private artifact).

## Why

The homepage says the marketplace is only for software, but YouTube channels can be listed too. It also holds the
whole marketplace, which stops working at around 200 listings: "Load more" loses your place, and everything below
the list is out of reach.

## What

- **`/` is the pitch**: new headline, a "What changes hands" panel with a software/channel switch, tiles by type,
  a sample of the newest listings, a seller section for each kind, fees and escrow.
- **`/listings` is the marketplace** (it used to redirect to `/`): search, Everything / Software / YouTube channels
  tabs, filters that suit the tab, chips for the filters in use, sorting, and numbered pages (24 each) in the URL.
- Old filtered links (`/?category=…`) forward to `/listings` with their query.
- While channel listings are off (`channelListingsEnabled`), the tabs, the switch and the channel seller card are hidden.
- Channel revenue is "reviewed by staff", never "verified".

## Must not break

Version 1.0 of the iPhone app is in App Review. So: no API or `openapi.yaml` change, nothing changed in the files its
tests read in a way they notice, and `apple-app-site-association` stays as it is. It claims `/listings/*`, not
`/listings`, so links to the browse page must never have a trailing slash.

## Approaches

1. **Split into two pages (chosen).** Each page has one job, and `/listings` can be indexed by itself.
2. Keep everything on `/`. Less work, but the pitch ends up under a very long list.

## Not now

Channel-only filters (subscribers, views, revenue, monetized), which need the API, once there are about 20 channels.
Counts on the tabs, for the same reason. The iPhone app can follow this design in a later version.
