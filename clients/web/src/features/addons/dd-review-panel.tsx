import { useEffect, useRef, useState, type FormEvent } from 'react'
import { FormError, SubmitButton } from '../../components/form'
import { downloadDeliverable, useDDReview, useDDReviewAction, useRequestDDReview } from './api'

/** The deal room's assisted due-diligence review: request it (buyer), consent to it (seller). */
export function DDReviewPanel({ dealId, role, status }: { dealId: string; role: 'buyer' | 'seller'; status: string }) {
  const review = useDDReview(dealId)
  if (status !== 'due_diligence' && !review.data?.review) return null
  if (review.isPending) return null
  if (review.error) return <FormError error={review.error} />
  if (!review.data) return null
  const current = review.data.review

  return (
    <section aria-labelledby="dd-review-heading" className="space-y-4 rounded-xl border border-slate-200 p-5">
      <h2 id="dd-review-heading" className="text-lg font-bold">Assisted due diligence</h2>
      {!current && role === 'buyer' && status === 'due_diligence' && <RequestForm dealId={dealId} />}
      {!current && role === 'seller' && <p className="text-sm text-slate-600">The buyer hasn't asked for a Product Exit review.</p>}
      {current && <ReviewState dealId={dealId} role={role} review={current} />}
    </section>
  )
}

function RequestForm({ dealId }: { dealId: string }) {
  const request = useRequestDDReview(dealId)
  function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    request.mutate(String(new FormData(e.currentTarget).get('notes')))
  }
  return (
    <form onSubmit={onSubmit} className="space-y-3">
      <p className="text-sm text-slate-600">
        A Product Exit reviewer reads the data room for this deal and writes a report for you. It uses one assisted-review purchase.
        The seller has to agree before the reviewer can open the room.
      </p>
      <label className="block text-sm font-medium text-slate-700">
        What should the reviewer look at?
        <textarea name="notes" maxLength={4000} rows={3} className="mt-1 block w-full rounded-md border border-slate-300 px-3 py-2" />
      </label>
      <FormError error={request.error} />
      <SubmitButton pending={request.isPending}>Request the review</SubmitButton>
    </form>
  )
}

function ReviewState({
  dealId,
  role,
  review,
}: {
  dealId: string
  role: 'buyer' | 'seller'
  review: { id: string; status: string; sellerConsentedAt: string | null; hasDeliverable: boolean; assigneeName: string }
}) {
  const action = useDDReviewAction(dealId)
  const [downloadError, setDownloadError] = useState<Error | null>(null)
  const [cancelling, setCancelling] = useState(false)
  // Each step replaces the button that was pressed, so focus moves to what took its place.
  const cancelRef = useRef<HTMLButtonElement>(null)
  const confirmRef = useRef<HTMLButtonElement>(null)
  const asked = useRef(false)
  useEffect(() => {
    if (cancelling) confirmRef.current?.focus()
    else if (asked.current) cancelRef.current?.focus()
    asked.current = cancelling
  }, [cancelling])

  async function openDeliverable() {
    setDownloadError(null)
    try {
      const url = URL.createObjectURL(await downloadDeliverable(review.id))
      window.open(url, '_blank', 'noopener')
      window.setTimeout(() => URL.revokeObjectURL(url), 60_000)
    } catch (err) {
      setDownloadError(err as Error)
    }
  }

  const label: Record<string, string> = {
    requested: 'Requested. Waiting for a reviewer.',
    in_progress: review.assigneeName ? `In progress with ${review.assigneeName}.` : 'In progress.',
    delivered: 'Delivered.',
    cancelled: 'Cancelled.',
  }

  return (
    <div className="space-y-3 text-sm">
      <p className="text-slate-700">{label[review.status] ?? review.status}</p>
      {role === 'seller' && review.status !== 'delivered' && review.status !== 'cancelled' && !review.sellerConsentedAt && (
        <div className="rounded-lg bg-amber-50 p-3 text-amber-900">
          <p>The reviewer needs your permission to read the data room.</p>
          <button
            type="button"
            onClick={() => action.mutate({ action: 'consent' })}
            disabled={action.isPending}
            className="mt-2 rounded-lg bg-ink px-3 py-1.5 font-semibold text-white hover:bg-ink-soft disabled:opacity-60"
          >
            Allow the reviewer
          </button>
        </div>
      )}
      {role === 'seller' && review.sellerConsentedAt && review.status !== 'delivered' && <p className="text-slate-600">You've allowed the reviewer in.</p>}
      {role === 'buyer' && review.hasDeliverable && (
        <button type="button" onClick={openDeliverable} className="font-semibold text-brand-700">
          Open the review
        </button>
      )}
      {role === 'buyer' && (review.status === 'requested' || review.status === 'in_progress') && (
        cancelling ? (
          <div className="rounded-lg bg-slate-50 p-3">
            <p>
              {review.status === 'requested'
                ? 'Cancel the review? You can use your purchase again, on this deal or another.'
                : 'Cancel the review? The reviewer has started, so cancelling uses up your purchase.'}
            </p>
            <div className="mt-2 flex gap-3">
              <button
                type="button"
                ref={confirmRef}
                aria-disabled={action.isPending}
                onClick={() => { if (!action.isPending) action.mutate({ action: 'cancel', requestId: review.id }) }}
                className="rounded-lg bg-red-700 px-3 py-1.5 font-semibold text-white hover:bg-red-800 aria-disabled:opacity-60"
              >
                {action.isPending ? 'Cancelling…' : 'Yes, cancel it'}
              </button>
              <button type="button" onClick={() => setCancelling(false)} className="font-medium text-slate-600 hover:text-ink">
                Keep the review
              </button>
            </div>
          </div>
        ) : (
          <button ref={cancelRef} type="button" onClick={() => setCancelling(true)} className="font-medium text-slate-600 hover:text-ink">
            Cancel the review
          </button>
        )
      )}
      <FormError error={action.error} />
      <FormError error={downloadError} />
    </div>
  )
}
