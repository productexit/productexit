import { keepPreviousData, useInfiniteQuery, useQuery } from '@tanstack/react-query'
import { apiFetch } from '../../lib/api'
import { useAuth } from '../auth/auth-context'
import { toApiQuery, type MarketplaceFilters } from './filters'
import { categoryResponseSchema, listingFacetsSchema, listingPageSchema, type Category } from './schemas'

export const LISTINGS_PAGE_SIZE = 24
export const LISTING_SUGGEST_LIMIT = 5

export const marketplaceKeys = {
  all: ['listings'] as const,
  // Signed-in results can differ: Pro buyers also see early-access listings.
  search: (query: string, signedIn: boolean) => ['listings', 'search', query, signedIn] as const,
  suggest: (query: string, signedIn: boolean) => ['listings', 'suggest', query, signedIn] as const,
  facets: (signedIn: boolean) => ['listings', 'facets', signedIn] as const,
}

function useSignedIn(): boolean {
  return useAuth().status === 'authenticated'
}

/** Published listings matching filters, loaded a page at a time. */
export function useListings(filters: MarketplaceFilters, { enabled = true }: { enabled?: boolean } = {}) {
  const query = toApiQuery(filters, LISTINGS_PAGE_SIZE)
  const signedIn = useSignedIn()
  return useInfiniteQuery({
    queryKey: marketplaceKeys.search(query, signedIn),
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

/** One numbered page of the listings matching filters. */
export function useListingsPage(
  filters: MarketplaceFilters,
  { page = 1, pageSize = LISTINGS_PAGE_SIZE, enabled = true }: { page?: number; pageSize?: number; enabled?: boolean } = {},
) {
  const query = `${toApiQuery(filters, pageSize)}&offset=${(page - 1) * pageSize}`
  const signedIn = useSignedIn()
  return useQuery({
    queryKey: marketplaceKeys.search(query, signedIn),
    enabled,
    queryFn: ({ signal }) => apiFetch(`/api/v1/listings?${query}`, listingPageSchema, { signal }),
    // Keep showing the previous results while another page or filter loads.
    placeholderData: keepPreviousData,
  })
}

/** A short page of listings matching a typed query, for the hero combobox. */
export function useListingSuggestions(q: string) {
  const trimmed = q.trim()
  const params = new URLSearchParams({ q: trimmed, limit: String(LISTING_SUGGEST_LIMIT), sort: 'newest' })
  const signedIn = useSignedIn()
  return useQuery({
    queryKey: marketplaceKeys.suggest(trimmed, signedIn),
    enabled: trimmed.length > 0,
    queryFn: ({ signal }) => apiFetch(`/api/v1/listings?${params}`, listingPageSchema, { signal }),
    staleTime: 30_000,
  })
}

export function useListingFacets() {
  const signedIn = useSignedIn()
  return useQuery({
    queryKey: marketplaceKeys.facets(signedIn),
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
