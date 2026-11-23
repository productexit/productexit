import { Navigate, Route, Routes, useLocation, useSearchParams } from 'react-router'
import { Layout } from './components/layout'
import { StudioLayout } from './components/studio-layout'
import { RequireAdmin } from './features/auth/require-admin'
import { RequireAuth } from './features/auth/require-auth'
import { AdminPage } from './pages/admin-page'
import { DealPage } from './pages/deal-page'
import { DealsPage } from './pages/deals-page'
import { ListingPage } from './pages/listing-page'
import { LoginPage } from './pages/login-page'
import { MarketplacePage } from './pages/marketplace-page'
import { MessagesPage } from './pages/messages-page'
import { NotFoundPage } from './pages/not-found-page'
import { ProfilePage } from './pages/profile-page'
import { PublicProfilePage } from './pages/public-profile-page'
import { SignupPage } from './pages/signup-page'
import { StudioDealsPage } from './pages/studio-deals-page'
import { StudioOffersPage } from './pages/studio-offers-page'
import { StudioListingPage } from './pages/studio-listing-page'
import { StudioNewListingPage } from './pages/studio-new-listing-page'
import { StudioPage } from './pages/studio-page'
import { StudioSettingsPage } from './pages/studio-settings-page'

/** Send an old address somewhere new, keeping its query (filters, ?product=). */
function Redirect({ to }: { to: string }) {
  const { search } = useLocation()
  return <Navigate to={{ pathname: to, search }} replace />
}

/** /studio?product= used to open the detail on this page. */
function StudioIndex() {
  const [params] = useSearchParams()
  const product = params.get('product')
  if (product) return <Navigate to={`/studio/listings/${product}`} replace />
  return <StudioPage />
}

export function App() {
  return (
    <Routes>
      <Route element={<Layout />}>
        <Route index element={<MarketplacePage />} />
        <Route path="listings" element={<Redirect to="/" />} />
        <Route path="listings/:listingId" element={<ListingPage />} />
        <Route path="login" element={<LoginPage />} />
        <Route path="signup" element={<SignupPage />} />
        <Route path="profile" element={<RequireAuth><ProfilePage /></RequireAuth>} />
        <Route path="admin" element={<RequireAuth><RequireAdmin><AdminPage /></RequireAdmin></RequireAuth>} />
        <Route path="u/:userId" element={<PublicProfilePage />} />
        <Route path="dashboard" element={<Navigate to="/studio" replace />} />
        <Route path="messages" element={<RequireAuth><MessagesPage /></RequireAuth>} />
        <Route path="messages/:conversationId" element={<RequireAuth><MessagesPage /></RequireAuth>} />
        <Route path="deals" element={<RequireAuth><DealsPage /></RequireAuth>} />
        <Route path="deals/:dealId" element={<RequireAuth><DealPage /></RequireAuth>} />
        <Route path="*" element={<NotFoundPage />} />
      </Route>
      <Route element={<RequireAuth><StudioLayout /></RequireAuth>}>
        <Route path="studio" element={<StudioIndex />} />
        <Route path="studio/listings" element={<Redirect to="/studio" />} />
        <Route path="studio/listings/new" element={<StudioNewListingPage />} />
        <Route path="studio/listings/:productId" element={<StudioListingPage />} />
        <Route path="studio/messages" element={<MessagesPage base="/studio/messages" />} />
        <Route path="studio/messages/:conversationId" element={<MessagesPage base="/studio/messages" />} />
        <Route path="studio/offers" element={<StudioOffersPage />} />
        <Route path="studio/deals" element={<StudioDealsPage />} />
        <Route path="studio/settings" element={<StudioSettingsPage />} />
      </Route>
    </Routes>
  )
}
