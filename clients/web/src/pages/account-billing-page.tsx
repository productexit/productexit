import { FormError } from '../components/form'
import { useMyBilling, useOpenBillingPortal, type Entitlement, type Purchase } from '../features/billing/api'
import { longDate } from '../lib/format'
import { formatMoney } from '../lib/money'

function purchaseStatusLabel(status: Purchase['status']): string {
  switch (status) {
    case 'pending':
      return 'Pending'
    case 'paid':
      return 'Paid'
    case 'refunded':
      return 'Refunded'
    case 'expired':
      return 'Expired'
    default: {
      const exhaustive: never = status
      return exhaustive
    }
  }
}

function runsUntil(e: Entitlement): string {
  if (e.graceUntil !== null) return `Payment failed. Access continues until ${longDate(e.graceUntil)}`
  if (e.endsAt === null) return 'No end date'
  return e.source === 'subscription' ? `Renews or ends ${longDate(e.endsAt)}` : `Until ${longDate(e.endsAt)}`
}

/** Purchases, active subscriptions and entitlements, with a way into Stripe's Customer Portal. */
export function AccountBillingPage() {
  const billing = useMyBilling()
  const portal = useOpenBillingPortal()

  return (
    <div className="mx-auto max-w-3xl px-6 py-12">
      <h1 className="font-display text-4xl">Billing</h1>
      <p className="mt-2 text-slate-600">What you've bought from Product Exit. Escrow and success fees on a sale are handled on Escrow.com and aren't listed here.</p>
      {billing.isPending ? (
        <p className="mt-8 text-slate-500 animate-loading">Loading…</p>
      ) : billing.isLoadingError ? (
        <p role="alert" className="mt-8 text-red-700">{billing.error.message}</p>
      ) : (
        <div className="mt-8 space-y-8">
          <section aria-labelledby="active-heading" className="rounded-2xl border border-slate-200 bg-white p-6">
            <div className="flex flex-wrap items-center justify-between gap-3">
              <h2 id="active-heading" className="text-xl font-bold">Active subscriptions and upgrades</h2>
              {billing.data.canManage && (
                <button
                  type="button"
                  onClick={() => portal.mutate()}
                  disabled={portal.isPending}
                  className="rounded-md bg-ink px-4 py-2 text-sm font-semibold text-white hover:bg-slate-800 disabled:opacity-60"
                >
                  {portal.isPending ? 'Opening…' : 'Manage subscription'}
                </button>
              )}
            </div>
            <FormError error={portal.error} />
            {billing.data.entitlements.length === 0 ? (
              <p className="mt-3 text-slate-600">Nothing active right now.</p>
            ) : (
              <ul className="mt-3 divide-y divide-slate-100">
                {billing.data.entitlements.map((e) => (
                  <li key={e.id} className="py-3">
                    <p className="font-semibold">{e.productName}</p>
                    <p className="text-sm text-slate-600">
                      {e.source === 'subscription' ? 'Subscription' : e.source === 'admin' ? 'Granted by Product Exit' : 'Purchase'} · {runsUntil(e)}
                    </p>
                  </li>
                ))}
              </ul>
            )}
          </section>
          <section aria-labelledby="history-heading" className="rounded-2xl border border-slate-200 bg-white p-6">
            <h2 id="history-heading" className="text-xl font-bold">Purchase history</h2>
            {billing.data.purchases.length === 0 ? (
              <p className="mt-3 text-slate-600">No purchases yet.</p>
            ) : (
              <table className="mt-3 w-full text-left text-[15px]">
                <thead className="text-sm text-slate-500">
                  <tr><th className="py-2 font-medium">Date</th><th className="font-medium">Item</th><th className="font-medium">Status</th><th className="text-right font-medium">Amount</th></tr>
                </thead>
                <tbody className="divide-y divide-slate-100">
                  {billing.data.purchases.map((p) => (
                    <tr key={p.id}>
                      <td className="py-2">{longDate(p.paidAt ?? p.createdAt)}</td>
                      <td>{p.productName}</td>
                      <td>{purchaseStatusLabel(p.status)}</td>
                      <td className="text-right">{formatMoney(p.amountCents, p.currency.toUpperCase())}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
            <p className="mt-4 text-sm text-slate-500">Invoices and receipts are emailed by Stripe, and listed in the subscription portal.</p>
          </section>
        </div>
      )}
    </div>
  )
}
