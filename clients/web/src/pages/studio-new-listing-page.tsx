import { Link, useNavigate } from 'react-router'
import { NewListingForm } from '../features/studio/new-listing-form'

/** Start a listing, then open it. */
export function StudioNewListingPage() {
  const navigate = useNavigate()
  return (
    <div>
      <Link to="/studio" className="text-[15px] font-semibold text-slate-600 hover:text-ink">All listings</Link>
      <div className="mt-6">
        <NewListingForm onCreated={(id) => navigate(`/studio/listings/${id}`)} onCancel={() => navigate('/studio')} />
      </div>
    </div>
  )
}
