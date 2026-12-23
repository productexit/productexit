import { Link } from 'react-router'
import { pageNumbers } from './browse-url'

const box = 'flex h-11 min-w-11 items-center justify-center rounded-lg px-3 text-[15px] font-semibold'

/** Numbered pages as real links, so they can be shared, opened in a tab and followed by search engines. */
export function Pagination({ page, pages, href, onNavigate }: { page: number; pages: number; href: (page: number) => string; onNavigate: () => void }) {
  if (pages <= 1) return null
  const link = (to: number, label: string, text: string) => (
    <Link to={href(to)} preventScrollReset aria-label={label} onClick={onNavigate} className={`${box} border border-slate-300 bg-white hover:border-slate-400`}>
      {text}
    </Link>
  )
  return (
    <nav aria-label="Pages" className="mt-10">
      <ul className="flex flex-wrap items-center justify-center gap-1.5">
        {page > 1 && <li>{link(page - 1, 'Previous page', 'Previous')}</li>}
        {pageNumbers(page, pages).map((n, i) => (
          <li key={n ?? `gap-${i}`}>
            {n === null ? (
              <span aria-hidden="true" className="px-1 text-slate-500">…</span>
            ) : n === page ? (
              <span aria-current="page" className={`${box} bg-ink text-white`}><span className="sr-only">Page </span>{n}</span>
            ) : (
              link(n, `Page ${n}`, String(n))
            )}
          </li>
        ))}
        {page < pages && <li>{link(page + 1, 'Next page', 'Next')}</li>}
      </ul>
    </nav>
  )
}
