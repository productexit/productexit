import { keepPreviousData, useInfiniteQuery, useQuery } from '@tanstack/react-query'
import { apiFetch } from '../../lib/api'
import { toApiQuery, type MarketplaceFilters } from './filters'
import { categoryResponseSchema, listingFacetsSchema, listingPageSchema, type Category } from './schemas'

export const LISTINGS_PAGE_SIZE = 24
export const LISTING_SUGGEST_LIMIT = 5

export const marketplaceKeys = {
  all: ['listings'] as const,
  search: (query: string) => ['listings', 'search', query] as const,
  suggest: (query: string) => ['listings', 'suggest', query] as const,
  facets: ['listings', 'facets'] as const,
}

/** Published listings matching filters, loaded a page at a time. */
export function useListings(filters: MarketplaceFilters, { enabled = true }: { enabled?: boolean } = {}) {
  const query = toApiQuery(filters, LISTINGS_PAGE_SIZE)
  return useInfiniteQuery({
    queryKey: marketplaceKeys.search(query),
    enabled,
    queryFn: ({ pageParam, signal }) =>
      apiFetch(`/api/v1/listings?${query}&offset=${pageParam}`, listingPageSchema, { signal }),
    initialPageParam: 0,
    getNextPageParam: (last) => {
      const next = last.offset + last.listings.length
      return last.listings.length > 0 && next < last.total ? next : undefined
    },
    // Keep showing the previous results while a new filter combination loads.
    placeholderData: keepPreviousData,
  })
}

/** A short page of listings matching a typed query, for the hero combobox. */
export function useListingSuggestions(q: string) {
  const trimmed = q.trim()
  const params = new URLSearchParams({ q: trimmed, limit: String(LISTING_SUGGEST_LIMIT), sort: 'newest' })
  return useQuery({
    queryKey: marketplaceKeys.suggest(trimmed),
    enabled: trimmed.length > 0,
    queryFn: ({ signal }) => apiFetch(`/api/v1/listings?${params}`, listingPageSchema, { signal }),
    staleTime: 30_000,
  })
}

export function useListingFacets() {
  return useQuery({
    queryKey: marketplaceKeys.facets,
    queryFn: ({ signal }) => apiFetch('/api/v1/listings/facets', listingFacetsSchema, { signal }),
    staleTime: 5 * 60_000,
  })
}

/** A category landing page: its label and the intro paragraph marketing edits. */
export function useCategoryPage(category: Category) {
  return useQuery({
    queryKey: ['categories', category] as const,
    queryFn: ({ signal }) =>
      apiFetch(`/api/v1/categories/${category}`, categoryResponseSchema, { signal }).then((b) => b.category),
    staleTime: 5 * 60_000,
  })
}
