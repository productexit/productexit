import { Link } from 'react-router'
import { formatMoney } from '../../lib/money'
import { formatBps } from '../platform/api'

export type EscrowFeePayer = 'buyer' | 'seller' | 'split'

function escrowFeePayerText(payer: EscrowFeePayer): string {
  switch (payer) {
    case 'buyer':
      return 'paid by the buyer'
    case 'seller':
      return 'paid by the seller'
    case 'split':
      return 'split between buyer and seller'
    default: {
      const never: never = payer
      return never
    }
  }
}

/**
 * Compact fee facts shown where a price is accepted or escrow is opened. Each
 * line appears only when its data is known on the client; nothing is guessed.
 * The success fee is shown as a rate and, when the price is known, an amount.
 */
export function FeeSummary({
  priceCents,
  currency,
  feeBps,
  escrowFeePayer,
  tone = 'light',
}: {
  priceCents: number | null
  currency: string
  feeBps: number | null | undefined
  escrowFeePayer?: EscrowFeePayer | null
  tone?: 'light' | 'dark'
}) {
  if (feeBps == null && !escrowFeePayer) return null
  const amount = feeBps != null && priceCents !== null ? Math.round((priceCents * feeBps) / 10_000) : null
  const text = tone === 'dark' ? 'text-slate-300' : 'text-slate-600'
  const link = tone === 'dark' ? 'text-white' : 'text-brand-700'
  return (
    <div data-testid="fee-summary" className={`text-sm leading-relaxed ${text}`}>
      <p className="font-semibold">Fees</p>
      <ul className="mt-1 list-disc space-y-0.5 pl-5">
        {feeBps === 0 && <li>Product Exit success fee: waived.</li>}
        {feeBps != null && feeBps > 0 && (
          <li>
            Product Exit success fee: {formatBps(feeBps)} of the price
            {amount !== null && ` (${formatMoney(amount, currency)})`}, paid by the seller.
          </li>
        )}
        {escrowFeePayer && <li>Escrow.com fee: {escrowFeePayerText(escrowFeePayer)}.</li>}
      </ul>
      <p className="mt-1">
        <Link to="/legal/fees" className={`font-semibold underline ${link}`}>Full fee terms</Link>
      </p>
    </div>
  )
}
