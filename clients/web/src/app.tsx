import { Navigate, Route, Routes, useLocation, useSearchParams } from 'react-router'
import { Layout } from './components/layout'
import { StudioLayout } from './components/studio-layout'
import { RequireAdmin } from './features/auth/require-admin'
import { RequireStaff } from './features/auth/require-staff'
import { useAuth } from './features/auth/auth-context'
import { RequireAuth } from './features/auth/require-auth'
import { GitHubCallbackPage } from './pages/github-callback-page'
import { SoldPage } from './pages/sold-page'
import { SoldSalePage } from './pages/sold-sale-page'
import { CaseStudyPage } from './pages/case-study-page'
import { GuidesPage } from './pages/guides-page'
import { GuidePage } from './pages/guide-page'
import { AdminCaseStudiesPage } from './pages/admin-case-studies-page'
import { AdminLayout } from './components/admin-layout'
import { AdminBillingPage } from './pages/admin/billing-page'
import { AdminBillingReportPage } from './pages/admin/billing-report-page'
import { AdminEmailsPage } from './pages/admin/emails-page'
import { AdminProofOfFundsPage } from './pages/admin/proof-of-funds-page'
import { AdminIntegrationsPage } from './pages/admin/integrations-page'
import { AdminDisputePage } from './pages/admin/dispute-page'
import { AdminDisputesPage } from './pages/admin/disputes-page'
import { AdminLegalPage } from './pages/admin/legal-page'
import { AdminListingPage } from './pages/admin/listing-page'
import { AdminReportsPage } from './pages/admin/reports-page'
import { AdminReviewReportsPage } from './pages/admin/review-reports-page'
import { AdminListingsPage } from './pages/admin/listings-page'
import { AdminUserPage } from './pages/admin/user-page'
import { AdminValuationLeadsPage } from './pages/admin/valuation-leads-page'
import { AdminUsersPage } from './pages/admin/users-page'
import { CategoryPage } from './pages/category-page'
import { DealPage } from './pages/deal-page'
import { DealsPage } from './pages/deals-page'
import { ListingPage } from './pages/listing-page'
import { ForgotPasswordPage } from './pages/forgot-password-page'
import { LegalPage } from './pages/legal-page'
import { LoginPage } from './pages/login-page'
import { ResetPasswordPage } from './pages/reset-password-page'
import { AccountBillingPage } from './pages/account-billing-page'
import { BillingReturnPage } from './pages/billing-return-page'
import { SavedSearchesPage } from './pages/saved-searches-page'
import { ValuationPage } from './pages/valuation-page'
import { PricingPage } from './pages/pricing-page'
import { VerifyEmailPage } from './pages/verify-email-page'
import { WatchlistPage } from './pages/watchlist-page'
import { MarketplacePage } from './pages/marketplace-page'
import { MessagesPage } from './pages/messages-page'
import { NotFoundPage } from './pages/not-found-page'
import { BuyerProfilePage } from './pages/buyer-profile-page'
import { SecurityPage } from './pages/security-page'
import { AccountDataPage } from './pages/account-data-page'
import { AccountReferralsPage } from './pages/account-referrals-page'
import { AdminReferralsPage } from './pages/admin-referrals-page'
import { AdminLeadsPage } from './pages/admin-leads-page'
import { AdminManagedPage } from './pages/admin-managed-page'
import { AdminReviewsPage } from './pages/admin-reviews-page'
import { ValuationReportPage } from './pages/valuation-report-page'
import { ProfilePage } from './pages/profile-page'
import { PublicProfilePage } from './pages/public-profile-page'
import { SignupPage } from './pages/signup-page'
import { StudioDealsPage } from './pages/studio-deals-page'
import { StudioNdasPage } from './pages/studio-ndas-page'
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

/** Admins land on People; support staff, who can't open it, on the listings queue. */
function AdminIndex() {
  const auth = useAuth()
  const admin = auth.status === 'authenticated' && auth.user.platformRole === 'admin'
  return <Navigate to={admin ? 'users' : 'listings'} replace />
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
        <Route path="valuation" element={<ValuationPage />} />
        <Route path="pricing" element={<PricingPage />} />
        <Route path="forgot-password" element={<ForgotPasswordPage />} />
        <Route path="reset-password" element={<ResetPasswordPage />} />
        <Route path="verify-email" element={<VerifyEmailPage />} />
        <Route path="profile" element={<RequireAuth><ProfilePage /></RequireAuth>} />
        <Route path="admin" element={<RequireAuth><RequireStaff><AdminLayout /></RequireStaff></RequireAuth>}>
          <Route index element={<AdminIndex />} />
          <Route path="listings" element={<AdminListingsPage />} />
          <Route path="listings/:listingId" element={<AdminListingPage />} />
          <Route path="disputes" element={<AdminDisputesPage />} />
          <Route path="disputes/:disputeId" element={<AdminDisputePage />} />
          <Route path="reports" element={<AdminReportsPage />} />
          <Route path="review-reports" element={<AdminReviewReportsPage />} />
          <Route path="legal" element={<RequireAdmin><AdminLegalPage /></RequireAdmin>} />
          <Route path="users" element={<RequireAdmin><AdminUsersPage /></RequireAdmin>} />
          <Route path="users/:userId" element={<RequireAdmin><AdminUserPage /></RequireAdmin>} />
          <Route path="integrations" element={<RequireAdmin><AdminIntegrationsPage /></RequireAdmin>} />
          <Route path="billing/catalog" element={<RequireAdmin><AdminBillingPage /></RequireAdmin>} />
          <Route path="billing" element={<RequireAdmin><AdminBillingReportPage /></RequireAdmin>} />
          <Route path="emails" element={<RequireAdmin><AdminEmailsPage /></RequireAdmin>} />
          <Route path="valuation-leads" element={<RequireAdmin><AdminValuationLeadsPage /></RequireAdmin>} />
          <Route path="referrals" element={<RequireAdmin><AdminReferralsPage /></RequireAdmin>} />
          <Route path="leads" element={<RequireAdmin><AdminLeadsPage /></RequireAdmin>} />
          <Route path="managed/:listingId" element={<AdminManagedPage />} />
          <Route path="reviews" element={<AdminReviewsPage />} />
          <Route path="proof-of-funds" element={<RequireAdmin><AdminProofOfFundsPage /></RequireAdmin>} />
          <Route path="case-studies" element={<RequireAdmin><AdminCaseStudiesPage /></RequireAdmin>} />
        </Route>
        <Route path="c/:category" element={<CategoryPage />} />
        <Route path="sold" element={<SoldPage />} />
        <Route path="sold/stories/:storyId" element={<CaseStudyPage />} />
        <Route path="sold/:saleId" element={<SoldSalePage />} />
        <Route path="guides" element={<GuidesPage />} />
        <Route path="guides/:slug" element={<GuidePage />} />
        <Route path="legal/:kind" element={<LegalPage />} />
        <Route path="legal/:kind/v/:version" element={<LegalPage />} />
        <Route path="terms" element={<Redirect to="/legal/terms" />} />
        <Route path="privacy" element={<Redirect to="/legal/privacy" />} />
        <Route path="u/:userId" element={<PublicProfilePage />} />
        <Route path="dashboard" element={<Navigate to="/studio" replace />} />
        <Route path="watchlist" element={<RequireAuth><WatchlistPage /></RequireAuth>} />
        <Route path="account/saved-searches" element={<RequireAuth><SavedSearchesPage /></RequireAuth>} />
        <Route path="account/billing" element={<RequireAuth><AccountBillingPage /></RequireAuth>} />
        <Route path="account/security" element={<RequireAuth><SecurityPage /></RequireAuth>} />
        <Route path="account/data" element={<RequireAuth><AccountDataPage /></RequireAuth>} />
        <Route path="account/referrals" element={<RequireAuth><AccountReferralsPage /></RequireAuth>} />
        <Route path="billing/return" element={<RequireAuth><BillingReturnPage /></RequireAuth>} />
        <Route path="account/buyer-profile" element={<RequireAuth><BuyerProfilePage /></RequireAuth>} />
        <Route path="messages" element={<RequireAuth><MessagesPage /></RequireAuth>} />
        <Route path="messages/:conversationId" element={<RequireAuth><MessagesPage /></RequireAuth>} />
        <Route path="github/callback" element={<RequireAuth><GitHubCallbackPage /></RequireAuth>} />
        <Route path="deals" element={<RequireAuth><DealsPage /></RequireAuth>} />
        <Route path="deals/:dealId" element={<RequireAuth><DealPage /></RequireAuth>} />
        <Route path="*" element={<NotFoundPage />} />
      </Route>
      <Route element={<RequireAuth><StudioLayout /></RequireAuth>}>
        <Route path="studio" element={<StudioIndex />} />
        <Route path="studio/listings" element={<Redirect to="/studio" />} />
        <Route path="studio/listings/new" element={<StudioNewListingPage />} />
        <Route path="studio/listings/:productId" element={<StudioListingPage />} />
        <Route path="studio/listings/:productId/valuation-report" element={<ValuationReportPage />} />
        <Route path="studio/messages" element={<MessagesPage base="/studio/messages" />} />
        <Route path="studio/messages/:conversationId" element={<MessagesPage base="/studio/messages" />} />
        <Route path="studio/offers" element={<StudioOffersPage />} />
        <Route path="studio/ndas" element={<StudioNdasPage />} />
        <Route path="studio/deals" element={<StudioDealsPage />} />
        <Route path="studio/settings" element={<StudioSettingsPage />} />
      </Route>
    </Routes>
  )
}
