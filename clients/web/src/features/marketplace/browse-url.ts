import { writeFilters, type MarketplaceFilters } from './filters'

/**
 * The browse page. Never add a trailing slash: the iPhone app claims
 * `/listings/*`, so `/listings/?…` would open the app instead of this page.
 */
export const BROWSE_PATH = '/listings'

/** The browse page with these filters, on this page of the results. */
export function browseUrl(filters?: MarketplaceFilters, page = 1): string {
  const params = filters ? writeFilters(filters) : new URLSearchParams()
  if (page > 1) params.set('page', String(page))
  return params.size > 0 ? `${BROWSE_PATH}?${params}` : BROWSE_PATH
}

/** The API refuses offsets over 10,000. */
const MAX_PAGE = 400

/** The page number in the URL; anything that isn't one is page 1. */
export function readPage(params: URLSearchParams): number {
  const value = params.get('page') ?? ''
  return /^[1-9]\d{0,3}$/.test(value) ? Math.min(Number(value), MAX_PAGE) : 1
}

/** Page numbers to link: the first, the last, and those around the current one. null is a gap. */
export function pageNumbers(page: number, pages: number): (number | null)[] {
  const wanted = [1, page - 1, page, page + 1, pages].filter((n) => n >= 1 && n <= pages)
  const numbers = [...new Set(wanted)].sort((a, b) => a - b)
  const out: (number | null)[] = []
  for (const n of numbers) {
    const last = out.at(-1)
    // A gap of one page is shown as that page.
    if (typeof last === 'number' && n - last === 2) out.push(n - 1)
    else if (typeof last === 'number' && n - last > 2) out.push(null)
    out.push(n)
  }
  return out
}
