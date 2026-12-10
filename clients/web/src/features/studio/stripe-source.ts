import type { Source, StudioProduct } from './schemas'

/** The seller's live Stripe link, if any: a disconnected row is history, not a connection. */
export function activeStripe(product: StudioProduct): Source | undefined {
  return product.sources.find((s) => s.kind === 'stripe' && s.disconnectedAt === null)
}

/** The seller's live link of one kind (Paddle, Lemon Squeezy, Dodo Payments...), if any. */
export function activeSource(product: StudioProduct, kind: Source['kind']): Source | undefined {
  return product.sources.find((s) => s.kind === kind && s.disconnectedAt === null)
}
