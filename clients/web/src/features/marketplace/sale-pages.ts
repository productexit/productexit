import { emptyFilters, type MarketplaceFilters } from './filters'
import { softwareTypes } from './kind'

export const SALE_PAGES_ROOT = '/software-businesses-for-sale'

type SaleQuestion = { question: string; answer: string }

export type SalePageContent = {
  path: string
  heading: string
  intro: string
  filters: MarketplaceFilters
  /** The page's own questions, shown before `saleQuestions`. */
  questions: readonly SaleQuestion[]
}

/**
 * The "for sale" pages. The API writes the same words and listings for crawlers
 * (server/internal/service/seo_sale_pages.go), and TestSalePagesMatchTheApp
 * there compares the two, so change them together.
 */
export const salePages: readonly SalePageContent[] = [
  {
    path: SALE_PAGES_ROOT,
    heading: 'Software businesses for sale',
    intro: 'Web apps, mobile apps, browser extensions, APIs and whole software companies for sale on Product Exit. Every sale is paid through escrow.',
    filters: { ...emptyFilters, assetTypes: [...softwareTypes] },
    questions: [],
  },
  {
    path: `${SALE_PAGES_ROOT}/under-5000`,
    heading: 'Software businesses for sale under $5,000',
    intro: 'Small software products with a price below $5,000: apps, SaaS and tools you can take over and grow.',
    filters: { ...emptyFilters, assetTypes: [...softwareTypes], maxPrice: 4999, currency: 'USD' },
    questions: [
      {
        question: 'What can I buy for under $5,000?',
        answer: 'Expect small or pre-revenue products. You are mostly paying for finished code, a design and a head start, not for an income.',
      },
    ],
  },
  {
    path: `${SALE_PAGES_ROOT}/mobile-apps`,
    heading: 'Mobile apps for sale',
    intro: 'iOS and Android apps for sale on Product Exit, with their price, stage and tech stack.',
    filters: { ...emptyFilters, assetTypes: ['mobile_app'] },
    questions: [],
  },
]

/** Answered on every "for sale" page. */
export const saleQuestions: readonly SaleQuestion[] = [
  {
    question: 'What do I get when I buy?',
    answer: 'What the listing says is included, such as the code, hosting, domain, accounts and brand files. Each item goes on a handover checklist that you confirm as it arrives.',
  },
  {
    question: 'How is my payment protected?',
    answer: 'Escrow.com holds your money during the handover. It pays the seller when you accept, or when the inspection period ends without a problem being raised there.',
  },
  {
    question: 'Are the revenue figures verified?',
    answer: 'Some are. Sellers can connect a payment provider such as Stripe, so the figure comes from the source. Each listing says whether its revenue is verified or self-reported. Pre-revenue listings have none to check.',
  },
  {
    question: 'What does it cost to buy?',
    answer: 'Browsing and making offers are free. The seller normally pays the success fee to Product Exit. Who pays the Escrow.com fee is shown before you pay.',
  },
]
