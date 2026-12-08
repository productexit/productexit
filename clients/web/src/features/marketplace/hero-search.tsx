import { useEffect, useId, useRef, useState, type FormEvent, type KeyboardEvent } from 'react'
import { useNavigate, useSearchParams } from 'react-router'
import { SearchIcon } from '../../components/icons'
import { useListingFacets, useListingSuggestions } from './api'
import { readFilters, writeFilters, type MarketplaceFilters } from './filters'
import { categories, categoryLabel } from './labels'
import type { Category, ListingSummary } from './schemas'

const DEBOUNCE_MS = 150

type Suggestion =
  | { key: string; kind: 'listing'; listing: ListingSummary }
  | { key: string; kind: 'category'; category: Category; label: string }
  | { key: string; kind: 'stack'; name: string }
  | { key: string; kind: 'search'; query: string }

function useDebounced(value: string, ms: number): string {
  const [debounced, setDebounced] = useState(value)
  useEffect(() => {
    const id = window.setTimeout(() => setDebounced(value), ms)
    return () => window.clearTimeout(id)
  }, [value, ms])
  return debounced
}

function includesQuery(haystack: string, query: string): boolean {
  const needle = query.trim().toLowerCase()
  return needle.length > 0 && haystack.toLowerCase().includes(needle)
}

function listingMatches(listing: ListingSummary, query: string): boolean {
  return (
    includesQuery(listing.name, query) ||
    includesQuery(listing.tagline, query) ||
    includesQuery(categoryLabel(listing.category), query) ||
    includesQuery(listing.category.replace(/_/g, ' '), query) ||
    listing.techStack.some((tech) => includesQuery(tech, query))
  )
}

function Highlight({ text, query }: { text: string; query: string }) {
  const needle = query.trim()
  const at = text.toLowerCase().indexOf(needle.toLowerCase())
  if (needle === '' || at < 0) return text
  return (
    <>
      {text.slice(0, at)}
      <mark className="bg-transparent font-semibold text-ink">{text.slice(at, at + needle.length)}</mark>
      {text.slice(at + needle.length)}
    </>
  )
}

function kicker(suggestion: Suggestion): string {
  switch (suggestion.kind) {
    case 'listing':
      return 'Site'
    case 'category':
      return 'Niche'
    case 'stack':
      return 'Stack'
    case 'search':
      return 'Search'
    default: {
      const exhaustive: never = suggestion
      return exhaustive
    }
  }
}

/** Marketplace search. Lives in the hero and suggests matching sites, niches and stacks. */
export function HeroSearch() {
  const [params] = useSearchParams()
  const q = readFilters(params).q
  // Remount when the URL query changes so the field follows it without an effect.
  return <HeroSearchField key={q} initialQuery={q} />
}

function HeroSearchField({ initialQuery }: { initialQuery: string }) {
  const navigate = useNavigate()
  const [params] = useSearchParams()
  const listId = useId()

  const formRef = useRef<HTMLFormElement>(null)
  const [value, setValue] = useState(initialQuery)
  const [open, setOpen] = useState(false)
  const [active, setActive] = useState(-1)
  const debounced = useDebounced(value, DEBOUNCE_MS)
  const suggestionsQuery = useListingSuggestions(debounced)
  const facets = useListingFacets()

  useEffect(() => {
    if (!open) return
    function onPointerDown(event: PointerEvent) {
      if (!formRef.current?.contains(event.target as Node)) setOpen(false)
    }
    document.addEventListener('pointerdown', onPointerDown)
    return () => document.removeEventListener('pointerdown', onPointerDown)
  }, [open])

  const query = value.trim()
  const listings = (suggestionsQuery.data?.listings ?? []).filter((listing) => listingMatches(listing, query)).slice(0, 5)
  const niches = categories
    .filter((category) => includesQuery(categoryLabel(category), query) || includesQuery(category.replace(/_/g, ' '), query))
    .slice(0, 3)
  const stacks = (facets.data?.techStacks ?? [])
    .map((stack) => stack.name)
    .filter((name) => includesQuery(name, query))
    .slice(0, 3)

  const suggestions: Suggestion[] = query
    ? [
        ...listings.map((listing) => ({ key: `listing:${listing.id}`, kind: 'listing' as const, listing })),
        ...niches.map((category) => ({ key: `category:${category}`, kind: 'category' as const, category, label: categoryLabel(category) })),
        ...stacks.map((name) => ({ key: `stack:${name}`, kind: 'stack' as const, name })),
        { key: 'search', kind: 'search' as const, query },
      ]
    : []

  const show = open && query.length > 0
  const optionId = (index: number) => `${listId}-opt-${index}`

  function go(next: MarketplaceFilters) {
    const search = writeFilters(next).toString()
    void navigate({ pathname: '/', search: search ? `?${search}` : '', hash: 'listings' })
  }

  function choose(suggestion: Suggestion) {
    setOpen(false)
    switch (suggestion.kind) {
      case 'listing':
        void navigate(suggestion.listing.path)
        return
      case 'category': {
        const next = readFilters(params)
        if (!next.categories.includes(suggestion.category)) next.categories = [...next.categories, suggestion.category]
        next.q = ''
        setValue('')
        go(next)
        return
      }
      case 'stack': {
        const next = readFilters(params)
        if (!next.techStack.includes(suggestion.name)) next.techStack = [...next.techStack, suggestion.name]
        next.q = ''
        setValue('')
        go(next)
        return
      }
      case 'search': {
        const next = readFilters(params)
        next.q = suggestion.query
        setValue(suggestion.query)
        go(next)
        return
      }
      default: {
        const exhaustive: never = suggestion
        return exhaustive
      }
    }
  }

  function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const next = readFilters(params)
    next.q = query
    setOpen(false)
    go(next)
  }

  function onKeyDown(e: KeyboardEvent<HTMLInputElement>) {
    if (e.key === 'Escape') {
      setOpen(false)
      return
    }
    if (!show || suggestions.length === 0) return
    if (e.key === 'ArrowDown') {
      e.preventDefault()
      setActive((index) => (index + 1) % suggestions.length)
      return
    }
    if (e.key === 'ArrowUp') {
      e.preventDefault()
      setActive((index) => (index <= 0 ? suggestions.length - 1 : index - 1))
      return
    }
    if (e.key === 'Enter' && active >= 0) {
      e.preventDefault()
      const suggestion = suggestions[active]
      if (suggestion) choose(suggestion)
    }
  }

  const status = !show
    ? ''
    : suggestionsQuery.isPending
      ? 'Searching'
      : `${suggestions.length - 1} ${suggestions.length - 1 === 1 ? 'suggestion' : 'suggestions'}`

  return (
    <form ref={formRef} role="search" onSubmit={onSubmit} className="relative mt-8 max-w-2xl">
      <div className="flex items-center rounded-xl bg-white p-1.5 shadow-[0_16px_40px_rgba(0,0,0,0.28)] focus-within:ring-2 focus-within:ring-brand-400">
        <SearchIcon className="pointer-events-none ml-3 size-4 shrink-0 text-slate-400" />
        <input
          type="search"
          role="combobox"
          aria-autocomplete="list"
          aria-expanded={show}
          aria-controls={show ? listId : undefined}
          aria-activedescendant={show && active >= 0 ? optionId(active) : undefined}
          aria-label="Search SaaS listings"
          placeholder="Search SaaS by niche, stack or keyword"
          maxLength={100}
          autoComplete="off"
          value={value}
          onChange={(e) => {
            setValue(e.target.value)
            setOpen(true)
            setActive(-1)
          }}
          onFocus={() => setOpen(true)}
          onKeyDown={onKeyDown}
          className="w-full bg-transparent py-2.5 pr-3 pl-3 text-[15px] text-ink placeholder:text-slate-400 focus:outline-none"
        />
        <button
          type="submit"
          className="press shrink-0 rounded-lg bg-ink px-4 py-2.5 text-sm font-semibold text-white hover:bg-ink-soft"
        >
          Search
        </button>
      </div>
      <p className="sr-only" aria-live="polite">
        {status}
      </p>
      {show && (
        <ul
          id={listId}
          role="listbox"
          aria-label="Search suggestions"
          className="absolute z-30 mt-2 w-full overflow-hidden rounded-xl border border-slate-200 bg-white py-1 text-ink shadow-xl"
        >
          {suggestionsQuery.isPending && suggestions.length === 1 && (
            // The live region above announces it; a listbox may only hold options.
            <li aria-hidden="true" className="px-4 py-3 text-sm text-slate-500">Searching…</li>
          )}
          {suggestions.map((suggestion, index) => {
            const title =
              suggestion.kind === 'listing'
                ? suggestion.listing.name
                : suggestion.kind === 'category'
                  ? suggestion.label
                  : suggestion.kind === 'stack'
                    ? suggestion.name
                    : `Search listings for “${suggestion.query}”`
            const detail = suggestion.kind === 'listing' ? suggestion.listing.tagline : null
            return (
              <li key={suggestion.key} role="none">
                <button
                  type="button"
                  id={optionId(index)}
                  role="option"
                  aria-selected={index === active}
                  onMouseDown={(e) => e.preventDefault()}
                  onMouseEnter={() => setActive(index)}
                  onClick={() => choose(suggestion)}
                  className={`flex w-full items-start gap-3 px-3 py-2.5 text-left ${index === active ? 'bg-slate-100' : 'hover:bg-slate-50'}`}
                >
                  <span className="mt-1 w-14 shrink-0 font-mono text-[10px] tracking-[0.14em] text-slate-400 uppercase">
                    {kicker(suggestion)}
                  </span>
                  <span className="min-w-0">
                    <span className="block truncate text-[15px]">
                      <Highlight text={title} query={suggestion.kind === 'search' ? '' : query} />
                    </span>
                    {detail && <span className="block truncate text-sm text-slate-500">{detail}</span>}
                  </span>
                </button>
              </li>
            )
          })}
        </ul>
      )}
    </form>
  )
}
