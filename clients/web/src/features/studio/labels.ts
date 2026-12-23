import type { ChannelReview, ListingStatus, Offer, StudioColumn } from './schemas'

/** Pipeline column names; also the names of the product stages they hold. */
export function columnLabel(c: StudioColumn): string {
  switch (c) {
    case 'building':
      return 'Building'
    case 'pre_revenue':
      return 'Pre-revenue'
    case 'post_revenue':
      return 'Post-revenue'
    case 'listed':
      return 'Listed'
    default: {
      const exhaustive: never = c
      return exhaustive
    }
  }
}

export function listingStatusLabel(status: ListingStatus): string {
  switch (status) {
    case 'draft':
      return 'Draft'
    case 'pending_review':
      return 'In review'
    case 'published':
      return 'Live'
    case 'under_offer':
      return 'Under offer'
    case 'ended':
      return 'Auction ended'
    case 'sold':
      return 'Sold'
    case 'withdrawn':
      return 'Withdrawn'
    case 'removed':
      return 'Removed'
    default: {
      const exhaustive: never = status
      return exhaustive
    }
  }
}

/** Badge colours for a listing status. */
export function listingStatusTone(status: ListingStatus): string {
  switch (status) {
    case 'published':
      return 'bg-brand-50 text-brand-700'
    case 'under_offer':
    case 'ended':
    case 'pending_review':
      return 'bg-orange-50 text-orange-700'
    case 'removed':
      return 'bg-red-50 text-red-700'
    case 'sold':
      return 'bg-ink text-white'
    case 'draft':
    case 'withdrawn':
      return 'bg-slate-100 text-slate-600'
    default: {
      const exhaustive: never = status
      return exhaustive
    }
  }
}

/** An offer's status as the seller sees it. */
export function receivedOfferStatusLabel(status: Offer['status']): string {
  switch (status) {
    case 'pending':
      return 'Open'
    case 'accepted':
      return 'Accepted'
    case 'declined':
      return 'Declined'
    case 'withdrawn':
      return 'Withdrawn by buyer'
    case 'countered':
      return 'Countered'
    case 'expired':
      return 'Expired'
    default: {
      const exhaustive: never = status
      return exhaustive
    }
  }
}

export function receivedOfferStatusTone(status: Offer['status']): string {
  switch (status) {
    case 'pending':
      return 'bg-orange-50 text-orange-700'
    case 'accepted':
      return 'bg-brand-50 text-brand-700'
    case 'declined':
    case 'withdrawn':
    case 'countered':
    case 'expired':
      return 'bg-slate-100 text-slate-600'
    default: {
      const exhaustive: never = status
      return exhaustive
    }
  }
}

/** The review step's state in a few words, for the readiness checklist. Empty when there's nothing to add. */
export function channelReviewNote(review: ChannelReview | null): string {
  if (!review) return ''
  switch (review.status) {
    case 'pending':
      return 'Waiting for staff'
    case 'declined':
      return 'Declined'
    case 'approved':
    case 'withdrawn':
    case 'superseded':
      return ''
    default: {
      const exhaustive: never = review.status
      return exhaustive
    }
  }
}
