import { useMutation, useQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'
import { z } from '../../lib/zod-config'
import { apiFetch } from '../../lib/api'
import type { ProductService } from '../listing/schemas'
import type { LabeledLink } from '../links/schemas'
import type { AssetType, BillingModel, Category, ListingType } from '../marketplace/schemas'
import type { NDAMode, NDASection } from '../nda/schemas'
import {
  acceptOfferResponseSchema,
  autofillResponseSchema,
  listingsResponseSchema,
  productResponseSchema,
  productsResponseSchema,
  receivedOffersResponseSchema,
  type ChannelDetails,
  type DomainMethod,
  type NoDomainKind,
  type ProductStage,
  type ProductStats,
  type StudioProduct,
} from './schemas'
import { promotionKey } from '../promotions/api'
import type { ListingPlan } from '../promotions/schemas'
import type { SigningBody } from '../deals/signing'

export const studioKeys = {
  products: ['studio', 'products'] as const,
  product: (id: string) => ['studio', 'product', id] as const,
  archive: ['studio', 'archive'] as const,
  archiveProduct: (id: string) => ['studio', 'archive', id] as const,
  listings: ['studio', 'listings'] as const,
  offers: ['studio', 'offers'] as const,
}

/** Refresh the seller-wide Studio lists after something changed a product or listing. */
function invalidateStudioLists(qc: QueryClient) {
  for (const queryKey of [studioKeys.products, studioKeys.listings, studioKeys.offers]) {
    void qc.invalidateQueries({ queryKey })
  }
}

export function useStudioProducts() {
  return useQuery({
    queryKey: studioKeys.products,
    queryFn: async ({ signal }) => (await apiFetch('/api/v1/studio/products', productsResponseSchema, { signal })).products,
  })
}

/** Products a completed sale transferred to the buyer. Read-only. */
export function useStudioArchive() {
  return useQuery({
    queryKey: studioKeys.archive,
    queryFn: async ({ signal }) => (await apiFetch('/api/v1/studio/archive', productsResponseSchema, { signal })).products,
  })
}

export function useStudioArchiveProduct(id: string | null) {
  return useQuery({
    queryKey: studioKeys.archiveProduct(id ?? ''),
    queryFn: async ({ signal }) =>
      (await apiFetch(`/api/v1/studio/archive/${id}`, productResponseSchema, { signal })).product,
    enabled: id !== null,
  })
}

/** Every listing on the seller's products, live ones first. */
export function useStudioListings() {
  return useQuery({
    queryKey: studioKeys.listings,
    queryFn: async ({ signal }) => (await apiFetch('/api/v1/studio/listings', listingsResponseSchema, { signal })).listings,
  })
}

/** Offers on the seller's listings, open ones first. */
export function useReceivedOffers() {
  return useQuery({
    queryKey: studioKeys.offers,
    queryFn: async ({ signal }) => (await apiFetch('/api/v1/studio/offers', receivedOffersResponseSchema, { signal })).offers,
  })
}

export function useStudioProduct(id: string | null) {
  return useQuery({
    queryKey: studioKeys.product(id ?? ''),
    queryFn: async ({ signal }) =>
      (await apiFetch(`/api/v1/studio/products/${id}`, productResponseSchema, { signal })).product,
    enabled: id !== null,
  })
}

/** Every Studio mutation returns the refreshed product; store it and refresh the pipeline. */
function useProductMutation<TInput>(productId: string, request: (input: TInput) => Promise<{ product: StudioProduct }>) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: async (input: TInput) => (await request(input)).product,
    onSuccess: (product) => {
      qc.setQueryData(studioKeys.product(productId), product)
      invalidateStudioLists(qc)
      void qc.invalidateQueries({ queryKey: promotionKey(productId) })
    },
  })
}

export type ProductPatch = Partial<Record<'name' | 'tagline' | 'description' | 'runbook' | 'websiteUrl', string>> & {
  stage?: ProductStage
  assetType?: AssetType
  category?: Category
  billingModel?: BillingModel
  techStack?: string[]
}

export function useUpdateProduct(productId: string) {
  return useProductMutation(productId, (patch: ProductPatch) =>
    apiFetch(`/api/v1/studio/products/${productId}`, productResponseSchema, { method: 'PATCH', body: patch }),
  )
}

/** Save a YouTube channel's details. The server sets the stage from the revenue. */
export function useSaveChannel(productId: string) {
  return useProductMutation(productId, (channel: ChannelDetails) =>
    apiFetch(`/api/v1/studio/products/${productId}/channel`, productResponseSchema, { method: 'PUT', body: channel }),
  )
}

/** Send revenue exports to staff. They back the saved monthly revenue. */
export function useSubmitChannelReview(productId: string) {
  return useProductMutation(productId, ({ files, periodFrom, periodTo }: { files: File[]; periodFrom: string; periodTo: string }) => {
    const form = new FormData()
    for (const file of files) form.append('files', file)
    form.append('periodFrom', periodFrom)
    form.append('periodTo', periodTo)
    return apiFetch(`/api/v1/studio/products/${productId}/channel/revenue-review`, productResponseSchema, { method: 'POST', form })
  })
}

export function useWithdrawChannelReview(productId: string) {
  return useProductMutation(productId, () =>
    apiFetch(`/api/v1/studio/products/${productId}/channel/revenue-review`, productResponseSchema, { method: 'DELETE' }),
  )
}

/** What the seller can type into the stats boxes. Null clears a box. */
export type StatsInput = Omit<ProductStats, 'revenueFromConnector' | 'startedOn' | 'discrepancy'> & { startedOn: string }

export function useUpdateStats(productId: string) {
  return useProductMutation(productId, (stats: StatsInput) =>
    apiFetch(`/api/v1/studio/products/${productId}/stats`, productResponseSchema, { method: 'PUT', body: stats }),
  )
}

export function useUploadLogo(productId: string) {
  return useProductMutation(productId, (file: File) => {
    const form = new FormData()
    form.append('logo', file)
    return apiFetch(`/api/v1/studio/products/${productId}/logo`, productResponseSchema, { method: 'POST', form })
  })
}

export function useRemoveLogo(productId: string) {
  return useProductMutation(productId, () =>
    apiFetch(`/api/v1/studio/products/${productId}/logo`, productResponseSchema, { method: 'DELETE' }),
  )
}

export function useAddImage(productId: string) {
  return useProductMutation(productId, (file: File) => {
    const form = new FormData()
    form.append('image', file)
    return apiFetch(`/api/v1/studio/products/${productId}/images`, productResponseSchema, { method: 'POST', form })
  })
}

export function useDeleteImage(productId: string) {
  return useProductMutation(productId, (imageId: string) =>
    apiFetch(`/api/v1/studio/products/${productId}/images/${imageId}`, productResponseSchema, { method: 'DELETE' }),
  )
}

export function useReorderImages(productId: string) {
  return useProductMutation(productId, (ids: string[]) =>
    apiFetch(`/api/v1/studio/products/${productId}/images/order`, productResponseSchema, { method: 'PUT', body: { ids } }),
  )
}

/** An empty url removes the featured video. */
export function useSetVideo(productId: string) {
  return useProductMutation(productId, (url: string) =>
    apiFetch(`/api/v1/studio/products/${productId}/video`, productResponseSchema, { method: 'PUT', body: { url } }),
  )
}

/** Turn the NDA on or off and choose what it hides. */
export function useSetNda(productId: string) {
  return useProductMutation(productId, (body: { mode: NDAMode; hidden: NDASection[] }) =>
    apiFetch(`/api/v1/studio/products/${productId}/nda`, productResponseSchema, { method: 'PUT', body }),
  )
}

/**
 * Upload the seller's own NDA (a PDF). The server checks it for unfilled blanks;
 * confirmBlanks says the seller has seen them and wants it used as it is.
 */
export function useUploadNdaDocument(productId: string) {
  return useProductMutation(productId, ({ file, confirmBlanks = false }: { file: File; confirmBlanks?: boolean }) => {
    const form = new FormData()
    form.append('file', file)
    if (confirmBlanks) form.append('confirmBlanks', 'true')
    return apiFetch(`/api/v1/studio/products/${productId}/nda/document`, productResponseSchema, { method: 'POST', form })
  })
}

/** The seller confirms buyers should sign their NDA with the blanks the check found. */
export function useConfirmNdaBlanks(productId: string) {
  return useProductMutation(productId, () =>
    apiFetch(`/api/v1/studio/products/${productId}/nda/document/confirm-blanks`, productResponseSchema, { method: 'POST' }),
  )
}

/** Replaces both lists; blank socials and rows are dropped by the server. */
export function useSetLinks(productId: string) {
  return useProductMutation(productId, (body: { socials: Record<string, string>; links: LabeledLink[] }) =>
    apiFetch(`/api/v1/studio/products/${productId}/links`, productResponseSchema, { method: 'PUT', body }),
  )
}

export function useReplaceServices(productId: string) {
  return useProductMutation(productId, (body: { services: ProductService[]; none?: boolean }) =>
    apiFetch(`/api/v1/studio/products/${productId}/services`, productResponseSchema, {
      method: 'PUT',
      body,
    }),
  )
}

export type ListingPatch = {
  listingType?: ListingType
  /** Listing currency; only while the listing is a draft. */
  currency?: string
  reservePriceCents?: number
  auctionDays?: number
  askingPriceCents?: number
  saleReason?: string
  inclusions?: string[]
  supportDays?: number
  nonCompeteMonths?: number
  signedName?: string
  /** Sent with signedName: saving handover terms signs that contract. */
  electronicRecordsConsent?: boolean
  consentVersion?: string
  requireVerifiedIdentity?: boolean
  requireProofOfFunds?: boolean
  useLoi?: boolean
  /** Keep the listing off Product Exit's social pages; editable on a draft and while live. */
  socialAutopostOptOut?: boolean
}

export function useUpdateListing(productId: string) {
  return useProductMutation(productId, (patch: ListingPatch) =>
    apiFetch(`/api/v1/studio/products/${productId}/listing`, productResponseSchema, { method: 'PUT', body: patch }),
  )
}

export function useConfirmPrice(productId: string) {
  return useProductMutation(productId, () =>
    apiFetch(`/api/v1/studio/products/${productId}/listing/confirm-price`, productResponseSchema, { method: 'POST' }),
  )
}

export function useLowerPrice(productId: string) {
  return useProductMutation(productId, (body: { askingPriceCents: number; currency: string }) =>
    apiFetch(`/api/v1/studio/products/${productId}/listing/lower-price`, productResponseSchema, { method: 'POST', body }),
  )
}

export function usePublish(productId: string) {
  return useProductMutation(productId, (plan: ListingPlan | undefined) =>
    apiFetch(`/api/v1/studio/products/${productId}/listing/publish`, productResponseSchema, {
      method: 'POST',
      body: plan ? { plan } : undefined,
    }),
  )
}

/** Issue the TXT record and meta tag (either will do) that prove the seller controls domain. */
export function useStartDomainCheck(productId: string) {
  return useProductMutation(productId, (domain: string) =>
    apiFetch(`/api/v1/studio/products/${productId}/domain`, productResponseSchema, { method: 'POST', body: { domain } }),
  )
}

/** Mark the product as having no verifiable domain (kind), or clear the mark with null. */
export function useSetNoDomain(productId: string) {
  return useProductMutation(productId, (kind: NoDomainKind | null) =>
    apiFetch(`/api/v1/studio/products/${productId}/no-domain`, productResponseSchema, { method: 'PUT', body: { kind } }),
  )
}

/** Look for the TXT record or meta tag and mark the domain verified when it matches. */
export function useCheckDomain(productId: string) {
  return useProductMutation(productId, (method: DomainMethod) =>
    apiFetch(`/api/v1/studio/products/${productId}/domain/check`, productResponseSchema, { method: 'POST', body: { method } }),
  )
}

export type NewProductInput = {
  name: string
  tagline: string
  description: string
  category: Category
  billingModel: BillingModel
  stage: ProductStage
  assetType: AssetType
  techStack: string[]
  websiteUrl: string
}

/** Read a product's website for a new listing. Saves nothing. */
export function useAutofill() {
  return useMutation({
    mutationFn: async (url: string) =>
      (await apiFetch('/api/v1/studio/products/autofill', autofillResponseSchema, { method: 'POST', body: { url } })).draft,
  })
}

export function useCreateProduct() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: async (input: NewProductInput) =>
      (await apiFetch('/api/v1/studio/products', productResponseSchema, { method: 'POST', body: input })).product,
    onSuccess: (product) => {
      qc.setQueryData(studioKeys.product(product.id), product)
      invalidateStudioLists(qc)
    },
  })
}

/** Permanently delete a product and its listings. The server refuses (409) once any offer or bid exists. */
export function useDeleteProduct(productId: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: () => apiFetch(`/api/v1/studio/products/${productId}`, z.undefined(), { method: 'DELETE' }),
    onSuccess: () => {
      qc.removeQueries({ queryKey: studioKeys.product(productId) })
      invalidateStudioLists(qc)
    },
  })
}

/** Accept or decline an offer. Refreshes the offer's product (when known) and every Studio list. */
export function useOfferDecision(productId?: string) {
  const qc = useQueryClient()
  const refresh = () => {
    if (productId) void qc.invalidateQueries({ queryKey: studioKeys.product(productId) })
    invalidateStudioLists(qc)
    void qc.invalidateQueries({ queryKey: ['deals'] })
  }
  const accept = useMutation({
    // signing is empty when the offer opens a letter of intent.
    mutationFn: async (input: { offerId: string; signing: Partial<SigningBody> }) =>
      (await apiFetch(`/api/v1/offers/${input.offerId}/accept`, acceptOfferResponseSchema, {
        method: 'POST',
        body: input.signing,
      })).dealId,
    onSuccess: refresh,
  })
  const decline = useMutation({
    mutationFn: (offerId: string) => apiFetch(`/api/v1/offers/${offerId}/decline`, z.undefined(), { method: 'POST' }),
    onSuccess: refresh,
  })
  return { accept, decline }
}

/** Take a listing out of the review queue, back to a draft whose price and terms can change. */
export function useWithdrawFromReview(productId: string) {
  return useProductMutation(productId, () =>
    apiFetch(`/api/v1/studio/products/${productId}/listing/withdraw-review`, productResponseSchema, { method: 'POST' }),
  )
}

/** Take a live listing off the market, back to a draft. Its open offers are declined. */
export function useWithdrawListing(productId: string) {
  return useProductMutation(productId, () =>
    apiFetch(`/api/v1/studio/products/${productId}/listing/withdraw`, productResponseSchema, { method: 'POST' }),
  )
}

/** Ended auctions: sell to the highest bidder, or relist with the same settings. */
export function useEndedAuctionActions(productId: string) {
  const qc = useQueryClient()
  const acceptHighBid = useMutation({
    // Empty when the sale opens a letter of intent: nothing is signed yet.
    mutationFn: async (signing: Partial<SigningBody>) =>
      (await apiFetch(`/api/v1/studio/products/${productId}/listing/accept-high-bid`, acceptOfferResponseSchema, {
        method: 'POST',
        body: signing,
      })).dealId,
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: studioKeys.product(productId) })
      invalidateStudioLists(qc)
      void qc.invalidateQueries({ queryKey: ['deals'] })
    },
  })
  const relist = useProductMutation(productId, () =>
    apiFetch(`/api/v1/studio/products/${productId}/listing/relist`, productResponseSchema, { method: 'POST' }),
  )
  return { acceptHighBid, relist }
}

/** Where Stripe's read-only consent page for this product lives. Only when Connect OAuth is set up (`stripeConnect` in the settings). */
export function useConnectStripe(productId: string) {
  return useMutation({
    mutationFn: async () =>
      (await apiFetch(`/api/v1/studio/products/${productId}/sources/stripe/connect`, z.object({ url: z.string() }), { method: 'POST' })).url,
    // Stripe's page is on another origin, so this is a full navigation.
    onSuccess: (url) => window.location.assign(url),
  })
}

/** Revoke Stripe's access and stop syncing. Past months stay, marked as no longer verified. */
export function useDisconnectStripe(productId: string) {
  return useProductMutation(productId, () =>
    apiFetch(`/api/v1/studio/products/${productId}/sources/stripe`, productResponseSchema, { method: 'DELETE' }),
  )
}

export type ApiKeySourceKind = 'stripe' | 'paddle' | 'lemon_squeezy' | 'dodo_payments'

/**
 * Link Stripe, Paddle, Lemon Squeezy or Dodo Payments with a read-only API key. The key goes to the
 * server once, is checked against the provider and stored encrypted; it is never
 * sent back, so there is nothing to cache or show afterwards.
 */
export function useConnectApiKeySource(productId: string, kind: ApiKeySourceKind) {
  return useProductMutation(productId, (apiKey: string) =>
    apiFetch(`/api/v1/studio/products/${productId}/sources/${kind}/api-key`, productResponseSchema, { method: 'POST', body: { apiKey } }),
  )
}

/** Wipe the stored key and stop syncing. Past months stay, marked as no longer verified. */
export function useDisconnectApiKeySource(productId: string, kind: ApiKeySourceKind) {
  return useProductMutation(productId, () =>
    apiFetch(`/api/v1/studio/products/${productId}/sources/${kind}`, productResponseSchema, { method: 'DELETE' }),
  )
}

/**
 * Link Plausible for verified traffic: a read-only Stats API key and the site's
 * domain, which must be on the product's verified domain. The key is never sent back.
 */
export function useConnectPlausible(productId: string) {
  return useProductMutation(productId, (input: { apiKey: string; siteId: string }) =>
    apiFetch(`/api/v1/studio/products/${productId}/sources/plausible/api-key`, productResponseSchema, { method: 'POST', body: input }),
  )
}

/** Wipe the stored Plausible key. Past months stay, marked as no longer verified. */
export function useDisconnectPlausible(productId: string) {
  return useProductMutation(productId, () =>
    apiFetch(`/api/v1/studio/products/${productId}/sources/plausible`, productResponseSchema, { method: 'DELETE' }),
  )
}

/** Disconnect from the sold-product archive. The product cache stays the archive copy. */
function useArchiveDisconnect(productId: string, request: () => Promise<{ product: StudioProduct }>) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: async () => (await request()).product,
    onSuccess: (product) => {
      qc.setQueryData(studioKeys.archiveProduct(productId), product)
      void qc.invalidateQueries({ queryKey: studioKeys.archive })
    },
  })
}

export function useArchiveDisconnectStripe(productId: string) {
  return useArchiveDisconnect(productId, () =>
    apiFetch(`/api/v1/studio/products/${productId}/sources/stripe`, productResponseSchema, { method: 'DELETE' }),
  )
}

export function useArchiveDisconnectPlausible(productId: string) {
  return useArchiveDisconnect(productId, () =>
    apiFetch(`/api/v1/studio/products/${productId}/sources/plausible`, productResponseSchema, { method: 'DELETE' }),
  )
}

export function useArchiveDisconnectApiKey(productId: string, kind: ApiKeySourceKind) {
  return useArchiveDisconnect(productId, () =>
    apiFetch(`/api/v1/studio/products/${productId}/sources/${kind}`, productResponseSchema, { method: 'DELETE' }),
  )
}
