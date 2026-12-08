import { useId, type ReactNode } from 'react'
import { Link } from 'react-router'

export type EmptyStateAction = { to: string; label: string }

type Props = {
  /** What is empty, said plainly. Rendered as a real heading so it shows in the page outline. */
  title: string
  /** h2 when the empty state replaces a whole page section, h3 inside one. */
  headingLevel?: 2 | 3
  /** One or two sentences on what will appear here and what to do meanwhile. */
  children?: ReactNode
  /** Links, the first one primary. */
  actions?: EmptyStateAction[]
  /** Controls that aren't links (a "Save search" button, a "Clear filters" button), shown after the links. */
  extra?: ReactNode
  className?: string
}

/**
 * An empty list or section turned into a next step. Use it instead of a bare
 * "nothing here" line: say what will appear, then link to what to do now.
 */
export function EmptyState({ title, headingLevel = 3, children, actions = [], extra, className = '' }: Props) {
  const id = useId()
  const Heading = headingLevel === 2 ? 'h2' : 'h3'
  return (
    <div aria-labelledby={id} role="group" className={`rounded-2xl border border-dashed border-slate-300 bg-white p-8 sm:p-10 ${className}`}>
      <Heading id={id} className="text-xl font-bold tracking-tight text-ink">{title}</Heading>
      {children && <div className="mt-2 max-w-2xl space-y-2 leading-relaxed text-slate-600">{children}</div>}
      {(actions.length > 0 || extra) && (
        <div className="mt-6 flex flex-wrap items-center gap-3">
          {actions.map((a, i) => (
            <Link
              key={a.to + a.label}
              to={a.to}
              className={
                i === 0
                  ? 'press rounded-lg bg-ink px-4 py-2.5 text-[15px] font-semibold text-white hover:bg-ink-soft'
                  : 'rounded-lg border border-slate-300 bg-white px-4 py-2.5 text-[15px] font-semibold text-ink hover:border-slate-400'
              }
            >
              {a.label}
            </Link>
          ))}
          {extra}
        </div>
      )}
    </div>
  )
}
