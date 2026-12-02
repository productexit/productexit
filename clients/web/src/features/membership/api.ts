import { useMutation, useQueryClient } from '@tanstack/react-query'
import { z } from '../../lib/zod-config'
import { apiFetch, apiFetchBlob } from '../../lib/api'

const shareLinkSchema = z.object({ link: z.object({ path: z.string(), token: z.string() }) })

/** Ends the early-access window of a live listing. */
export function useShowToEveryone(productId: string) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: () => apiFetch(`/api/v1/studio/products/${productId}/listing/show-to-everyone`, z.undefined(), { method: 'POST' }),
    onSuccess: () => queryClient.invalidateQueries(),
  })
}

/** The link a seller can send while the listing is in early access. */
export function useCopyShareLink(productId: string) {
  return useMutation({
    mutationFn: async () => {
      const { link } = await apiFetch(`/api/v1/studio/products/${productId}/listing/share-link`, shareLinkSchema)
      const url = `${window.location.origin}${link.path}`
      // Without clipboard access the link is still shown to copy by hand.
      await navigator.clipboard?.writeText(url).catch(() => {})
      return url
    },
  })
}

export function useExportMetrics(listingId: string) {
  return useMutation({
    mutationFn: async () => {
      const blob = await apiFetchBlob(`/api/v1/listings/${listingId}/metrics.csv`)
      const url = URL.createObjectURL(blob)
      const a = document.createElement('a')
      a.href = url
      a.download = `metrics-${listingId.slice(0, 8)}.csv`
      a.click()
      URL.revokeObjectURL(url)
    },
  })
}
