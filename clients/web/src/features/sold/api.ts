import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { z } from '../../lib/zod-config'
import { apiFetch } from '../../lib/api'
import { dealKeys } from '../deals/api'
import { dealResponseSchema, type Deal } from '../deals/schemas'
import {
  caseStudySchema,
  guideSchema,
  guideSummarySchema,
  soldCategoryStatsSchema,
  soldSaleSchema,
  type CaseStudy,
  type SaleVisibility,
} from './schemas'

export const soldKeys = {
  root: ['sold'] as const,
  sales: (category: string) => ['sold', 'sales', category] as const,
  sale: (id: string) => ['sold', 'sale', id] as const,
  aggregates: ['sold', 'aggregates'] as const,
  stories: ['sold', 'stories'] as const,
  story: (id: string) => ['sold', 'story', id] as const,
  guides: ['guides'] as const,
  guide: (slug: string) => ['guides', slug] as const,
  adminStories: ['admin', 'case-studies'] as const,
}

/** Public: recently sold businesses, newest first. */
export function useSoldSales(category = '') {
  const query = category ? `?category=${encodeURIComponent(category)}` : ''
  return useQuery({
    queryKey: soldKeys.sales(category),
    queryFn: async ({ signal }) =>
      (await apiFetch(`/api/v1/sold${query}`, z.object({ sales: z.array(soldSaleSchema) }), { signal })).sales,
  })
}

export function useSoldSale(id: string) {
  return useQuery({
    queryKey: soldKeys.sale(id),
    queryFn: async ({ signal }) =>
      (await apiFetch(`/api/v1/sold/${id}`, z.object({ sale: soldSaleSchema }), { signal })).sale,
  })
}

/** Public: each category's sample size and medians (null below the sample minimum). */
export function useSoldAggregates() {
  return useQuery({
    queryKey: soldKeys.aggregates,
    queryFn: async ({ signal }) =>
      apiFetch('/api/v1/sold/aggregates', z.object({ categories: z.array(soldCategoryStatsSchema), minSample: z.number().int() }), { signal }),
  })
}

export function useCaseStudies() {
  return useQuery({
    queryKey: soldKeys.stories,
    queryFn: async ({ signal }) =>
      (await apiFetch('/api/v1/sold/stories', z.object({ stories: z.array(caseStudySchema) }), { signal })).stories,
  })
}

export function useCaseStudy(id: string) {
  return useQuery({
    queryKey: soldKeys.story(id),
    queryFn: async ({ signal }) =>
      (await apiFetch(`/api/v1/sold/stories/${id}`, z.object({ story: caseStudySchema }), { signal })).story,
  })
}

export function useGuides() {
  return useQuery({
    queryKey: soldKeys.guides,
    queryFn: async ({ signal }) =>
      (await apiFetch('/api/v1/guides', z.object({ guides: z.array(guideSummarySchema) }), { signal })).guides,
  })
}

export function useGuide(slug: string) {
  return useQuery({
    queryKey: soldKeys.guide(slug),
    queryFn: async ({ signal }) => (await apiFetch(`/api/v1/guides/${slug}`, z.object({ guide: guideSchema }), { signal })).guide,
  })
}

/** The seller chooses how the sale appears on /sold. Returns the refreshed deal. */
export function useSetSaleVisibility(dealId: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: async (visibility: SaleVisibility): Promise<Deal> =>
      (await apiFetch(`/api/v1/deals/${dealId}/sale-visibility`, dealResponseSchema, { method: 'PUT', body: { visibility } })).deal,
    onSuccess: (deal) => {
      qc.setQueryData(dealKeys.detail(dealId), deal)
      void qc.invalidateQueries({ queryKey: soldKeys.root })
    },
  })
}

/** A party agrees to, or withdraws from, a success story about the deal. */
export function useSetCaseStudyConsent(dealId: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: async (consent: boolean): Promise<Deal> =>
      (await apiFetch(`/api/v1/deals/${dealId}/case-study-consent`, dealResponseSchema, { method: 'PUT', body: { consent } })).deal,
    onSuccess: (deal) => {
      qc.setQueryData(dealKeys.detail(dealId), deal)
      void qc.invalidateQueries({ queryKey: soldKeys.root })
    },
  })
}

// ---- staff ---------------------------------------------------------------

export function useAdminCaseStudies() {
  return useQuery({
    queryKey: soldKeys.adminStories,
    queryFn: async ({ signal }) =>
      (await apiFetch('/api/v1/admin/case-studies', z.object({ stories: z.array(caseStudySchema) }), { signal })).stories,
  })
}

export interface CaseStudyDraft {
  dealId: string
  headline: string
  summary: string
  quotes: { text: string; author: string; role: string }[]
}

export function useCreateCaseStudy() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: async (draft: CaseStudyDraft): Promise<CaseStudy> =>
      (await apiFetch('/api/v1/admin/case-studies', z.object({ story: caseStudySchema }), { method: 'POST', body: draft })).story,
    onSuccess: () => void qc.invalidateQueries({ queryKey: soldKeys.adminStories }),
  })
}

export function usePublishCaseStudy() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: async ({ id, published }: { id: string; published: boolean }): Promise<CaseStudy> =>
      (await apiFetch(`/api/v1/admin/case-studies/${id}`, z.object({ story: caseStudySchema }), { method: 'PATCH', body: { published } })).story,
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: soldKeys.adminStories })
      void qc.invalidateQueries({ queryKey: soldKeys.root })
    },
  })
}
