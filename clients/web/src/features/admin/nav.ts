import type { StaffQueues } from './listings-api'

export type QueueKey = keyof StaffQueues

export type AdminNavItem = {
  to: string
  label: string
  /** One line on the home page's directory: what you do there. */
  hint: string
  adminOnly: boolean
  /** Queue count shown as a badge beside the item. */
  badge?: QueueKey
  /** Match the path exactly (a parent of another item, like Billing of its catalog). */
  end?: boolean
}

export type AdminNavGroup = { label: string; items: AdminNavItem[] }

/**
 * The admin portal's sections, grouped by the job they serve. The sidebar and
 * the home page's directory both read this, so a new page goes here once.
 */
export const adminNav: AdminNavGroup[] = [
  {
    label: 'Overview',
    items: [
      { to: '/admin', label: 'Home', hint: 'What needs attention', adminOnly: false, end: true },
      { to: '/admin/kpis', label: 'KPIs', hint: 'Signups, GMV, revenue, queues', adminOnly: true },
    ],
  },
  {
    label: 'Moderation',
    items: [
      { to: '/admin/listings', label: 'Listings', hint: 'Review, flag, take down', adminOnly: false, badge: 'pendingReview' },
      { to: '/admin/disputes', label: 'Disputes', hint: 'Issues raised on deals', adminOnly: false, badge: 'openDisputes' },
      { to: '/admin/reports', label: 'Message reports', hint: 'Reported messages', adminOnly: false, badge: 'openReports' },
      { to: '/admin/review-reports', label: 'Review reports', hint: 'Reported reviews', adminOnly: false, badge: 'openReviewReports' },
      { to: '/admin/proof-of-funds', label: 'Proof of funds', hint: 'Check buyer statements', adminOnly: true },
      { to: '/admin/channel-reviews', label: 'Channel revenue reviews', hint: "Check sellers' revenue exports", adminOnly: true },
    ],
  },
  {
    label: 'People',
    items: [
      { to: '/admin/users', label: 'Accounts', hint: 'Look up, suspend, grant roles', adminOnly: true },
      { to: '/admin/leads', label: 'Managed sale inquiries', hint: 'Seller enquiries, fees and brokers', adminOnly: true },
      { to: '/admin/reviews', label: 'Assisted due diligence', hint: 'Reviewer assignments', adminOnly: false },
      { to: '/admin/valuation-leads', label: 'Valuation leads', hint: 'Calculator sign-ups', adminOnly: true },
      { to: '/admin/newsletter', label: 'Weekly emails', hint: 'Digest and seller reports: times, tests and signups', adminOnly: true },
      { to: '/admin/waitlist', label: 'Waitlist', hint: 'Launch mode and signups', adminOnly: true },
      { to: '/admin/referrals', label: 'Referrals', hint: 'Flagged referrals and payouts', adminOnly: true },
    ],
  },
  {
    label: 'Billing',
    items: [
      { to: '/admin/billing', label: 'Revenue', hint: 'Purchases, refunds, review calls', adminOnly: true, end: true },
      { to: '/admin/billing/catalog', label: 'Catalog and entitlements', hint: 'Plans, prices, grants', adminOnly: true },
      { to: '/admin/boosts', label: 'Boosts', hint: 'Review, launch and report paid ads', adminOnly: false, badge: 'boostsToReview' },
    ],
  },
  {
    label: 'Content',
    items: [
      { to: '/admin/emails', label: 'Email', hint: 'Templates and deliveries', adminOnly: true },
      { to: '/admin/legal', label: 'Legal documents', hint: 'Terms, privacy, fees', adminOnly: true },
      { to: '/admin/case-studies', label: 'Success stories', hint: 'Write up consented sales', adminOnly: true },
      { to: '/admin/categories', label: 'Category pages', hint: 'Landing-page intros', adminOnly: true },
      { to: '/admin/social', label: 'Social posts', hint: 'New listings on Facebook and X', adminOnly: false },
    ],
  },
  {
    label: 'Platform',
    items: [
      { to: '/admin/settings', label: 'Settings', hint: 'Identity checks, channel listings', adminOnly: true },
      { to: '/admin/integrations', label: 'Integrations', hint: 'Stripe, Checkr, Escrow.com, Turnstile, email', adminOnly: true },
      { to: '/admin/api-keys', label: 'API keys', hint: 'Partner access to listings', adminOnly: true },
      { to: '/admin/audit', label: 'Audit log', hint: 'Money, roles, and other changes', adminOnly: true },
    ],
  },
]

/** The groups and items this person may open; empty groups are dropped. */
export function visibleAdminNav(isAdmin: boolean): AdminNavGroup[] {
  return adminNav
    .map((g) => ({ ...g, items: g.items.filter((i) => isAdmin || !i.adminOnly) }))
    .filter((g) => g.items.length > 0)
}

/** The section a path belongs to (longest match), for the page's breadcrumb. */
export function adminSectionFor(pathname: string): { group: AdminNavGroup; item: AdminNavItem } | null {
  let best: { group: AdminNavGroup; item: AdminNavItem } | null = null
  for (const group of adminNav) {
    for (const item of group.items) {
      const match = item.end ? pathname === item.to : pathname === item.to || pathname.startsWith(`${item.to}/`)
      if (match && (!best || item.to.length > best.item.to.length)) best = { group, item }
    }
  }
  return best
}
