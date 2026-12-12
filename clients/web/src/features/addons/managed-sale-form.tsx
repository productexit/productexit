import { useState, type FormEvent } from 'react'
import { FormError, SubmitButton } from '../../components/form'
import { money } from '../../lib/format'
import { useManagedLead, useManagedThreshold } from './api'

/** Studio: "Talk to us about a managed sale", shown for listings at or above the threshold. */
export function ManagedSaleForm({ productId, askingPriceCents, currency }: { productId: string; askingPriceCents: number; currency: string }) {
  const threshold = useManagedThreshold()
  const lead = useManagedLead(productId)
  const [sent, setSent] = useState(false)

  if (!threshold.data || askingPriceCents < (threshold.data.minByCurrency[currency] ?? 0)) return null

  function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const message = String(new FormData(e.currentTarget).get('message'))
    lead.mutate(message, { onSuccess: () => setSent(true) })
  }

  return (
    <section aria-labelledby="managed-heading" className="space-y-3 rounded-xl border border-slate-200 p-5">
      <h2 id="managed-heading" className="text-lg font-bold">Talk to us about a managed sale</h2>
      <p className="text-sm text-slate-600">
        For listings worth {money(threshold.data.minCents, 'USD')} or more, a Product Exit broker can run the sale for you. There's no checkout. We agree
        the success fee with you first.
      </p>
      {sent ? (
        <p role="status" className="text-sm font-medium text-green-800">Thanks. A broker will reply by email.</p>
      ) : (
        <form onSubmit={onSubmit} className="space-y-3">
          <label className="block text-sm font-medium text-slate-700">
            What would help?
            <textarea name="message" maxLength={4000} rows={3} className="mt-1 block w-full rounded-md border border-slate-300 px-3 py-2" />
          </label>
          <FormError error={lead.error} />
          <SubmitButton pending={lead.isPending}>Send to Product Exit</SubmitButton>
        </form>
      )}
    </section>
  )
}
