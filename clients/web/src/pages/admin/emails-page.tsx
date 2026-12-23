import { useState } from 'react'
import { FormError } from '../../components/form'
import {
  usePreviewEmailTemplate,
  useResetEmailTemplate,
  useSaveEmailTemplate,
  useSendTestEmail,
  useEmailDeliveries,
  useEmailTemplates,
  useRequeueEmails,
  type EmailDelivery,
  type EmailTemplate,
} from '../../features/admin/api'
import { longDate, timeAgo } from '../../lib/format'

/** Edit the emails people receive. Placeholders like {{.Name}} are filled in when sent. */
export function AdminEmailsPage() {
  const query = useEmailTemplates()
  const [selected, setSelected] = useState<string | null>(null)

  return (
    <div>
      <h2 className="text-3xl font-bold tracking-tight">Email templates</h2>
      <p className="mt-1 text-slate-600">Plain-text emails. Changes apply to the next email sent.</p>
      {query.isPending ? (
        <p className="mt-6 text-slate-500 animate-loading">Loading templates…</p>
      ) : query.isLoadingError ? (
        <p role="alert" className="mt-6 text-red-700">{query.error.message}</p>
      ) : (
        <div className="mt-6 space-y-5">
          {!query.data.emailConfigured && (
            <p role="note" className="rounded-xl bg-amber-50 px-4 py-3 text-amber-900">
              Email isn't set up yet, so nothing is being sent. Add SMTP details under Integrations.
            </p>
          )}
          <ul className="space-y-3">
            {query.data.templates.map((t) => {
              const open = (selected ?? '') === t.key
              return (
                <li key={t.key} className="rounded-2xl border border-slate-200 bg-white">
                  <button
                    type="button"
                    aria-expanded={open}
                    onClick={() => setSelected(open ? null : t.key)}
                    className="flex w-full items-start justify-between gap-4 p-5 text-left"
                  >
                    <span>
                      <span className="block text-lg font-bold">{t.name}</span>
                      <span className="block text-slate-600">{t.description}</span>
                    </span>
                    <span className="shrink-0 text-sm text-slate-500">
                      {t.customized && t.updatedAt ? `Edited ${longDate(t.updatedAt)}` : 'Default'}
                    </span>
                  </button>
                  {open && <Editor key={t.key} template={t} />}
                </li>
              )
            })}
          </ul>
          <Deliveries templates={query.data.templates} />
        </div>
      )}
    </div>
  )
}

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
function Deliveries({ templates }: { templates: EmailTemplate[] }) {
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

function Editor({ template }: { template: EmailTemplate }) {
  const [subject, setSubject] = useState(template.subject)
  const [body, setBody] = useState(template.body)
  const save = useSaveEmailTemplate()
  const reset = useResetEmailTemplate()
  const preview = usePreviewEmailTemplate()
  const test = useSendTestEmail()
  const changed = subject !== template.subject || body !== template.body
  const input = { key: template.key, subject, body }

  return (
    <div className="border-t border-slate-100 p-5">
      <div className="space-y-4">
        <label className="block text-sm font-medium text-slate-700">
          Subject
          <input
            value={subject}
            onChange={(e) => setSubject(e.target.value)}
            maxLength={200}
            className="mt-1 block w-full rounded-md border border-slate-300 px-3 py-2 text-slate-900 focus:border-brand-600 focus:ring-2 focus:ring-brand-100 focus:outline-none"
          />
        </label>
        <label className="block text-sm font-medium text-slate-700">
          Body
          <textarea
            value={body}
            onChange={(e) => setBody(e.target.value)}
            rows={14}
            maxLength={10000}
            className="mt-1 block w-full rounded-md border border-slate-300 px-3 py-2 font-mono text-sm text-slate-900 focus:border-brand-600 focus:ring-2 focus:ring-brand-100 focus:outline-none"
          />
        </label>
        <div>
          <p className="text-sm font-medium text-slate-700">Placeholders</p>
          <ul className="mt-1 flex flex-wrap gap-2">
            {template.variables.map((v) => (
              <li key={v.name} title={v.help}>
                <button
                  type="button"
                  onClick={() => setBody((b) => `${b}{{.${v.name}}}`)}
                  className="rounded-md bg-slate-100 px-2 py-1 font-mono text-sm hover:bg-slate-200"
                >
                  {`{{.${v.name}}}`}
                </button>
                <span className="sr-only">{v.help}</span>
              </li>
            ))}
          </ul>
        </div>
      </div>

      <div className="mt-5 flex flex-wrap gap-2">
        <button
          type="button"
          disabled={!changed || save.isPending}
          onClick={() => save.mutate(input)}
          className="press rounded-lg bg-ink px-4 py-2 font-semibold text-white hover:bg-ink-soft disabled:opacity-50"
        >
          {save.isPending ? 'Saving…' : 'Save'}
        </button>
        <button type="button" onClick={() => preview.mutate(input)} className="rounded-lg border border-slate-300 px-4 py-2 font-semibold hover:bg-slate-50">
          Preview
        </button>
        <button type="button" disabled={test.isPending} onClick={() => test.mutate(input)} className="rounded-lg border border-slate-300 px-4 py-2 font-semibold hover:bg-slate-50 disabled:opacity-50">
          {test.isPending ? 'Sending…' : 'Send me a test'}
        </button>
        {template.customized && (
          <button
            type="button"
            disabled={reset.isPending}
            onClick={() => {
              if (window.confirm('Restore the built-in text for this email?')) reset.mutate(template.key, { onSuccess: (restored) => { setSubject(restored.subject); setBody(restored.body) } })
            }}
            className="rounded-lg px-4 py-2 font-semibold text-slate-700 hover:bg-slate-100"
          >
            Restore default
          </button>
        )}
      </div>

      <div className="mt-3 space-y-2">
        <FormError error={save.error ?? preview.error ?? test.error ?? reset.error} />
        {save.isSuccess && !changed && <p role="status" className="text-green-700">Saved</p>}
        {test.isSuccess && <p role="status" className="text-green-700">Test sent to {test.data.sentTo}</p>}
      </div>

      {preview.data && (
        <div className="mt-4 rounded-xl border border-slate-200 bg-slate-50 p-4" aria-label="Preview">
          <p className="text-sm text-slate-500">Preview with sample data</p>
          <p className="mt-1 font-semibold">{preview.data.subject}</p>
          <pre className="mt-2 font-sans whitespace-pre-wrap">{preview.data.body}</pre>
        </div>
      )}
    </div>
  )
}
