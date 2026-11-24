import { useQueryClient } from '@tanstack/react-query'
import { useEffect } from 'react'
import { Link, useSearchParams } from 'react-router'
import { myBillingKey, useCheckoutStatus, type PurchaseStatus } from '../features/billing/api'

/** Same-site path only, so a crafted link can't send people elsewhere. */
function safeNext(raw: string | null): string | null {
  return raw && raw.startsWith('/') && !raw.startsWith('//') && !raw.includes('\\') ? raw : null
}

/**
 * Where Stripe Checkout sends people back to. It never grants anything: it
 * shows "Processing" until the server says the payment was confirmed.
 */
export function BillingReturnPage() {
  const [params] = useSearchParams()
  const cancelled = params.get('status') === 'cancelled'
  const sessionId = cancelled ? null : params.get('session_id')
  const next = safeNext(params.get('next'))
  const status = useCheckoutStatus(sessionId)
  const queryClient = useQueryClient()
  const state: PurchaseStatus | undefined = status.data?.status

  useEffect(() => {
    if (state !== 'paid') return
    // A payment can publish or feature a listing, so Studio and the marketplace are stale too.
    for (const queryKey of [myBillingKey, ['studio'], ['listings']]) void queryClient.invalidateQueries({ queryKey })
  }, [state, queryClient])

  return (
    <div className="mx-auto max-w-xl px-6 py-16 text-center" aria-live="polite">
      {cancelled ? (
        <>
          <h1 className="font-display text-4xl">Checkout cancelled</h1>
          <p className="mt-3 text-slate-600">You haven't been charged.</p>
        </>
      ) : sessionId === null ? (
        <>
          <h1 className="font-display text-4xl">Nothing to show</h1>
          <p className="mt-3 text-slate-600">This page is where payments return to.</p>
        </>
      ) : status.isError ? (
        <>
          <h1 className="font-display text-4xl">We couldn't check that payment</h1>
          <p role="alert" className="mt-3 text-red-700">{status.error.message}</p>
        </>
      ) : state === 'paid' ? (
        <>
          <h1 className="font-display text-4xl">Payment confirmed</h1>
          <p className="mt-3 text-slate-600">Thanks. Your purchase is active, and Stripe emailed you the receipt.</p>
        </>
      ) : state === 'refunded' ? (
        <h1 className="font-display text-4xl">This payment was refunded</h1>
      ) : state === 'expired' ? (
        <>
          <h1 className="font-display text-4xl">Checkout expired</h1>
          <p className="mt-3 text-slate-600">You haven't been charged. Start again whenever you're ready.</p>
        </>
      ) : (
        <>
          <h1 className="font-display text-4xl animate-loading">Processing…</h1>
          <p className="mt-3 text-slate-600">We're waiting for Stripe to confirm your payment. This usually takes a few seconds.</p>
        </>
      )}
      <p className="mt-8 flex justify-center gap-6">
        {next && <Link to={next} className="font-semibold text-brand-700 hover:text-brand-800">Continue</Link>}
        <Link to="/account/billing" className="font-semibold text-brand-700 hover:text-brand-800">Billing and purchases</Link>
      </p>
    </div>
  )
}
