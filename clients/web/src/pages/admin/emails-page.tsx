import { Link, useParams, useSearchParams } from 'react-router'
import { useEmailTemplates } from '../../features/emails/api'
import { Deliveries } from '../../features/emails/deliveries'
import { DesignEditor } from '../../features/emails/design-editor'
import { TemplateEditor } from '../../features/emails/template-editor'
import { TemplateList } from '../../features/emails/template-list'

const tabs = [{ key: 'templates', label: 'Templates' }, { key: 'design', label: 'Design' }, { key: 'deliveries', label: 'Deliveries' }] as const

/** The emails people receive: what they say, how they look, and what was sent. */
export function AdminEmailsPage() {
  const query = useEmailTemplates()
  const { key } = useParams()
  const [params] = useSearchParams()
  const tab = key ? 'templates' : (tabs.find((t) => t.key === params.get('tab'))?.key ?? 'templates')
  const template = query.data?.templates.find((t) => t.key === key)

  return (
    <div>
      <h2 className="text-3xl font-bold tracking-tight">Email</h2>
      <nav aria-label="Email sections" className="mt-4 flex gap-1 border-b border-slate-200">
        {tabs.map((t) => (
          <Link
            key={t.key}
            to={t.key === 'templates' ? '/admin/emails' : `/admin/emails?tab=${t.key}`}
            aria-current={tab === t.key ? 'page' : undefined}
            className={`-mb-px border-b-2 px-4 py-2 font-semibold ${tab === t.key ? 'border-ink text-ink' : 'border-transparent text-slate-600 hover:text-ink'}`}
          >
            {t.label}
          </Link>
        ))}
      </nav>
      {query.isPending ? (
        <p className="mt-6 text-slate-500 animate-loading">Loading emails…</p>
      ) : query.isLoadingError ? (
        <p role="alert" className="mt-6 text-red-700">{query.error.message}</p>
      ) : (
        <div className="mt-5 space-y-5">
          {!query.data.emailConfigured && (
            <p role="note" className="rounded-xl bg-amber-50 px-4 py-3 text-amber-900">
              Email isn't set up yet, so nothing is being sent. Add SMTP details under Integrations.
            </p>
          )}
          {tab === 'deliveries' && <Deliveries templates={query.data.templates} />}
          {tab === 'design' && <DesignEditor templates={query.data.templates} />}
          {tab === 'templates' && (
            <div className="grid items-start gap-6 lg:grid-cols-[16rem_minmax(0,1fr)]">
              <div className={`lg:sticky lg:top-22 ${key ? 'hidden lg:block' : ''}`}><TemplateList templates={query.data.templates} /></div>
              <div className={key ? '' : 'hidden lg:block'}>
                {key && <Link to="/admin/emails" className="mb-3 inline-block font-semibold text-brand-700 hover:underline lg:hidden">← All emails</Link>}
                {template ? (
                  <TemplateEditor key={template.key} template={template} />
                ) : (
                  <p className="rounded-2xl border border-dashed border-slate-300 p-10 text-center text-slate-600">{key ? 'There is no email at this address.' : 'Choose an email to edit it.'}</p>
                )}
              </div>
            </div>
          )}
        </div>
      )}
    </div>
  )
}
