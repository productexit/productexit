import { useState } from 'react'
import { timeAgo } from '../../lib/format'
import { useEmailDeliveries, useRequeueEmails } from './api'
import type { EmailDelivery, EmailTemplate } from './schemas'

function statusLabel(status: EmailDelivery['status']): string {
  switch (status) {
    case 'pending':
      return 'Queued'
    case 'sent':
      return 'Sent'
    case 'failed':
      return 'Failed'
    case 'skipped':
      return 'Skipped'
    default: {
      const exhaustive: never = status
      return exhaustive
    }
  }
}

function statusClass(status: EmailDelivery['status']): string {
  switch (status) {
    case 'sent':
      return 'bg-green-50 text-green-800'
    case 'failed':
      return 'bg-red-50 text-red-800'
    case 'pending':
      return 'bg-amber-50 text-amber-900'
    case 'skipped':
      return 'bg-slate-100 text-slate-700'
    default: {
      const exhaustive: never = status
      return exhaustive
    }
  }
}

/** The outbox: what was queued, sent, skipped or failed, newest first. */
export function Deliveries({ templates }: { templates: EmailTemplate[] }) {
  const [template, setTemplate] = useState('')
  const query = useEmailDeliveries(template)
  const requeue = useRequeueEmails()
  const names = new Map(templates.map((t) => [t.key, t.name]))
  const hasFailed = query.data?.some((d) => d.status === 'failed') ?? false

  return (
    <section aria-labelledby="deliveries-heading" className="rounded-2xl border border-slate-200 bg-white p-5">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h3 id="deliveries-heading" className="text-2xl font-bold tracking-tight">Recent deliveries</h3>
          <p className="text-slate-600">The latest 100 emails. Failed ones were retried 6 times. A hard bounce or spam complaint is skipped and not sent.</p>
        </div>
        <label className="text-sm font-medium text-slate-700">
          Template
          <select
            value={template}
            onChange={(e) => setTemplate(e.target.value)}
            className="mt-1 block rounded-md border border-slate-300 bg-white px-3 py-2 text-slate-900"
          >
            <option value="">All templates</option>
            {templates.map((t) => (
              <option key={t.key} value={t.key}>{t.name}</option>
            ))}
          </select>
        </label>
      </div>
      {template && hasFailed && (
        <div className="mt-4 flex flex-wrap items-center gap-3">
          <button
            type="button"
            disabled={requeue.isPending}
            onClick={() => requeue.mutate({ template })}
            className="rounded-md border border-slate-300 px-3 py-1.5 text-sm font-semibold text-slate-800 hover:bg-slate-50 disabled:opacity-50"
          >
            Requeue all failed {names.get(template) ?? template} emails
          </button>
          <span className="text-sm text-slate-500">Fix the cause first. Only the last 7 days are requeued.</span>
        </div>
      )}
      {requeue.isError && <p role="alert" className="mt-2 text-red-700">{requeue.error.message}</p>}
      {requeue.isSuccess && (
        <p role="status" className="mt-2 text-slate-700">
          {requeue.data.requeued === 1 ? '1 email was requeued.' : `${requeue.data.requeued} emails were requeued.`}
        </p>
      )}
      {query.isPending ? (
        <p className="mt-4 text-slate-500 animate-loading">Loading deliveries…</p>
      ) : query.isLoadingError ? (
        <p role="alert" className="mt-4 text-red-700">{query.error.message}</p>
      ) : query.data.length === 0 ? (
        <p className="mt-4 text-slate-600">No emails yet.</p>
      ) : (
        <div className="relative mt-4 overflow-x-auto">
          <table className="w-full text-left text-sm">
            <thead className="text-slate-500">
              <tr>
                <th scope="col" className="py-2 pr-4 font-medium">Email</th>
                <th scope="col" className="py-2 pr-4 font-medium">To</th>
                <th scope="col" className="py-2 pr-4 font-medium">Status</th>
                <th scope="col" className="py-2 pr-4 font-medium">When</th>
                <th scope="col" className="py-2 font-medium">Detail</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {query.data.map((d) => (
                <tr key={d.id}>
                  <td className="py-2 pr-4">{names.get(d.templateKey) ?? d.templateKey}</td>
                  <td className="py-2 pr-4">{d.recipient}</td>
                  <td className="py-2 pr-4">
                    <span className={`rounded-full px-2.5 py-0.5 font-semibold ${statusClass(d.status)}`}>
                      {statusLabel(d.status)}
                    </span>
                    {d.attempts > 0 && d.status !== 'sent' && (
                      <span className="ml-2 text-slate-500">{d.attempts} {d.attempts === 1 ? 'try' : 'tries'}</span>
                    )}
                  </td>
                  <td className="py-2 pr-4 whitespace-nowrap">{timeAgo(d.sentAt ?? d.createdAt)}</td>
                  <td className="py-2 text-slate-600">
                    {d.lastError}
                    {d.status === 'failed' && (
                      <button
                        type="button"
                        disabled={requeue.isPending}
                        onClick={() => requeue.mutate({ ids: [d.id] })}
                        aria-label={`Requeue the ${names.get(d.templateKey) ?? d.templateKey} email`}
                        className="ml-2 font-semibold text-brand-700 hover:underline disabled:opacity-50"
                      >
                        Requeue
                      </button>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </section>
  )
}
