// Sibling of contract-drift.test.ts for the domains outside deals: listings,
// offers, NDAs, identity and plans. Each enum is read from the last migration's
// CHECK constraint, from the Go constants and from the Zod schema the page uses,
// and the three must list the same values. No database is needed.
import { describe, expect, it } from 'vitest'
import { kycStatusSchema } from '../admin/api'
import { assetTypeSchema, channelPlatformSchema, listingTypeSchema } from '../marketplace/schemas'
import { listingPlanSchema } from '../promotions/schemas'
import { channelReviewStatusSchema, listingStatusSchema, noDomainKindSchema, offerSchema, productStageSchema } from '../studio/schemas'
import { NDA_SECTIONS, listingNdaSchema, ndaModeSchema } from '../nda/schemas'

const migrations = import.meta.glob<string>('../../../../../server/migrations/*.sql', { query: '?raw', import: 'default', eager: true })
const models = import.meta.glob<string>('../../../../../server/internal/models/*.go', { query: '?raw', import: 'default', eager: true })

/**
 * The allowed values of every check that is only `column IN (...)`, as the last migration leaves
 * them. A check that also tests something else (`... OR published_at IS NOT NULL`) is not an enum.
 */
function databaseEnums(): Map<string, string[]> {
  const enums = new Map<string, string[]>()
  for (const path of Object.keys(migrations).sort()) {
    const sql = migrations[path]!.replace(/--.*$/gm, '')
    for (const statement of sql.split(';')) {
      const table = /^\s*(?:CREATE|ALTER) TABLE (?:IF (?:NOT )?EXISTS )?(\w+)/i.exec(statement)?.[1]
      if (!table) continue
      for (const m of statement.matchAll(/CHECK\s*\(\s*(\w+)\s+IN\s*\(\s*('[^)]*')\)(?=\s*(?:[,)]|$))/gi)) {
        enums.set(`${table}.${m[1]}`, [...m[2]!.matchAll(/'([^']*)'/g)].map((v) => v[1]!))
      }
    }
  }
  return enums
}

/** String constants in the Go models whose names match `name`, e.g. /^Offer[A-Z]\w*$/. */
function goConstants(name: RegExp): string[] {
  const values = Object.values(models).flatMap((go) =>
    [...go.matchAll(/^\s*(\w+)\s*=\s*"([^"]*)"/gm)].filter((m) => name.test(m[1]!)).map((m) => m[2]!),
  )
  return values
}

const sorted = (values: Iterable<string>) => [...new Set(values)].sort()
const database = databaseEnums()

interface Domain {
  /** Database column, or null when the value has no CHECK constraint. */
  column: string | null
  /** Go constants, or null when the server has no constant set for it. */
  go: RegExp | null
  web: readonly string[]
}

const domains: Record<string, Domain> = {
  'listing status': { column: 'listings.status', go: /^Listing(Draft|PendingReview|Published|UnderOffer|Ended|Sold|Withdrawn|Removed)$/, web: listingStatusSchema.options },
  'listing format': { column: 'listings.listing_type', go: /^ListingType(Fixed|Auction)$/, web: listingTypeSchema.options },
  'offer status': { column: 'offers.status', go: /^Offer(Pending|Accepted|Declined|Withdrawn|Countered|Expired)$/, web: offerSchema.shape.status.options },
  'NDA mode': { column: 'products.nda_mode', go: /^NDA(None|Builtin|Custom)$/, web: ndaModeSchema.options },
  'NDA signature status': { column: null, go: /^NDAStatus\w+$/, web: listingNdaSchema.shape.status.options },
  'NDA sections': { column: null, go: /^NDASection\w+$/, web: NDA_SECTIONS },
  'KYC status': { column: 'users.kyc_status', go: /^KYC(Unverified|Pending|Verified|Rejected)$/, web: kycStatusSchema.options },
  // Go has no constant for 'building' (a product that is not a listing yet), so only the database is compared.
  'product stage': { column: 'products.stage', go: null, web: productStageSchema.options },
  'no-domain kind': { column: 'products.no_domain_kind', go: /^NoDomain(BrowserExtension|MobileApp|APIOnly|Other)$/, web: noDomainKindSchema.options },
  'asset type': { column: 'products.asset_type', go: /^Asset(WebApp|MobileApp|BrowserExtension|API|Company|SocialChannel|Other)$/, web: assetTypeSchema.options },
  // Go has one constant for it, declared on its own, so only the database is compared.
  'channel platform': { column: 'channel_details.platform', go: null, web: channelPlatformSchema.options },
  'channel review status': { column: 'channel_revenue_reviews.status', go: /^ChannelReview(Pending|Approved|Declined|Withdrawn|Superseded)$/, web: channelReviewStatusSchema.options },
  'listing plan': { column: 'listings.plan', go: /^Plan(Basic|Plus|Premium)$/, web: listingPlanSchema.options },
}

describe('enums outside deals match the server', () => {
  it.each(Object.entries(domains).filter(([, d]) => d.go))('%s: Go constants and web schema agree', (_name, d) => {
    const fromGo = goConstants(d.go!)
    expect(fromGo.length).toBeGreaterThan(0)
    expect(sorted(d.web)).toEqual(sorted(fromGo))
  })

  it.each(Object.entries(domains).filter(([, d]) => d.column))('%s: database check and web schema agree', (_name, d) => {
    expect(sorted(d.web)).toEqual(sorted(database.get(d.column!) ?? []))
  })
})
