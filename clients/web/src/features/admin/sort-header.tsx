import { nextSort, type Sort, type SortOrder } from './sort'

/** A column heading that sorts its table. */
export function SortHeader<C extends string>({ column, label, sort, onSort, first = 'asc', className = '' }: {
  column: C
  label: string
  /** The order on screen, or null when no heading describes it. */
  sort: Sort<C> | null
  onSort: (next: Sort<C> | null) => void
  /** The first click's direction: 'desc' where the biggest or newest matters most. */
  first?: SortOrder
  className?: string
}) {
  const order = sort?.column === column ? sort.order : null
  return (
    <th scope="col" aria-sort={order === null ? undefined : order === 'asc' ? 'ascending' : 'descending'} className={`font-medium ${className}`}>
      <button
        type="button"
        onClick={() => onSort(nextSort(sort, column, first))}
        className={`group inline-flex items-center gap-1 rounded whitespace-nowrap hover:text-ink focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-brand-600 ${order ? 'text-ink' : ''}`}
      >
        {label}
        <span aria-hidden="true" className={order ? '' : 'opacity-0 group-hover:opacity-60 group-focus-visible:opacity-60'}>
          {(order ?? first) === 'asc' ? '↑' : '↓'}
        </span>
      </button>
    </th>
  )
}
