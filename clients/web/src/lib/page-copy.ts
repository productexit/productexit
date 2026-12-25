/**
 * Text of /about, /valuation and /sold. The API writes the same words for
 * crawlers (server/internal/service/seo_page_copy.go), and
 * TestPageCopyMatchesTheApp there compares the two, so change them together.
 */
export type CopySection = { heading: string; body: string }
export type CopyFact = { label: string; text: string }

export const aboutIntro = 'Product Exit is a marketplace where people buy and sell software and YouTube channels. It is run by Lextures LLC.'

export const aboutSections: readonly CopySection[] = [
  { heading: 'What is sold here', body: 'Web apps, mobile apps, browser extensions, APIs, whole companies and YouTube channels. Some earn already and some have no revenue yet. Each listing says which.' },
  { heading: 'How a sale works', body: 'The buyer makes an offer or wins an auction. Both sides sign the agreements in a deal room. The buyer pays Escrow.com, and the seller hands everything over against a checklist. Escrow.com pays the seller when the buyer accepts, or when the inspection period ends without a problem being raised there.' },
]

export const aboutChecksIntro = 'Sellers can prove parts of their listing, and the listing shows the checks it has passed. Everything else is the word of the seller, so check it before you buy.'

export const aboutChecks: readonly CopyFact[] = [
  { label: 'Revenue', text: 'read from the payment provider of the seller: Stripe, Paddle, Lemon Squeezy or Dodo Payments.' },
  { label: 'Traffic', text: 'read from the Plausible account of the seller.' },
  { label: 'Domain', text: 'the seller proved they control it.' },
  { label: 'Identity', text: 'Stripe checked the ID of the person.' },
]

export const aboutLimits: CopySection = { heading: 'What we do not do', body: 'Product Exit is a venue. We are not the buyer or the seller in any sale, we never hold the purchase money, and we do not give legal, tax or investment advice.' }

export const valuationMethod = 'Small SaaS businesses usually sell for a multiple of their annual recurring revenue. We start from a typical multiple for your category, based on public small-business SaaS benchmarks until we have enough sales on Product Exit, then adjust it. The low and high figures are a fixed spread around the middle.'

export const valuationFactors: readonly CopyFact[] = [
  { label: 'Growth', text: 'growing revenue raises the multiple, and shrinking revenue lowers it.' },
  { label: 'Churn', text: 'losing 2% of revenue a month or less raises it. More than 5% lowers it.' },
  { label: 'Profit margin', text: '40% or more raises it. Under 10% lowers it.' },
  { label: 'Age', text: 'three years or more raises it. Under a year lowers it.' },
  { label: 'Owner time', text: '10 hours a week or less raises it. More than 40 lowers it.' },
  { label: 'Customers', text: 'one customer paying 20% of revenue or more lowers it.' },
  { label: 'Verified revenue', text: 'revenue read from the payment provider raises it.' },
]

export const valuationExample = 'Take a two-year-old SaaS with $5,000 in monthly recurring revenue, or $60,000 a year. It grows 30% a year, loses 3% of revenue a month and keeps a 50% profit margin. The owner works 15 hours a week, and the largest customer pays 15% of revenue. It starts at 3 times annual revenue, gains 0.18 for growth and 0.4 for margin, and ends at 3.58 times. That is about $215,000, in a range from $172,000 to $269,000.'

export const valuationCaveat = 'This is an estimate, not financial advice. What a buyer pays depends on the buyer and on diligence.'

export const soldReading: readonly CopyFact[] = [
  { label: 'Multiple', text: 'the sale price divided by a year of revenue, taken as 12 times the monthly recurring revenue on the day the deal closed. A business with no revenue has none.' },
  { label: 'Medians', text: 'shown once a category has 5 public sales, so one unusual sale does not set the figure.' },
  { label: 'Privacy', text: 'the seller chooses whether a sale is shown by name, anonymously or not at all.' },
]
