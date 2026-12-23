import { Link, useParams } from 'react-router'
import { legalSlug, useLegalDocument, type LegalKind } from '../features/legal/api'
import { LegalMarkdown } from '../features/legal/legal-markdown'
import { longDate } from '../lib/format'
import { PageError } from '../components/page-error'
import { NotFoundPage } from './not-found-page'

const KIND_BY_SLUG: Record<string, LegalKind> = {
  terms: 'terms', privacy: 'privacy', fees: 'fees', 'acceptable-use': 'acceptable_use', cookies: 'cookies',
}

/** /legal/<kind>: the version in force, or an earlier one at /legal/<kind>/v/<n>. */
export function LegalPage() {
  const { kind: slug = '', version } = useParams()
  const kind = KIND_BY_SLUG[slug]
  const n = version === undefined ? null : Number(version)
  const invalid = !kind || (n !== null && (!Number.isInteger(n) || n < 1))
  return invalid ? <NotFoundPage /> : <LegalView slug={slug} version={n} />
}

function LegalView({ slug, version }: { slug: string; version: number | null }) {
  const doc = useLegalDocument(slug, version)
  if (doc.isPending) return <p className="mx-auto max-w-3xl px-6 py-16 text-slate-500 animate-loading">Loading…</p>
  if (doc.isLoadingError) return <PageError error={doc.error} onRetry={() => void doc.refetch()} />
  const d = doc.data
  return (
    <div className="mx-auto max-w-3xl px-6 py-12">
      {!d.current && (
        <p role="status" className="mb-6 rounded-xl bg-amber-50 px-4 py-3 text-[15px] text-amber-900">
          This is version {d.version}, not the one in force.{' '}
          <Link to={`/legal/${slug}`} className="font-semibold underline underline-offset-2">Read the current version</Link>.
        </p>
      )}
      {d.upcoming && (
        <p role="status" className="mb-6 rounded-xl bg-brand-50 px-4 py-3 text-[15px] text-brand-900">
          Version {d.upcoming.version} takes effect on {longDate(d.upcoming.effectiveAt)}.{' '}
          <Link to={`/legal/${slug}/v/${d.upcoming.version}`} className="font-semibold underline underline-offset-2">Read it now</Link>.
        </p>
      )}
      <LegalMarkdown source={d.body} />
      <p className="mt-10 border-t border-slate-200 pt-4 text-sm text-slate-500">
        Last updated {d.publishedAt ? longDate(d.publishedAt) : ''} · version {d.version}, effective {longDate(d.effectiveAt)}
      </p>
      {d.versions.length > 1 && (
        <nav aria-label="Earlier versions" className="mt-4 text-sm">
          <p className="font-semibold text-slate-600">Versions</p>
          <ul className="mt-1 space-y-1">
            {d.versions.map((v) => (
              <li key={v.id}>
                <Link to={`/legal/${legalSlug(d.kind)}/v/${v.version}`} className="text-brand-700 hover:underline" aria-current={v.version === d.version ? 'page' : undefined}>
                  Version {v.version} · effective {longDate(v.effectiveAt)}
                </Link>
              </li>
            ))}
          </ul>
        </nav>
      )}
    </div>
  )
}
