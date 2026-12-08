import { useEffect, useId, useState, type KeyboardEvent } from 'react'
import { categories, categoryLabel, categoryMatches } from '../marketplace/labels'
import type { Category } from '../marketplace/schemas'

type Props = {
  id: string
  value: Category | ''
  onChange: (category: Category) => void
}

/**
 * Category picker for a new listing. The full industry list is long, so the
 * field filters it as the seller types.
 */
export function CategoryField({ id, value, onChange }: Props) {
  const listId = useId()
  const [open, setOpen] = useState(false)
  const [query, setQuery] = useState('')
  const [active, setActive] = useState(0)
  const matches = categories.filter((category) => categoryMatches(category, query))
  const optionId = (index: number) => `${listId}-opt-${index}`

  useEffect(() => {
    if (!open) return
    document.getElementById(`${listId}-opt-${active}`)?.scrollIntoView({ block: 'nearest' })
  }, [active, open, listId])

  function choose(category: Category) {
    onChange(category)
    setQuery('')
    setOpen(false)
  }

  function onKeyDown(event: KeyboardEvent<HTMLInputElement>) {
    if (event.key === 'ArrowDown') {
      event.preventDefault()
      if (!open) {
        setOpen(true)
        return
      }
      setActive((index) => Math.min(index + 1, Math.max(matches.length - 1, 0)))
      return
    }
    if (!open) return
    if (event.key === 'ArrowUp') {
      event.preventDefault()
      setActive((index) => Math.max(index - 1, 0))
    } else if (event.key === 'Enter') {
      event.preventDefault()
      const category = matches[active]
      if (category) choose(category)
    } else if (event.key === 'Escape') {
      setOpen(false)
      setQuery('')
    }
  }

  return (
    <div className="relative">
      <input
        id={id}
        role="combobox"
        aria-autocomplete="list"
        aria-expanded={open}
        aria-controls={listId}
        aria-activedescendant={open && matches[active] ? optionId(active) : undefined}
        autoComplete="off"
        placeholder="Search categories"
        value={open ? query : value ? categoryLabel(value) : ''}
        onChange={(event) => {
          setQuery(event.target.value)
          setActive(0)
          setOpen(true)
        }}
        onFocus={() => {
          setQuery('')
          setOpen(true)
          const selected = value === '' ? 0 : Math.max(categories.indexOf(value), 0)
          setActive(selected)
        }}
        onBlur={() => {
          setOpen(false)
          setQuery('')
        }}
        onKeyDown={onKeyDown}
        className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2.5 focus:border-brand-600 focus:ring-2 focus:ring-brand-100 focus:outline-none"
      />
      {open && (
        <ul
          id={listId}
          role="listbox"
          aria-label="Categories"
          className="absolute z-30 mt-1 max-h-60 w-full overflow-y-auto rounded-lg border border-slate-200 bg-white py-1 shadow-lg"
        >
          {matches.length === 0 && <li role="option" aria-disabled="true" aria-selected="false" className="px-3 py-2 text-sm text-slate-500">No categories match.</li>}
          {matches.map((category, index) => (
            <li key={category} role="none">
              <button
                type="button"
                id={optionId(index)}
                role="option"
                aria-selected={index === active}
                onMouseDown={(event) => event.preventDefault()}
                onMouseEnter={() => setActive(index)}
                onClick={() => choose(category)}
                className={`block w-full px-3 py-2 text-left text-[15px] ${index === active ? 'bg-slate-100' : 'hover:bg-slate-50'}`}
              >
                {categoryLabel(category)}
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  )
}
