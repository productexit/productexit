import { useState } from 'react'
import { FormError } from '../../components/form'
import type { Preview } from './api'

const views = [{ key: 'desktop', label: 'Desktop' }, { key: 'phone', label: 'Phone' }, { key: 'text', label: 'Plain text' }] as const
type View = (typeof views)[number]['key']

/** The email as the server will send it, with sample data. */
export function EmailPreviewPane({ preview }: { preview: Preview }) {
  const [view, setView] = useState<View>('desktop')
  const { data, error, updating } = preview
  return (
    <section aria-label="Preview" className="min-w-0 rounded-2xl border border-slate-200 bg-white">
      <div className="flex flex-wrap items-center gap-2 border-b border-slate-100 p-3">
        <div role="group" aria-label="Preview as" className="flex gap-1 rounded-lg bg-slate-100 p-1">
          {views.map((v) => (
            <button key={v.key} type="button" aria-pressed={view === v.key} onClick={() => setView(v.key)} className={`rounded-md px-3 py-1 text-sm font-semibold ${view === v.key ? 'bg-white shadow-sm' : 'text-slate-600 hover:text-ink'}`}>
              {v.label}
            </button>
          ))}
        </div>
        <span className="text-sm text-slate-500">{updating ? 'Updating…' : 'Sample data'}</span>
      </div>
      {error && <div className="px-3 pt-3"><FormError error={error} /></div>}
      {data && (
        <>
          <p className="px-4 py-3 text-sm"><span className="text-slate-500">Subject: </span><span className="font-semibold">{data.subject}</span></p>
          {view === 'text' ? (
            // eslint-disable-next-line jsx-a11y/no-noninteractive-tabindex -- it scrolls, so the keyboard must reach it
            <pre tabIndex={0} aria-label="Plain text version" role="region" className="max-h-[44rem] overflow-auto border-t border-slate-100 p-4 font-sans text-sm whitespace-pre-wrap">{data.body}</pre>
          ) : (
            <div className="overflow-hidden rounded-b-2xl bg-slate-100">
              {/* An empty sandbox: no scripts, forms or navigation, whatever the email holds. */}
              {/* A new frame per version: changing one's content would add a step to the Back button. */}
              <iframe key={data.html} title="Email preview" sandbox="" srcDoc={data.html} className={`mx-auto block h-[44rem] max-w-full bg-white ${view === 'phone' ? 'w-[375px]' : 'w-full'}`} />
            </div>
          )}
        </>
      )}
    </section>
  )
}
