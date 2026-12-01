import { useState, type FormEvent, type ReactNode } from 'react'
import { Link, useSearchParams } from 'react-router'

import { useAuditLog, type AuditEntry, type AuditFilters } from '../../features/admin/audit-api'
import { longDateTime } from '../../lib/format'

const inputClass =
  'mt-1 block w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-[15px] focus:border-brand-600 focus:ring-2 focus:ring-brand-100 focus:outline-none'

const uuidPattern = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i

function filtersFrom(params: URLSearchParams): AuditFilters {
  return {
    actorId: params.get('actorId') ?? '',
    action: params.get('action') ?? '',
    entity: params.get('entity') ?? '',
    entityId: params.get('entityId') ?? '',
    from: params.get('from') ?? '',
    to: params.get('to') ?? '',
  }
}

function searchParamsFor(filters: AuditFilters): URLSearchParams {
  const params = new URLSearchParams()
  for (const [key, value] of Object.entries(filters)) {
    const trimmed = value.trim()
    if (trimmed) params.set(key, trimmed)
  }
  return params
}

/** Calendar-day value for a date input. An instant already in the address is shown as its local day. */
function dateInputValue(value: string): string {
  if (/^\d{4}-\d{2}-\d{2}$/.test(value)) return value
  if (!value) return ''
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return ''
  const month = String(date.getMonth() + 1).padStart(2, '0')
  const day = String(date.getDate()).padStart(2, '0')
  return `${date.getFullYear()}-${month}-${day}`
}

/** Search the platform audit log. The address carries the filters, so a user or listing page can link here. */
export function AdminAuditPage() {
  const [params, setParams] = useSearchParams()
  const filters = filtersFrom(params)
  const log = useAuditLog(filters)
  const rows = log.data?.pages.flatMap((page) => page.entries) ?? []

  return (
    <div>
      <h2 className="text-3xl font-bold tracking-tight">Audit log</h2>
      <p className="mt-1 text-slate-600">
        Who changed what. Action is an exact match, such as user.role_changed or deal.escrow_funded. Newest first.
      </p>

      <Filters key={params.toString()} initial={filters} onSearch={(next) => setParams(searchParamsFor(next))} />

      <section className="mt-6 overflow-x-auto rounded-2xl border border-slate-200 bg-white" aria-live="polite">
        {log.isPending ? (
          <p className="p-6 text-slate-500 animate-loading">Loading the audit log…</p>
        ) : log.isError ? (
          <p role="alert" className="p-6 text-red-700">{log.error.message}</p>
        ) : rows.length === 0 ? (
          <p className="p-6 text-slate-600">No entries match.</p>
        ) : (
          <table className="w-full min-w-[48rem] text-left text-[15px]">
            <thead className="border-b border-slate-200 text-sm text-slate-500">
              <tr>
                <th scope="col" className="px-4 py-3 font-medium">When</th>
                <th scope="col" className="px-4 py-3 font-medium">Actor</th>
                <th scope="col" className="px-4 py-3 font-medium">Action</th>
                <th scope="col" className="px-4 py-3 font-medium">Entity</th>
                <th scope="col" className="px-4 py-3 font-medium">Entity id</th>
                <th scope="col" className="px-4 py-3 font-medium">Data</th>
              </tr>
            </thead>
            <tbody>
              {rows.map((entry) => <Row key={entry.id} entry={entry} />)}
            </tbody>
          </table>
        )}
        {log.hasNextPage && !log.isError && (
          <div className="border-t border-slate-200 p-3 text-center">
            <button type="button" onClick={() => void log.fetchNextPage()} className="rounded-lg px-4 py-2 font-semibold text-brand-700 hover:bg-slate-50">
              Load more
            </button>
          </div>
        )}
      </section>
    </div>
  )
}

function Filters({ initial, onSearch }: { initial: AuditFilters; onSearch: (filters: AuditFilters) => void }) {
  const [draft, setDraft] = useState({ ...initial, from: dateInputValue(initial.from), to: dateInputValue(initial.to) })

  function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    onSearch(draft)
  }

  function set(key: keyof AuditFilters, value: string) {
    setDraft((current) => ({ ...current, [key]: value }))
  }

  return (
    <form onSubmit={onSubmit} className="mt-5 flex flex-wrap items-end gap-2">
      <Field label="Actor id">
        <input id="audit-actor" value={draft.actorId} onChange={(e) => set('actorId', e.target.value)} placeholder="Account id" className={inputClass} />
      </Field>
      <Field label="Action">
        <input id="audit-action" value={draft.action} onChange={(e) => set('action', e.target.value)} placeholder="user.role_changed" className={inputClass} />
      </Field>
      <Field label="Entity">
        <input id="audit-entity" value={draft.entity} onChange={(e) => set('entity', e.target.value)} placeholder="user" className={inputClass} />
      </Field>
      <Field label="Entity id">
        <input id="audit-entity-id" value={draft.entityId} onChange={(e) => set('entityId', e.target.value)} placeholder="Record id" className={inputClass} />
      </Field>
      <Field label="From">
        <input id="audit-from" type="date" value={draft.from} onChange={(e) => set('from', e.target.value)} className={inputClass} />
      </Field>
      <Field label="To">
        <input id="audit-to" type="date" value={draft.to} onChange={(e) => set('to', e.target.value)} className={inputClass} />
      </Field>
      <button type="submit" className="press rounded-lg bg-ink px-4 py-2 text-[15px] font-semibold text-white hover:bg-ink-soft">
        Search
      </button>
    </form>
  )
}

function Field({ label, children }: { label: string; children: ReactNode }) {
  return (
    <label className="block min-w-40 flex-1 text-sm font-medium text-slate-700">
      {label}
      {children}
    </label>
  )
}

function Row({ entry }: { entry: AuditEntry }) {
  const data = auditDataText(entry.data)
  return (
    <tr className="border-b border-slate-100 last:border-0">
      <td className="px-4 py-3 whitespace-nowrap text-slate-600">{longDateTime(entry.createdAt)}</td>
      <td className="px-4 py-3 whitespace-nowrap">
        {entry.actorId ? (
          <Link to={`/admin/users/${entry.actorId}`} className="font-semibold text-brand-700 hover:text-brand-900 hover:underline">
            {entry.actorName}
          </Link>
        ) : (
          entry.actorName
        )}
      </td>
      <td className="px-4 py-3 font-mono text-sm whitespace-nowrap">{entry.action}</td>
      <td className="px-4 py-3 whitespace-nowrap text-slate-600">{entry.entity}</td>
      <td className="px-4 py-3 font-mono text-sm break-all">
        <EntityId entity={entry.entity} id={entry.entityId} />
      </td>
      <td className="max-w-xs truncate px-4 py-3 font-mono text-sm text-slate-600" title={data.title}>
        {data.text}
      </td>
    </tr>
  )
}

function EntityId({ entity, id }: { entity: string; id: string }) {
  const href = entity === 'user' && uuidPattern.test(id)
    ? `/admin/users/${id}`
    : entity === 'listing' && uuidPattern.test(id)
      ? `/admin/listings/${id}`
      : ''
  if (!href) return id
  return <Link to={href} className="text-brand-700 hover:text-brand-900 hover:underline">{id}</Link>
}

function auditDataText(data: Record<string, unknown>): { text: string; title?: string } {
  if (Object.keys(data).length === 0) return { text: '—' }
  const full = JSON.stringify(data)
  if (full.length <= 120) return { text: full }
  return { text: `${full.slice(0, 117)}…`, title: full }
}
