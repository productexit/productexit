import { useState } from 'react'
import { useDeleteProduct } from './api'

/**
 * Delete a listing. Greyed out, with the reason beside it, once anyone has made
 * an offer or bid; the server enforces the same rule.
 */
export function DeleteListingButton({
  productId,
  name,
  blockedReason,
  onDeleted,
  compact = false,
}: {
  productId: string
  name: string
  blockedReason: string
  onDeleted?: () => void
  compact?: boolean
}) {
  const del = useDeleteProduct(productId)
  const [confirming, setConfirming] = useState(false)
  const blocked = blockedReason !== ''
  const noteId = `delete-note-${productId}`

  if (blocked) {
    return (
      <div className={compact ? 'max-w-48' : 'max-w-sm'}>
        <button
          type="button"
          disabled
          aria-describedby={noteId}
          className="cursor-not-allowed rounded-lg border border-slate-200 bg-slate-100 px-3 py-1.5 text-sm font-semibold text-slate-400"
        >
          Delete
        </button>
        <p id={noteId} className="mt-1 text-xs text-slate-500">{blockedReason}</p>
      </div>
    )
  }

  if (confirming) {
    return (
      <div>
        <p className="text-sm text-slate-700">Delete {name} for good?</p>
        <div className="mt-1 flex gap-2">
          <button
            type="button"
            disabled={del.isPending}
            onClick={() => del.mutate(undefined, { onSuccess: () => onDeleted?.() })}
            className="rounded-lg bg-red-700 px-3 py-1.5 text-sm font-semibold text-white hover:bg-red-800 disabled:opacity-60"
          >
            {del.isPending ? 'Deleting…' : 'Yes, delete'}
          </button>
          <button
            type="button"
            disabled={del.isPending}
            onClick={() => { setConfirming(false); del.reset() }}
            className="rounded-lg border border-slate-300 px-3 py-1.5 text-sm font-semibold hover:bg-slate-50"
          >
            Cancel
          </button>
        </div>
        {del.error && <p role="alert" className="mt-1 text-xs text-red-700">{del.error.message}</p>}
      </div>
    )
  }

  return (
    <button
      type="button"
      onClick={() => setConfirming(true)}
      className="rounded-lg border border-red-200 px-3 py-1.5 text-sm font-semibold text-red-700 hover:bg-red-50"
    >
      Delete
    </button>
  )
}
