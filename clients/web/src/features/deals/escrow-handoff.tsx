import { Link } from 'react-router'
import type { DealStatus } from './schemas'

/** All explainer copy lives here so it is easy to review. */
const ESCROW_HANDOFF_COPY = {
  title: 'How escrow works',
  intro:
    'Product Exit is the broker. The payment and the handover are carried out on escrow.com, and this page mirrors what happens there.',
  stepsTitle: 'What to do on Escrow.com, in order',
  steps: [
    'Buyer and seller agree to the transaction terms on Escrow.com. The buyer then pays there.',
    'Once the money is secured, the seller hands over the assets and marks the transaction shipped on Escrow.com.',
    'The buyer checks what arrived and marks it received and accepts it on Escrow.com. If nothing is raised, it is accepted when the inspection period ends.',
    'Escrow.com releases the money to the seller, less the fees.',
  ],
  mirrorTitle: 'What Product Exit shows here',
  mirror: [
    'Secured: Escrow.com has the buyer’s payment, and the handover starts here.',
    'Handover in progress: assets are being sent and confirmed.',
    'Released: Escrow.com paid the seller, and the deal is completed.',
    'Refunded: Escrow.com returned the money to the buyer.',
    'Cancelled: the transaction was cancelled before payment, and the buyer can start again.',
  ],
  noMoney:
    'Payments and the confirm received and release actions happen on escrow.com, not in Product Exit. Nothing you do on this page moves money.',
  noPush:
    'Product Exit only mirrors the status from Escrow.com. Ticking off handover items here does not update Escrow.com, so confirm shipping and receipt there too.',
  lag: 'The status here can lag behind escrow.com by up to about 5 minutes. Use the refresh option on this page after you act there.',
} as const

function visible(status: DealStatus): boolean {
  switch (status) {
    case 'awaiting_funding':
    case 'handover_in_progress':
    case 'inspection':
    case 'disputed':
    case 'refunded':
      return true
    case 'loi':
    case 'due_diligence':
    case 'awaiting_signatures':
    case 'completed':
    case 'cancelled':
      return false
    default: {
      const exhaustive: never = status
      return exhaustive
    }
  }
}

export function EscrowHandoff({ status }: { status: DealStatus }) {
  if (!visible(status)) return null
  const c = ESCROW_HANDOFF_COPY
  return (
    <section aria-labelledby="escrow-handoff-title" className="rounded-2xl border border-slate-200 bg-white p-7">
      <h2 id="escrow-handoff-title" className="text-xl font-bold tracking-tight">{c.title}</h2>
      <p className="mt-2 text-sm leading-relaxed text-slate-700">{c.intro}</p>
      <h3 className="mt-4 text-sm font-semibold">{c.stepsTitle}</h3>
      <ol className="mt-1 list-decimal space-y-1 pl-5 text-sm text-slate-700">
        {c.steps.map((s) => <li key={s}>{s}</li>)}
      </ol>
      <h3 className="mt-4 text-sm font-semibold">{c.mirrorTitle}</h3>
      <ul className="mt-1 list-disc space-y-1 pl-5 text-sm text-slate-700">
        {c.mirror.map((s) => <li key={s}>{s}</li>)}
      </ul>
      <p className="mt-4 rounded-lg bg-slate-100 p-3 text-sm font-medium text-slate-900">{c.noMoney}</p>
      <p className="mt-2 text-sm text-slate-700">
        {c.noPush}{' '}
        <a href="https://www.escrow.com" target="_blank" rel="noopener noreferrer" className="font-medium underline">
          Go to Escrow.com ↗
        </a>
      </p>
      <p className="mt-2 text-xs text-slate-600">{c.lag}</p>
      <p className="mt-2 text-sm">
        <Link to="/guides/escrow-steps" className="font-medium text-brand-700 underline">Read the escrow steps</Link>
      </p>
    </section>
  )
}
