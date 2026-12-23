import { useRef } from 'react'
import { CloseIcon } from '../../components/icons'
import { clearFilters, filterChips } from './filter-chips'
import type { MarketplaceFilters } from './filters'

/** The filters in use, above the results. `onEmptied` takes the focus when the last chip goes. */
export function ActiveFilters({ filters, currency, onChange, onEmptied }: {
  filters: MarketplaceFilters
  currency: string
  onChange: (next: MarketplaceFilters) => void
  onEmptied: () => void
}) {
  const list = useRef<HTMLUListElement>(null)
  const chips = filterChips(filters, currency)
  if (chips.length === 0) return null
  return (
    <ul ref={list} aria-label="Filters in use" className="flex flex-wrap items-center gap-2">
      {chips.map((chip, i) => (
        <li key={chip.id}>
          <button
            type="button"
            aria-label={`Remove filter: ${chip.label}`}
            onClick={() => {
              // The button goes with its filter, so move the focus to a neighbour first.
              const buttons = list.current?.querySelectorAll('button') ?? []
              const neighbour = buttons[i === chips.length - 1 ? i - 1 : i + 1]
              if (neighbour && chips.length > 1) neighbour.focus()
              else onEmptied()
              onChange(chip.without)
            }}
            className="flex min-h-9 items-center gap-1.5 rounded-full bg-brand-50 py-1.5 pr-2.5 pl-3.5 text-sm font-medium text-brand-800 hover:bg-brand-100"
          >
            {chip.label}
            <CloseIcon className="size-3.5" />
          </button>
        </li>
      ))}
      <li>
        <button
          type="button"
          onClick={() => {
            onEmptied()
            onChange(clearFilters(filters))
          }}
          className="min-h-9 px-2 text-sm font-semibold text-brand-700 hover:text-brand-800"
        >
          Clear all
        </button>
      </li>
    </ul>
  )
}
