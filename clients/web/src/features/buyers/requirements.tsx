import { Link } from 'react-router'
import { ApiError } from '../../lib/api'
import { useAuth } from '../auth/auth-context'
import { useBuyerProfile } from './api'
import { tierLabel } from './labels'
import type { ListingBuyerRequirements } from './schemas'

/** Shown on a listing before a buyer offers or bids. */
export function BuyerRequirementsNotice({ requirements }: { requirements: ListingBuyerRequirements }) {
  if (!requirements.requireIdentity && !requirements.requireProofOfFunds) return null
  const tier = tierLabel(requirements.proofTier)
  return (
    <div className="mt-5 rounded-xl border border-slate-200 bg-white p-4 text-[15px] text-slate-700">
      <p className="font-semibold text-ink">This seller requires buyers to have</p>
      <ul className="mt-2 space-y-1">
        {requirements.requireIdentity && (
          <li>
            <Link to="/profile#profile-identity" className="font-semibold text-brand-700 hover:text-brand-800">Verified identity</Link>
          </li>
        )}
        {requirements.requireProofOfFunds && (
          <li>
            <Link to="/account/buyer-profile#proof-of-funds" className="font-semibold text-brand-700 hover:text-brand-800">
              Proof of funds{tier ? ` (${tier} or above)` : ''}
            </Link>
          </li>
        )}
      </ul>
    </div>
  )
}

/** Asks a buyer to finish their profile before the first offer or bid. */
export function FirstOfferNudge() {
  const auth = useAuth()
  const profile = useBuyerProfile(auth.status === 'authenticated')
  const data = profile.data
  if (!data || data.offerCount > 0 || data.completeness >= 100) return null
  return (
    <p className="rounded-lg bg-orange-50 p-3 text-sm text-orange-900">
      Your buyer profile is {data.completeness}% complete.{' '}
      <Link to="/account/buyer-profile" className="font-semibold underline">Finish it</Link>
      {' '}so sellers know who you are before your first offer.
    </p>
  )
}

/** Turns BUYER_REQUIREMENTS_NOT_MET and IDENTITY_REQUIRED into links to fix them. */
export function RequirementFailure({ error }: { error: unknown }) {
  if (error instanceof ApiError && error.code === 'IDENTITY_REQUIRED') {
    return (
      <div role="alert" className="rounded-lg bg-red-50 p-3 text-sm text-red-800">
        <p>{error.message}</p>
        <p className="mt-2">
          <Link to="/profile#profile-identity" className="font-semibold underline">Verify your identity</Link>
          {' '}and then try again.
        </p>
      </div>
    )
  }
  if (!(error instanceof ApiError) || error.code !== 'BUYER_REQUIREMENTS_NOT_MET') {
    if (error instanceof Error && error.message) {
      return <p role="alert" className="rounded-lg bg-red-50 p-3 text-sm text-red-700">{error.message}</p>
    }
    return null
  }
  const missing = error.missing ?? []
  return (
    <div role="alert" className="rounded-lg bg-red-50 p-3 text-sm text-red-800">
      <p>{error.message}</p>
      <ul className="mt-2 space-y-1">
        {missing.includes('identity') && (
          <li><Link to="/profile#profile-identity" className="font-semibold underline">Verify your identity</Link></li>
        )}
        {missing.includes('proof_of_funds') && (
          <li><Link to="/account/buyer-profile#proof-of-funds" className="font-semibold underline">Add proof of funds</Link></li>
        )}
      </ul>
    </div>
  )
}
