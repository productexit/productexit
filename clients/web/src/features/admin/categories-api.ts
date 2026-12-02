import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { z } from '../../lib/zod-config'
import { apiFetch } from '../../lib/api'
import { categoryPageSchema, categoryResponseSchema, type Category } from '../marketplace/schemas'

/** Mirrors the server: the intro is trimmed and must be 1 to 1200 characters. */
export const categoryIntroMax = 1200

export function validateIntro(value: string): string | null {
  const length = value.trim().length
  if (length < 1) return 'Intro is required.'
  if (length > categoryIntroMax) return `Intro must be at most ${categoryIntroMax} characters.`
  return null
}

/** Every category with its current intro; the public list is the same data the admin edits. */
export function useAdminCategories() {
  return useQuery({
    queryKey: ['categories'] as const,
    queryFn: ({ signal }) =>
      apiFetch('/api/v1/categories', z.object({ categories: z.array(categoryPageSchema) }), { signal }).then((b) => b.categories),
  })
}

export function useUpdateCategoryIntro() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: async ({ category, intro }: { category: Category; intro: string }) =>
      (await apiFetch(`/api/v1/admin/categories/${category}`, categoryResponseSchema, { method: 'PUT', body: { intro: intro.trim() } })).category,
    onSuccess: () => qc.invalidateQueries({ queryKey: ['categories'] }),
  })
}
