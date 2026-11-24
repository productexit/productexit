import type { ListingPlan } from './schemas'

function planLabel(plan: ListingPlan): string | null {
  switch (plan) {
    case 'basic':
      return null
    case 'plus':
      return 'Plus'
    case 'premium':
      return 'Premium'
    default: {
      const exhaustive: never = plan
      return exhaustive
    }
  }
}

/** The seller's paid plan. Nothing for a basic listing. */
export function PlanBadge({ plan }: { plan: ListingPlan }) {
  const label = planLabel(plan)
  if (!label) return null
  return (
    <span title="The seller paid for this listing plan" className="rounded-full bg-violet-50 px-2.5 py-0.5 font-sans text-xs font-semibold text-violet-800">
      {label}
    </span>
  )
}

/** Required wherever a placement was paid for, so buyers know. */
export function FeaturedLabel() {
  return (
    <span title="Paid placement" className="rounded bg-amber-100 px-1.5 py-0.5 font-sans text-[11px] font-semibold text-amber-900">
      Featured
    </span>
  )
}
