import type { NDASection, NDASignature } from './schemas'

/** What a section covers, as a buyer reads it in "Hidden until you sign: …". */
export function ndaSectionLabel(section: NDASection): string {
  switch (section) {
    case 'identity':
      return 'Product name, logo and links'
    case 'seller':
      return 'Seller’s name and profile'
    case 'description':
      return 'Description and reason for selling'
    case 'financials':
      return 'Revenue and costs'
    case 'traction':
      return 'Traction numbers'
    case 'media':
      return 'Photos and video'
    case 'tech':
      return 'Tech stack and infrastructure'
    default: {
      const exhaustive: never = section
      return exhaustive
    }
  }
}

/** The longer explanation sellers see when choosing what to hide. */
export function ndaSectionHelp(section: NDASection): string {
  switch (section) {
    case 'identity':
      return 'Buyers see “Confidential listing”. Your tagline and category still show, so keep them generic.'
    case 'seller':
      return 'Buyers see “Confidential seller” on the listing and in messages. They still see your full name when they open the NDA to sign it. Don’t mention your name in the description.'
    case 'description':
      return 'The About section and why you’re selling.'
    case 'financials':
      return 'MRR, revenue history, customers, churn, retention and monthly costs.'
    case 'traction':
      return 'Waitlist and other pre-revenue numbers.'
    case 'media':
      return 'Screenshots and the featured video.'
    case 'tech':
      return 'Tech stack, languages, services and repository stats.'
    default: {
      const exhaustive: never = section
      return exhaustive
    }
  }
}

/** ndaSectionHelp for a YouTube channel, which hides other facts under the same sections. */
export function ndaChannelSectionHelp(section: NDASection): string {
  switch (section) {
    case 'identity':
      return 'Buyers see “Confidential listing” and no channel link. Your tagline, category and niche still show, so keep them generic.'
    case 'description':
      return 'The About section, content notes and why you’re selling.'
    case 'financials':
      return 'Monthly revenue and profit, and the date staff reviewed them.'
    case 'traction':
      return 'Subscribers and monthly views.'
    case 'seller':
    case 'media':
    case 'tech':
      return ndaSectionHelp(section)
    default: {
      const exhaustive: never = section
      return exhaustive
    }
  }
}

export function ndaStatusLabel(status: NDASignature['status']): string {
  switch (status) {
    case 'pending':
      return 'Awaiting your review'
    case 'approved':
      return 'Details shared'
    case 'declined':
      return 'Declined'
    default: {
      const exhaustive: never = status
      return exhaustive
    }
  }
}

export function ndaStatusTone(status: NDASignature['status']): string {
  switch (status) {
    case 'pending':
      return 'bg-orange-50 text-orange-800'
    case 'approved':
      return 'bg-emerald-50 text-emerald-800'
    case 'declined':
      return 'bg-slate-100 text-slate-600'
    default: {
      const exhaustive: never = status
      return exhaustive
    }
  }
}
