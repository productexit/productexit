import { useEffect, useRef, useState } from 'react'
import { useWithdrawListing } from './api'

/** Take a live listing off the market. It asks first, because open offers are declined. */
export function WithdrawListing({ productId, openOffers }: { productId: string; openOffers: number }) {
  const withdraw = useWithdrawListing(productId)
  const [confirming, setConfirming] = useState(false)
  // Each step replaces the button that was pressed, so focus is moved to what took its place.
  const openRef = useRef<HTMLButtonElement>(null)
  const confirmRef = useRef<HTMLButtonElement>(null)
  const opened = useRef(false)
  useEffect(() => {
    if (confirming) confirmRef.current?.focus()
    else if (opened.current) openRef.current?.focus()
    opened.current = confirming
  }, [confirming])

  if (!confirming) {
    return (
      <button ref={openRef} type="button" onClick={() => setConfirming(true)}
        className="press rounded-lg border border-slate-300 px-4 py-2 font-semibold hover:bg-slate-50">
        Withdraw listing
      </button>
    )
  }
  return (
    <div className="w-full rounded-xl bg-slate-50 p-4">
      <p id="withdraw-note" className="text-[15px] text-slate-700">
        Take this listing off the marketplace? It becomes a draft you can edit and publish again.
        {openOffers > 0 && ` This declines ${openOffers} open ${openOffers === 1 ? 'offer' : 'offers'}.`}
        {' '}Any featuring or boost on it ends.
      </p>
      <div className="mt-3 flex flex-wrap gap-3">
        <button
          ref={confirmRef}
          type="button"
          aria-describedby="withdraw-note"
          aria-disabled={withdraw.isPending}
          onClick={() => {
            if (withdraw.isPending) return
            // This panel gives way to the checklist, so focus moves to the section that now holds it.
            withdraw.mutateAsync(undefined).then(
              () => document.getElementById('listing-tabpanel')?.focus(),
              () => undefined, // shown below
            )
          }}
          className="rounded-lg bg-red-700 px-4 py-2 font-semibold text-white hover:bg-red-800 aria-disabled:opacity-60"
        >
          {withdraw.isPending ? 'Withdrawing…' : 'Yes, withdraw it'}
        </button>
        <button type="button" onClick={() => { if (!withdraw.isPending) { withdraw.reset(); setConfirming(false) } }}
          aria-disabled={withdraw.isPending}
          className="rounded-lg border border-slate-300 bg-white px-4 py-2 font-semibold hover:bg-slate-50 aria-disabled:opacity-60">
          Keep it live
        </button>
      </div>
      {withdraw.error && <p role="alert" className="mt-3 text-sm text-red-700">{withdraw.error.message}</p>}
    </div>
  )
}
