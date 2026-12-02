import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { z } from '../../lib/zod-config'
import { apiFetch } from '../../lib/api'

const time = z.iso.datetime({ offset: true })

export const billingKindSchema = z.enum(['one_time', 'subscription'])
export type BillingKind = z.infer<typeof billingKindSchema>
export const subjectTypeSchema = z.enum(['listing', 'user'])
export type SubjectType = z.infer<typeof subjectTypeSchema>

export const billingProductSchema = z.object({
  key: z.string(),
  name: z.string(),
  description: z.string(),
  kind: billingKindSchema,
  amountCents: z.number().int(),
  currency: z.string(),
  interval: z.enum(['', 'month', 'year']),
  active: z.boolean(),
  synced: z.boolean(),
  metadata: z.record(z.string(), z.unknown()),
})
export type BillingProduct = z.infer<typeof billingProductSchema>

const productListSchema = z.object({ products: z.array(billingProductSchema) })

export const entitlementSchema = z.object({
  id: z.uuid(),
  userId: z.uuid(),
  productKey: z.string(),
  productName: z.string(),
  subjectType: subjectTypeSchema,
  subjectId: z.uuid(),
  startsAt: time,
  endsAt: time.nullable(),
  source: z.enum(['checkout', 'subscription', 'admin', 'referral']),
  revokedAt: time.nullable(),
  active: z.boolean(),
  graceUntil: time.nullable(),
})
export type Entitlement = z.infer<typeof entitlementSchema>

export const purchaseStatusSchema = z.enum(['pending', 'paid', 'refunded', 'expired'])
export type PurchaseStatus = z.infer<typeof purchaseStatusSchema>

const purchaseSchema = z.object({
  id: z.uuid(),
  productKey: z.string(),
  productName: z.string(),
  subjectType: subjectTypeSchema,
  subjectId: z.uuid(),
  status: purchaseStatusSchema,
  amountCents: z.number().int(),
  currency: z.string(),
  createdAt: time,
  paidAt: time.nullable(),
})
export type Purchase = z.infer<typeof purchaseSchema>

const myBillingSchema = z.object({
  purchases: z.array(purchaseSchema),
  entitlements: z.array(entitlementSchema),
  canManage: z.boolean(),
})

const checkoutSchema = z.object({ url: z.string(), sessionId: z.string() })
const checkoutStatusSchema = z.object({ status: purchaseStatusSchema, productKey: z.string() })

export const myBillingKey = ['billing', 'me'] as const

export function useBillingCatalog() {
  return useQuery({
    queryKey: ['billing', 'catalog'],
    queryFn: ({ signal }) => apiFetch('/api/v1/billing/products', productListSchema, { signal }).then((r) => r.products),
  })
}

export function useMyBilling({ enabled = true }: { enabled?: boolean } = {}) {
  return useQuery({
    enabled,
    queryKey: myBillingKey,
    queryFn: ({ signal }) => apiFetch('/api/v1/me/billing', myBillingSchema, { signal }),
  })
}

/** The right the buyer membership grants; catalog plans name it in metadata.grants. */
export const BUYER_PRO = 'buyer_pro'

export function isProPlan(p: Pick<BillingProduct, 'key' | 'metadata'>): boolean {
  return p.key === BUYER_PRO || p.metadata.grants === BUYER_PRO
}

export type CheckoutInput = { productKey: string; productId?: string; returnPath?: string }

/**
 * Starts Stripe Checkout and sends the browser there. Nothing is granted by
 * coming back: the return page waits for the server to confirm the payment.
 */
export function useCheckout() {
  return useMutation({
    mutationFn: (input: CheckoutInput) =>
      apiFetch('/api/v1/billing/checkout', checkoutSchema, {
        method: 'POST',
        body: { productKey: input.productKey, context: { productId: input.productId, returnPath: input.returnPath } },
      }),
    onSuccess: (res) => {
      window.location.assign(res.url)
    },
  })
}

/** Polls until the purchase settles. Stops on paid, refunded or expired. */
export function useCheckoutStatus(sessionId: string | null) {
  return useQuery({
    queryKey: ['billing', 'checkout', sessionId],
    enabled: sessionId !== null,
    queryFn: ({ signal }) =>
      apiFetch(`/api/v1/billing/checkout/${encodeURIComponent(sessionId ?? '')}`, checkoutStatusSchema, { signal }),
    refetchInterval: (query) => (query.state.data?.status === 'pending' || !query.state.data ? 2000 : false),
  })
}

export function useOpenBillingPortal() {
  return useMutation({
    mutationFn: () => apiFetch('/api/v1/me/billing/portal', z.object({ url: z.string() }), { method: 'POST' }),
    onSuccess: (res) => {
      window.location.assign(res.url)
    },
  })
}

// --- Admin ---

const adminCatalogKey = ['admin', 'billing', 'products'] as const

export function useAdminCatalog() {
  return useQuery({
    queryKey: adminCatalogKey,
    queryFn: ({ signal }) => apiFetch('/api/v1/admin/billing/products', productListSchema, { signal }).then((r) => r.products),
  })
}

export type ProductDraft = Omit<BillingProduct, 'key' | 'synced'>

export function useSaveBillingProduct() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ key, draft }: { key: string; draft: ProductDraft }) =>
      apiFetch(`/api/v1/admin/billing/products/${encodeURIComponent(key)}`, billingProductSchema, { method: 'PUT', body: draft }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: adminCatalogKey }),
  })
}

export function useAdminEntitlements(userId: string | null) {
  return useQuery({
    queryKey: ['admin', 'billing', 'entitlements', userId],
    enabled: userId !== null,
    queryFn: ({ signal }) =>
      apiFetch(`/api/v1/admin/billing/entitlements?userId=${encodeURIComponent(userId ?? '')}`, z.object({ entitlements: z.array(entitlementSchema) }), { signal })
        .then((r) => r.entitlements),
  })
}

export type GrantInput = { userId: string; productKey: string; subjectType: SubjectType; subjectId?: string; endsAt?: string | null }

export function useGrantEntitlement() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (input: GrantInput) => apiFetch('/api/v1/admin/billing/entitlements', entitlementSchema, { method: 'POST', body: input }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['admin', 'billing', 'entitlements'] }),
  })
}

export function useRevokeEntitlement() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => apiFetch(`/api/v1/admin/billing/entitlements/${id}/revoke`, entitlementSchema, { method: 'POST' }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['admin', 'billing', 'entitlements'] }),
  })
}

export function intervalLabel(p: Pick<BillingProduct, 'kind' | 'interval'>): string {
  switch (p.kind) {
    case 'one_time':
      return 'one-time'
    case 'subscription':
      return p.interval === 'year' ? 'per year' : 'per month'
    default: {
      const exhaustive: never = p.kind
      return exhaustive
    }
  }
}
