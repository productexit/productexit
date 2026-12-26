export type SortOrder = 'asc' | 'desc'
export type Sort<C extends string> = { column: C; order: SortOrder }

/** What a click on a heading does: sort by it, then the other way round, then back to the table's own order. */
export function nextSort<C extends string>(current: Sort<C> | null, column: C, first: SortOrder): Sort<C> | null {
  if (current?.column !== column) return { column, order: first }
  return current.order === first ? { column, order: first === 'asc' ? 'desc' : 'asc' } : null
}

/**
 * Keeps the rows on screen while the same search loads in another order, so the
 * heading just pressed keeps focus. Another search starts empty. Expects a
 * query key that ends in filters, sort.
 */
export function keepWhileSorting(filters: unknown) {
  return <T>(previous: T | undefined, query: { queryKey: readonly unknown[] } | undefined): T | undefined =>
    JSON.stringify(query?.queryKey.at(-2)) === JSON.stringify(filters) ? previous : undefined
}
