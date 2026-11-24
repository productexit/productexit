import type { Offer } from '../studio/schemas'

/** An offer's status as the buyer who made it reads it. */
export function buyerOfferLabel(o: Pick<Offer, 'status' | 'awaiting'>): string {
  switch (o.status) {
    case 'pending':
      return o.awaiting === 'buyer' ? 'Seller countered: your move' : 'With the seller'
    case 'accepted':
      return 'Accepted'
    case 'declined':
      return 'Declined'
    case 'withdrawn':
      return 'Withdrawn'
    case 'countered':
      return 'Countered'
    case 'expired':
      return 'Expired'
    default: {
      const exhaustive: never = o.status
      return exhaustive
    }
  }
}
