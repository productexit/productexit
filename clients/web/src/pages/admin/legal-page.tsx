import { useState, type FormEvent } from 'react'
import { FormError } from '../../components/form'
import {
  legalKindSchema,
  useAdminLegal,
  useDiscardLegalDraft,
  usePublishLegal,
  useSaveLegalDraft,
  type AdminLegalDocument,
  type LegalKind,
} from '../../features/legal/api'
import { LegalMarkdown } from '../../features/legal/legal-markdown'
import { longDate } from '../../lib/format'

const field = 'mt-1 block w-full rounded-md border border-slate-300 px-3 py-2 text-slate-900 shadow-sm focus:border-brand-600 focus:ring-2 focus:ring-brand-100 focus:outline-none'

/** Draft, preview and publish the legal documents. A published version never changes. */
export function AdminLegalPage() {
  const docs = useAdminLegal()
  const [kind, setKind] = useState<LegalKind>('terms')
  const ofKind = docs.data?.filter((d) => d.kind === kind) ?? []
  const draft = ofKind.find((d) => d.draft)
  const published = ofKind.filter((d) => !d.draft)

  return (
    <div>
      <h2 className="text-3xl font-bold tracking-tight">Legal</h2>
      <p className="mt-1 text-slate-600">Each save replaces the draft. Publishing makes a version permanent and starts its effective date.</p>
      <div className="mt-4 flex flex-wrap gap-2" role="group" aria-label="Document">
        {legalKindSchema.options.map((k) => (
          <button
            key={k}
            type="button"
            aria-pressed={kind === k}
            onClick={() => setKind(k)}
            className={`rounded-full border px-3 py-1 text-sm font-semibold ${kind === k ? 'border-ink bg-ink text-white' : 'border-slate-300 hover:bg-white'}`}
          >
            {k.replaceAll('_', ' ')}
          </button>
        ))}
      </div>
      {docs.isPending ? (
        <p className="mt-6 text-slate-500 animate-loading">Loading…</p>
      ) : docs.isLoadingError ? (
        <p role="alert" className="mt-6 text-red-700">{docs.error.message}</p>
      ) : (
        <div className="mt-6 space-y-6">
          <Editor key={`${kind}-${draft?.id ?? published[0]?.id}`} kind={kind} draft={draft} base={draft ?? published[0]} />
          <section className="rounded-2xl border border-slate-200 bg-white p-6">
            <h3 className="text-xl font-bold">Published versions</h3>
            <ul className="mt-3 space-y-1 text-[15px]">
              {published.map((d) => (
                <li key={d.id}>
                  Version {d.version} · published {d.publishedAt ? longDate(d.publishedAt) : ''} · effective {longDate(d.effectiveAt)}
                  {d.requiresReacceptance && ' · asked for re-acceptance'}
                </li>
              ))}
            </ul>
          </section>
        </div>
      )}
    </div>
  )
}

function toLocalInput(iso: string): string {
  const d = new Date(iso)
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`
}

function Editor({ kind, draft, base }: { kind: LegalKind; draft: AdminLegalDocument | undefined; base: AdminLegalDocument | undefined }) {
  const save = useSaveLegalDraft()
  const publish = usePublishLegal()
  const discard = useDiscardLegalDraft()
  const [body, setBody] = useState(base?.body ?? '')
  const [effective, setEffective] = useState(() => toLocalInput(draft?.effectiveAt ?? new Date(Date.now() + 15 * 86_400_000).toISOString()))
  const [reaccept, setReaccept] = useState(draft?.requiresReacceptance ?? false)
  const [preview, setPreview] = useState(false)

  const input = () => ({ kind, body, effectiveAt: new Date(effective).toISOString(), requiresReacceptance: reaccept })

  // What is published is the saved draft, never what is only typed here.
  const unsaved = draft !== undefined &&
    (body.trim() !== draft.body.trim() || effective !== toLocalInput(draft.effectiveAt) || reaccept !== draft.requiresReacceptance)

  function onSave(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    save.mutate(input())
  }

  return (
    <section className="rounded-2xl border border-slate-200 bg-white p-6" aria-label="Draft">
      <h3 className="text-xl font-bold">{draft ? `Draft of version ${draft.version}` : 'Start a new version'}</h3>
      <form onSubmit={onSave} className="mt-3 space-y-4">
        <label className="block text-sm font-medium text-slate-700">
          Text (Markdown)
          <textarea value={body} onChange={(e) => setBody(e.target.value)} rows={14} required className={`${field} font-mono text-sm`} />
        </label>
        {kind === 'fees' && (
          <p className="text-sm text-slate-500">
            Keep the {'{{…}}'} placeholders, such as {'{{success_fee_percent}}'} and {'{{listing_plans}}'}: they are filled from the live platform settings and billing catalog. Save the draft to preview them.
          </p>
        )}
        <div className="grid gap-4 sm:grid-cols-2">
          <label className="block text-sm font-medium text-slate-700">
            Takes effect
            <input type="datetime-local" value={effective} onChange={(e) => setEffective(e.target.value)} required className={field} />
          </label>
          {(kind === 'terms' || kind === 'privacy') && (
            <label className="flex items-start gap-2 pt-6 text-[15px]">
              <input type="checkbox" className="mt-1" checked={reaccept} onChange={(e) => setReaccept(e.target.checked)} />
              <span>Everyone must accept it again. Needs at least 14 days of notice, and emails every active member.</span>
            </label>
          )}
        </div>
        <FormError error={save.error ?? publish.error ?? discard.error} />
        <div className="flex flex-wrap gap-2">
          <button type="submit" disabled={save.isPending} className="press rounded-lg bg-ink px-4 py-2 font-semibold text-white hover:bg-ink-soft disabled:opacity-60">Save draft</button>
          <button type="button" onClick={() => setPreview((p) => !p)} className="rounded-lg border border-slate-300 px-4 py-2 font-semibold hover:bg-slate-50">{preview ? 'Hide preview' : 'Preview'}</button>
          {draft && (
            <>
              <button type="button" disabled={publish.isPending || save.isPending || unsaved} onClick={() => {
                const asks = draft.requiresReacceptance ? ' Every active member is emailed and must accept it.' : ''
                if (window.confirm(`Publish version ${draft.version} (${kind.replaceAll('_', ' ')}), effective ${longDate(draft.effectiveAt)}? It can never be changed or removed.${asks}`)) publish.mutate(draft.id)
              }} className="press rounded-lg bg-brand-700 px-4 py-2 font-semibold text-white hover:bg-brand-800 disabled:opacity-60">Publish…</button>
              <button type="button" disabled={discard.isPending} onClick={() => { if (window.confirm('Discard this draft? Its text is deleted.')) discard.mutate(draft.id) }} className="rounded-lg px-4 py-2 font-semibold text-red-700 hover:bg-red-50">Discard draft</button>
            </>
          )}
        </div>
        {unsaved && <p role="status" className="text-sm text-amber-800">You have unsaved changes. Save the draft before you publish it.</p>}
      </form>
      {preview && (
        <div className="mt-6 rounded-xl border border-slate-200 p-6" aria-label="Preview">
          <LegalMarkdown source={(draft?.body === body ? draft.renderedBody : body) || ''} />
        </div>
      )}
    </section>
  )
}
