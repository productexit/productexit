import { useState } from 'react'
import { Link } from 'react-router'
import { useAdminProofs, useReviewProof } from '../../features/buyers/api'
import { tierLabel } from '../../features/buyers/labels'
import type { AdminProof, ProofTier } from '../../features/buyers/schemas'
import { apiFetchBlob } from '../../lib/api'
import { shortDate } from '../../lib/format'

const tiers = ['under_50k', '50k_250k', '250k_1m', '1m_plus'] as const satisfies readonly Exclude<ProofTier, ''>[]

const filters = [
  { value: 'pending', label: 'Pending' },
  { value: '', label: 'All' },
  { value: 'verified', label: 'Verified' },
  { value: 'rejected', label: 'Rejected' },
  { value: 'expired', label: 'Expired' },
]

async function openStatement(id: string) {
  const blob = await apiFetchBlob(`/api/v1/admin/proof-of-funds/${id}/document`)
  const url = URL.createObjectURL(blob)
  window.open(url, '_blank', 'noopener')
  setTimeout(() => URL.revokeObjectURL(url), 60_000)
}

function Review({ proof }: { proof: AdminProof }) {
  const review = useReviewProof()
  const [tier, setTier] = useState<Exclude<ProofTier, ''>>('under_50k')
  const [reason, setReason] = useState('')
  const [viewError, setViewError] = useState('')

  return (
    <div className="mt-3 space-y-3 border-t border-slate-100 pt-3">
      {proof.hasDocument && (
        <button
          type="button"
          className="text-sm font-semibold text-brand-700"
          onClick={() => {
            setViewError('')
            openStatement(proof.id).catch(() => setViewError('Couldn’t open the statement.'))
          }}
        >
          View statement{proof.filename ? ` (${proof.filename})` : ''}
        </button>
      )}
      {viewError && <p role="alert" className="text-sm text-red-700">{viewError}</p>}
      <div className="flex flex-wrap items-end gap-2">
        <label className="text-sm">
          Tier
          <select value={tier} onChange={(e) => setTier(e.target.value as Exclude<ProofTier, ''>)} className="mt-1 block rounded-lg border border-slate-300 px-3 py-2">
            {tiers.map((value) => (
              <option key={value} value={value}>{tierLabel(value)}</option>
            ))}
          </select>
        </label>
        <button
          type="button"
          disabled={review.isPending}
          onClick={() => review.mutate({ id: proof.id, decision: 'verified', tier })}
          className="rounded-lg bg-brand-600 px-4 py-2 text-sm font-semibold text-white hover:bg-brand-700 disabled:opacity-60"
        >
          Verify
        </button>
      </div>
      <div className="flex flex-wrap items-end gap-2">
        <label className="min-w-64 flex-1 text-sm">
          Rejection reason
          <input value={reason} maxLength={500} onChange={(e) => setReason(e.target.value)} className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2" />
        </label>
        <button
          type="button"
          disabled={review.isPending || reason.trim() === ''}
          onClick={() => review.mutate({ id: proof.id, decision: 'rejected', reason: reason.trim() })}
          className="rounded-lg border border-slate-300 px-4 py-2 text-sm font-semibold hover:bg-slate-50 disabled:opacity-60"
        >
          Reject
        </button>
      </div>
      {review.isError && <p role="alert" className="text-sm text-red-700">{review.error.message}</p>}
    </div>
  )
}

function ProofRow({ proof }: { proof: AdminProof }) {
  return (
    <li className="py-5">
      <div className="flex flex-wrap items-baseline justify-between gap-2">
        <p className="text-lg font-semibold">
          <Link to={`/admin/users/${proof.userId}`} className="hover:text-brand-700">{proof.displayName}</Link>
          <span className="ml-2 text-sm font-normal text-slate-500">{proof.email}</span>
        </p>
        <p className="text-sm text-slate-500">{proof.status} · {shortDate(proof.createdAt)}</p>
      </div>
      <p className="mt-1 text-sm text-slate-600">
        {proof.method === 'document' ? 'Statement' : 'Plaid'}
        {proof.tier ? ` · ${tierLabel(proof.tier)}` : ''}
        {proof.expiresAt ? ` · expires ${shortDate(proof.expiresAt)}` : ''}
        {proof.rejectionReason ? ` · ${proof.rejectionReason}` : ''}
      </p>
      {proof.status === 'pending' && <Review proof={proof} />}
    </li>
  )
}

/** Admin review of uploaded proof-of-funds statements. */
export function AdminProofOfFundsPage() {
  const [status, setStatus] = useState('pending')
  const proofs = useAdminProofs(status)

  return (
    <div>
      <h2 className="text-3xl font-bold tracking-tight">Proof of funds</h2>
      <p className="mt-1 text-slate-600">Set a tier from the statement, or reject it. The file is removed 30 days after you decide.</p>
      <div className="mt-4 flex flex-wrap gap-2" role="group" aria-label="Proof status">
        {filters.map((filter) => (
          <button
            key={filter.label}
            type="button"
            aria-pressed={status === filter.value}
            onClick={() => setStatus(filter.value)}
            className={`rounded-full px-3 py-1 text-sm font-semibold ${status === filter.value ? 'bg-ink text-white' : 'bg-white text-slate-700 ring-1 ring-slate-200'}`}
          >
            {filter.label}
          </button>
        ))}
      </div>
      {proofs.isPending ? (
        <p className="mt-6 text-slate-500">Loading…</p>
      ) : proofs.isLoadingError ? (
        <p role="alert" className="mt-6 text-red-700">{proofs.error.message}</p>
      ) : proofs.data.length === 0 ? (
        <p className="mt-6 text-slate-600">Nothing in this queue.</p>
      ) : (
        <ul className="mt-2 divide-y divide-slate-200">
          {proofs.data.map((proof) => <ProofRow key={proof.id} proof={proof} />)}
        </ul>
      )}
    </div>
  )
}
