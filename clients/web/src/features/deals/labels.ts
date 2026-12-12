import { money } from '../../lib/format'
import { agreementKindSchema, type Activity, type AgreementKind, type DealStatus } from './schemas'

export function dealStatusLabel(status: DealStatus): string {
  switch (status) {
    case 'loi':
      return 'Letter of intent'
    case 'due_diligence':
      return 'Due diligence'
    case 'awaiting_signatures':
      return 'Awaiting signatures'
    case 'awaiting_funding':
      return 'Awaiting funding'
    case 'handover_in_progress':
      return 'Handover in progress'
    case 'inspection':
      return 'Inspection'
    case 'completed':
      return 'Completed'
    case 'disputed':
      return 'Issue open'
    case 'cancelled':
      return 'Cancelled'
    case 'refunded':
      return 'Refunded'
    default: {
      const exhaustive: never = status
      return exhaustive
    }
  }
}

export function agreementLabel(kind: AgreementKind, supportDays: number): string {
  switch (kind) {
    case 'asset_purchase':
      return 'Asset purchase agreement'
    case 'ip_assignment':
      return 'IP assignment'
    case 'transition_services':
      return supportDays > 0 ? `Transition services (${supportDays} days)` : 'Transition services'
    case 'non_compete_support':
      return 'Non-compete and post-sale support'
    case 'loi':
      return 'Letter of intent'
    case 'share_purchase':
      return 'Share purchase agreement'
    default: {
      const exhaustive: never = kind
      return exhaustive
    }
  }
}

const str = (v: unknown, fallback = ''): string => (typeof v === 'string' ? v : fallback)
const num = (v: unknown): number | null => (typeof v === 'number' && Number.isSafeInteger(v) ? v : null)

/** End a sentence with one full stop, even when it ends in an initial ("Marcus R."). */
const sentence = (s: string) => (s.endsWith('.') ? s : `${s}.`)

/** Text for an activity entry. Messages show their body; events are described. */
export function activityText(a: Activity, currency: string, supportDays: number): string {
  return a.kind === 'message' || a.kind === 'support' ? a.body : sentence(eventText(a, currency, supportDays))
}

function eventText(a: Activity, currency: string, supportDays: number): string {
  const actor = a.actorName ?? 'Someone'
  const title = str(a.data.title, 'an item')
  const amount = num(a.data.amountCents)
  switch (a.kind) {
    case 'message':
      return a.body
    case 'deal_opened':
      return amount !== null ? `Offer of ${money(amount, currency)} accepted by ${actor}` : `Offer accepted by ${actor}`
    case 'auction_won':
      return amount !== null ? `Auction won by ${actor} with a bid of ${money(amount, currency)}` : `Auction won by ${actor}`
    case 'agreement_signed': {
      const kind = agreementKindSchema.safeParse(a.data.agreement)
      return `${actor} signed ${kind.success ? `the ${agreementLabel(kind.data, supportDays)}` : 'an agreement'}`
    }
    case 'agreements_complete':
      return 'All agreements are signed by both parties. Escrow funding is next'
    case 'funded':
      return amount !== null ? `${money(amount, currency)} received into escrow` : 'Escrow funded'
    case 'item_sent':
      return `${actor} sent ${title}`
    case 'item_unsent':
      return `${actor} retracted ${title}`
    case 'item_confirmed':
      return `${title} transfer confirmed by ${actor}`
    case 'item_unconfirmed':
      return `${actor} reopened ${title}`
    case 'repo_transfer_verified':
      return `${title} transfer verified through GitHub for ${actor}`
    case 'inspection_started': {
      const days = num(a.data.days)
      return `Every asset is confirmed. The ${days ?? ''}${days ? '-day ' : ''}inspection window has started`
    }
    case 'issue_raised':
      return `${actor} raised an issue. The deal is paused until Product Exit support resolves it`
    case 'escrow_started':
      return `${actor} opened the escrow transaction on Escrow.com`
    case 'escrow_cancelled':
      return 'The Escrow.com transaction was cancelled before it was paid'
    case 'escrow_released':
      return amount !== null
        ? `Escrow.com released ${money(amount, currency)} to the seller. The deal is complete`
        : 'Escrow.com released the funds to the seller. The deal is complete'
    case 'escrow_refunded':
      return amount !== null ? `Escrow.com refunded ${money(amount, currency)} to the buyer` : 'Escrow.com refunded the buyer'
    case 'support':
      return a.body
    case 'dispute_resolved': {
      const outcome = str(a.data.outcome)
      const note = str(a.data.note)
      if (str(a.data.dealEnded)) return `Product Exit support closed the issue, because the deal had already ended${note ? `: ${note}` : ''}`
      const what =
        outcome === 'resume' ? 'resumed the deal'
          : outcome === 'cancel' ? 'cancelled the deal'
            : 'referred the dispute to Escrow.com. The deal stays paused until it releases or refunds the payment'
      return `Product Exit support ${what}${note ? `: ${note}` : ''}`
    }
    case 'loi_edited':
      return `${actor} updated the letter of intent`
    case 'loi_signed':
      return `${actor} signed the letter of intent`
    case 'loi_executed':
      return 'Both parties signed the letter of intent. Due diligence has started'
    case 'exclusivity_proposed':
      return `${actor} proposed extending exclusivity`
    case 'exclusivity_extended':
      return 'Both parties extended exclusivity'
    case 'exclusivity_reminder':
      return 'Exclusivity is ending. Both parties were reminded'
    case 'proceed_requested':
      return 'The buyer asked to proceed to the purchase agreement'
    case 'proceed_confirmed':
      return 'The seller confirmed. The purchase agreements are ready'
    case 'deal_walked_away':
      return `${actor} ended the deal`
    case 'cancelled_by_staff': {
      const reason = str(a.data.reason)
      return `Product Exit support removed the listing and cancelled the deal${reason ? `: ${reason}` : ''}`
    }
    case 'agreements_reissued':
      return 'Some signatures were made before the agreement had any text, so they were removed. Please sign again'
    case 'agreements_updated':
      return 'Product Exit updated the wording of agreements nobody had signed. Read them again before you sign'
    case 'agreement_field_set': {
      const label = str(a.data.label, 'a detail')
      return a.data.cleared === true ? `${actor} cleared ${label.toLowerCase()}` : `${actor} filled in ${label.toLowerCase()}`
    }
    default: {
      const exhaustive: never = a.kind
      return exhaustive
    }
  }
}

/** Whether a deal still needs work from either side. */
export function isDealActive(status: DealStatus): boolean {
  switch (status) {
    case 'loi':
    case 'due_diligence':
    case 'awaiting_signatures':
    case 'awaiting_funding':
    case 'handover_in_progress':
    case 'inspection':
    case 'disputed':
      return true
    case 'completed':
    case 'cancelled':
    case 'refunded':
      return false
    default: {
      const exhaustive: never = status
      return exhaustive
    }
  }
}

/** Badge colours for a deal status. */
export function dealStatusTone(status: DealStatus): string {
  switch (status) {
    case 'loi':
    case 'due_diligence':
    case 'awaiting_signatures':
    case 'awaiting_funding':
      return 'bg-orange-50 text-orange-700'
    case 'handover_in_progress':
    case 'inspection':
      return 'bg-brand-50 text-brand-700'
    case 'disputed':
      return 'bg-red-50 text-red-700'
    case 'completed':
      return 'bg-ink text-white'
    case 'cancelled':
    case 'refunded':
      return 'bg-slate-100 text-slate-600'
    default: {
      const exhaustive: never = status
      return exhaustive
    }
  }
}
