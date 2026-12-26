import type { BoostEligibility, BoostEndReason, BoostFormat, BoostPauseReason, BoostStatus, BoostTab, StaffTaskKind } from './schemas'

/** A status as a seller reads it. */
export function boostStatusLabel(s: BoostStatus): string {
  switch (s) {
    case 'pending_approval':
      return 'Waiting for approval'
    case 'changes_requested':
      return 'Changes requested'
    case 'approved':
      return 'Approved, waiting to launch'
    case 'scheduled':
      return 'Scheduled'
    case 'running':
      return 'Running'
    case 'paused':
      return 'Paused'
    case 'completed':
      return 'Completed'
    case 'cancelled':
      return 'Cancelled'
    case 'rejected':
      return 'Not approved'
    case 'needs_refund':
      return "Couldn't start"
    default: {
      const exhaustive: never = s
      return exhaustive
    }
  }
}

/** Why a boost is paused, in plain words for the seller. Empty when not paused. */
export function pauseReasonText(r: BoostPauseReason): string {
  switch (r) {
    case '':
      return ''
    case 'under_offer':
      return "Paused while the listing is under offer. It resumes, with the paused days added back, if the listing goes back on sale."
    case 'mask_changed':
      return 'Paused because your NDA now hides something the ad showed. Approve the new ad below to resume it.'
    case 'staff':
      return 'Paused by Product Exit. We emailed you the reason.'
    case 'platform_rejected':
      return "Paused because the ad platform stopped the ad. We're looking into it and will resume it or tell you what happens next."
    default: {
      const exhaustive: never = r
      return exhaustive
    }
  }
}

/** Why a finished boost ended. */
export function endReasonText(r: BoostEndReason): string {
  switch (r) {
    case '':
      return ''
    case 'seller_cancelled':
      return 'You cancelled it before it started.'
    case 'rejected':
      return "Product Exit didn't approve the ad."
    case 'not_started':
    case 'listing_unavailable':
      return "The listing couldn't be boosted any more, so the boost never started."
    case 'staff_cancelled':
      return 'Product Exit cancelled it.'
    case 'refunded':
      return 'The payment was refunded.'
    case 'removed':
      return 'The listing was removed.'
    case 'suspended':
      return 'The account was suspended.'
    case 'revoked':
      return 'Product Exit withdrew the boost.'
    case 'sold':
      return 'The listing sold.'
    case 'listing_ended':
      return 'The listing ended.'
    case 'staff_ended':
      return 'Product Exit ended it early.'
    case 'platform_rejected':
      return 'The ad platform stopped the ad after it had run, so it ended early.'
    case 'completed':
      return 'It ran for its full length.'
    default: {
      const exhaustive: never = r
      return exhaustive
    }
  }
}

/** Why the listing can't be boosted, for the disabled buy buttons: the server's words, or ours by detail. */
export function eligibilityText(e: BoostEligibility): string {
  if (e.message) return e.message
  switch (e.detail) {
    case '':
      return "This listing can't be boosted right now."
    case 'no_listing':
      return 'Create and publish a listing first.'
    case 'draft':
      return 'Publish the listing first. Only a public listing can be boosted.'
    case 'in_review':
      return 'The listing is waiting for review. You can boost it once it is published.'
    case 'early_access':
      return 'A boost can start once the listing is visible to everyone, after early access ends.'
    case 'under_offer':
      return "The listing is under offer, so it can't be boosted now."
    case 'ended':
      return 'The listing has ended.'
    case 'sold':
      return 'The listing has sold.'
    case 'removed':
      return 'The listing was removed.'
    case 'already_boosted':
      return 'This listing already has a boost. One boost runs at a time.'
    case 'disabled':
    case 'no_packages':
      return "Boosts aren't on sale at the moment."
    default: {
      const exhaustive: never = e.detail
      return exhaustive
    }
  }
}

export function formatLabel(f: BoostFormat): string {
  switch (f) {
    case 'square':
      return 'Square, for feeds (1080 × 1080)'
    case 'vertical':
      return 'Vertical, for stories and reels (1080 × 1920)'
    case 'landscape':
      return 'Landscape, for the right column (1200 × 628)'
    default: {
      const exhaustive: never = f
      return exhaustive
    }
  }
}

export function boostTabLabel(t: BoostTab): string {
  switch (t) {
    case 'to_review':
      return 'To review'
    case 'to_launch':
      return 'To launch'
    case 'running':
      return 'Running'
    case 'needs_refund':
      return 'Needs refund'
    case 'done':
      return 'Done'
    default: {
      const exhaustive: never = t
      return exhaustive
    }
  }
}

export function taskKindLabel(k: StaffTaskKind): string {
  switch (k) {
    case 'review_call':
      return 'Review call'
    case 'boost_pause':
      return 'Pause the campaign'
    case 'boost_resume':
      return 'Resume the campaign'
    case 'boost_stop':
      return 'Stop the campaign'
    case 'boost_refund':
      return 'Refund in Stripe'
    case 'boost_launch_failed':
      return 'Fix the Meta launch'
    case 'boost_meta_rejected':
      return 'Meta rejected the ad'
    case 'boost_review':
      return 'Review the new ad'
    case 'escrow_mismatch':
      return 'Check the Escrow.com transaction'
    case 'payment_dispute':
      return 'Answer the payment dispute'
    default: {
      const exhaustive: never = k
      return exhaustive
    }
  }
}
