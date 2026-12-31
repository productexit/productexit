import { lazy, type ComponentType } from 'react'
import { Navigate, Route, Routes, useLocation, useParams, useSearchParams } from 'react-router'
import { AdminLayout } from './components/admin-layout'
import { Layout } from './components/layout'
import { RouteErrorOutlet, RoutedErrorBoundary } from './components/route-error-boundary'
import { StudioLayout } from './components/studio-layout'
import { RequireAdmin } from './features/auth/require-admin'
import { RequireAuth } from './features/auth/require-auth'
import { RequireStaff } from './features/auth/require-staff'
import { CaseStudyPage } from './pages/case-study-page'
import { CategoryPage } from './pages/category-page'
import { ForgotPasswordPage } from './pages/forgot-password-page'
import { GitHubCallbackPage } from './pages/github-callback-page'
import { GuidePage } from './pages/guide-page'
import { GuidesPage } from './pages/guides-page'
import { AboutPage } from './pages/about-page'
import { HelpPage } from './pages/help-page'
import { LegalPage } from './pages/legal-page'
import { ListingPage } from './pages/listing-page'
import { LoginPage } from './pages/login-page'
import { HomePage } from './pages/home-page'
import { BrowsePage } from './pages/browse-page'
import { MessagesPage } from './pages/messages-page'
import { NewsletterConfirmPage } from './pages/newsletter-confirm-page'
import { NewsletterPage } from './pages/newsletter-page'
import { NotFoundPage } from './pages/not-found-page'
import { PricingPage } from './pages/pricing-page'
import { ProfilePage } from './pages/profile-page'
import { PublicProfilePage } from './pages/public-profile-page'
import { ResetPasswordPage } from './pages/reset-password-page'
import { SalePage } from './pages/sale-page'
import { SignupPage } from './pages/signup-page'
import { SoldPage } from './pages/sold-page'
import { SoldSalePage } from './pages/sold-sale-page'
import { VerifyEmailPage } from './pages/verify-email-page'
import { WatchlistPage } from './pages/watchlist-page'

/** Named page export, in its own chunk the first time its route renders. */
function lazyPage<T extends ComponentType>(load: () => Promise<T>) {
  return lazy(() => load().then((component) => ({ default: component })))
}

const AdminHomePage = lazyPage(() => import('./pages/admin/home-page').then((m) => m.AdminHomePage))
const AdminListingsPage = lazyPage(() => import('./pages/admin/listings-page').then((m) => m.AdminListingsPage))
const AdminListingPage = lazyPage(() => import('./pages/admin/listing-page').then((m) => m.AdminListingPage))
const AdminDisputesPage = lazyPage(() => import('./pages/admin/disputes-page').then((m) => m.AdminDisputesPage))
const AdminDisputePage = lazyPage(() => import('./pages/admin/dispute-page').then((m) => m.AdminDisputePage))
const AdminReportsPage = lazyPage(() => import('./pages/admin/reports-page').then((m) => m.AdminReportsPage))
const AdminReviewReportsPage = lazyPage(() => import('./pages/admin/review-reports-page').then((m) => m.AdminReviewReportsPage))
const AdminChannelReviewsPage = lazyPage(() => import('./pages/admin/channel-reviews-page').then((m) => m.AdminChannelReviewsPage))
const AdminBoostsPage = lazyPage(() => import('./pages/admin/boosts-page').then((m) => m.AdminBoostsPage))
const AdminBoostPage = lazyPage(() => import('./pages/admin/boost-page').then((m) => m.AdminBoostPage))
const AdminSocialPage = lazyPage(() => import('./pages/admin/social-page').then((m) => m.AdminSocialPage))
const AdminLegalPage = lazyPage(() => import('./pages/admin/legal-page').then((m) => m.AdminLegalPage))
const AdminUsersPage = lazyPage(() => import('./pages/admin/users-page').then((m) => m.AdminUsersPage))
const AdminAuditPage = lazyPage(() => import('./pages/admin/audit-page').then((m) => m.AdminAuditPage))
const AdminUserPage = lazyPage(() => import('./pages/admin/user-page').then((m) => m.AdminUserPage))
const AdminIntegrationsPage = lazyPage(() => import('./pages/admin/integrations-page').then((m) => m.AdminIntegrationsPage))
const AdminApiKeysPage = lazyPage(() => import('./pages/admin/api-keys-page').then((m) => m.AdminApiKeysPage))
const AdminBillingPage = lazyPage(() => import('./pages/admin/billing-page').then((m) => m.AdminBillingPage))
const AdminKpisPage = lazyPage(() => import('./pages/admin/kpis-page').then((m) => m.AdminKpisPage))
const AdminSettingsPage = lazyPage(() => import('./pages/admin/settings-page').then((m) => m.AdminSettingsPage))
const AdminBillingReportPage = lazyPage(() => import('./pages/admin/billing-report-page').then((m) => m.AdminBillingReportPage))
const AdminEmailsPage = lazyPage(() => import('./pages/admin/emails-page').then((m) => m.AdminEmailsPage))
const AdminValuationLeadsPage = lazyPage(() => import('./pages/admin/valuation-leads-page').then((m) => m.AdminValuationLeadsPage))
const AdminReferralsPage = lazyPage(() => import('./pages/admin-referrals-page').then((m) => m.AdminReferralsPage))
const AdminNewsletterPage = lazyPage(() => import('./pages/admin/newsletter-page').then((m) => m.AdminNewsletterPage))
const AdminWaitlistPage = lazyPage(() => import('./pages/admin/waitlist-page').then((m) => m.AdminWaitlistPage))
const AdminLeadsPage = lazyPage(() => import('./pages/admin-leads-page').then((m) => m.AdminLeadsPage))
const AdminManagedPage = lazyPage(() => import('./pages/admin-managed-page').then((m) => m.AdminManagedPage))
const AdminReviewsPage = lazyPage(() => import('./pages/admin-reviews-page').then((m) => m.AdminReviewsPage))
const AdminProofOfFundsPage = lazyPage(() => import('./pages/admin/proof-of-funds-page').then((m) => m.AdminProofOfFundsPage))
const AdminCaseStudiesPage = lazyPage(() => import('./pages/admin-case-studies-page').then((m) => m.AdminCaseStudiesPage))
const AdminCategoriesPage = lazyPage(() => import('./pages/admin/categories-page').then((m) => m.AdminCategoriesPage))

const InvitationsPage = lazyPage(() => import('./pages/invitations-page').then((m) => m.InvitationsPage))
const SavedSearchesPage = lazyPage(() => import('./pages/saved-searches-page').then((m) => m.SavedSearchesPage))
const AccountBillingPage = lazyPage(() => import('./pages/account-billing-page').then((m) => m.AccountBillingPage))
const SecurityPage = lazyPage(() => import('./pages/security-page').then((m) => m.SecurityPage))
const AccountDataPage = lazyPage(() => import('./pages/account-data-page').then((m) => m.AccountDataPage))
const AccountReferralsPage = lazyPage(() => import('./pages/account-referrals-page').then((m) => m.AccountReferralsPage))
const AccountTeamPage = lazyPage(() => import('./pages/account-team-page').then((m) => m.AccountTeamPage))
const TeamJoinPage = lazyPage(() => import('./pages/team-join-page').then((m) => m.TeamJoinPage))
const BillingReturnPage = lazyPage(() => import('./pages/billing-return-page').then((m) => m.BillingReturnPage))
const BuyerProfilePage = lazyPage(() => import('./pages/buyer-profile-page').then((m) => m.BuyerProfilePage))

const DealsPage = lazyPage(() => import('./pages/deals-page').then((m) => m.DealsPage))
const DealPage = lazyPage(() => import('./pages/deal-page').then((m) => m.DealPage))

const ValuationPage = lazyPage(() => import('./pages/valuation-page').then((m) => m.ValuationPage))
const ValuationReportPage = lazyPage(() => import('./pages/valuation-report-page').then((m) => m.ValuationReportPage))

const StudioPage = lazyPage(() => import('./pages/studio-page').then((m) => m.StudioPage))
const StudioNewListingPage = lazyPage(() => import('./pages/studio-new-listing-page').then((m) => m.StudioNewListingPage))
const StudioListingPage = lazyPage(() => import('./pages/studio-listing-page').then((m) => m.StudioListingPage))
const StudioOffersPage = lazyPage(() => import('./pages/studio-offers-page').then((m) => m.StudioOffersPage))
const StudioNdasPage = lazyPage(() => import('./pages/studio-ndas-page').then((m) => m.StudioNdasPage))
const StudioDealsPage = lazyPage(() => import('./pages/studio-deals-page').then((m) => m.StudioDealsPage))
const StudioArchivePage = lazyPage(() => import('./pages/studio-archive-page').then((m) => m.StudioArchivePage))
const StudioArchiveProductPage = lazyPage(() => import('./pages/studio-archive-page').then((m) => m.StudioArchiveProductPage))
const StudioSettingsPage = lazyPage(() => import('./pages/studio-settings-page').then((m) => m.StudioSettingsPage))

/** Send an old address somewhere new, keeping its query (filters, ?product=). */
function Redirect({ to }: { to: string }) {
  const { search } = useLocation()
  return <Navigate to={{ pathname: to, search }} replace />
}

/** Where "your copy is ready" emails used to link. */
function ExportLink() {
  const { exportId = '' } = useParams()
  return <Navigate to={{ pathname: '/account/data', search: `?export=${encodeURIComponent(exportId)}` }} replace />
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
    <RoutedErrorBoundary>
      <Routes>
        <Route element={<Layout />}>
          <Route element={<RouteErrorOutlet />}>
            <Route index element={<HomePage />} />
            <Route path="listings" element={<BrowsePage />} />
            <Route path="listings/:listingId" element={<ListingPage />} />
            <Route path="software-businesses-for-sale" element={<SalePage />} />
            <Route path="software-businesses-for-sale/:list" element={<SalePage />} />
            <Route path="login" element={<LoginPage />} />
            <Route path="signup" element={<SignupPage />} />
            <Route path="valuation" element={<ValuationPage />} />
            <Route path="newsletter" element={<NewsletterPage />} />
            <Route path="newsletter/confirm" element={<NewsletterConfirmPage />} />
            <Route path="pricing" element={<PricingPage />} />
            <Route path="forgot-password" element={<ForgotPasswordPage />} />
            <Route path="reset-password" element={<ResetPasswordPage />} />
            <Route path="verify-email" element={<VerifyEmailPage />} />
            <Route path="profile" element={<RequireAuth><ProfilePage /></RequireAuth>} />
            <Route path="c/:category" element={<CategoryPage />} />
            <Route path="sold" element={<SoldPage />} />
            <Route path="sold/stories/:storyId" element={<CaseStudyPage />} />
            <Route path="sold/:saleId" element={<SoldSalePage />} />
            <Route path="guides" element={<GuidesPage />} />
            <Route path="guides/:slug" element={<GuidePage />} />
            <Route path="help" element={<HelpPage />} />
            <Route path="about" element={<AboutPage />} />
            <Route path="legal/:kind" element={<LegalPage />} />
            <Route path="legal/:kind/v/:version" element={<LegalPage />} />
            <Route path="terms" element={<Redirect to="/legal/terms" />} />
            <Route path="privacy" element={<Redirect to="/legal/privacy" />} />
            <Route path="u/:userId" element={<PublicProfilePage />} />
            <Route path="dashboard" element={<Navigate to="/studio" replace />} />
            <Route path="watchlist" element={<RequireAuth><WatchlistPage /></RequireAuth>} />
            <Route path="account/invitations" element={<RequireAuth><InvitationsPage /></RequireAuth>} />
            <Route path="account/saved-searches" element={<RequireAuth><SavedSearchesPage /></RequireAuth>} />
            <Route path="account/billing" element={<RequireAuth><AccountBillingPage /></RequireAuth>} />
            <Route path="account/security" element={<RequireAuth><SecurityPage /></RequireAuth>} />
            <Route path="account/data" element={<RequireAuth><AccountDataPage /></RequireAuth>} />
            <Route path="account/export/:exportId" element={<ExportLink />} />
            <Route path="account/referrals" element={<RequireAuth><AccountReferralsPage /></RequireAuth>} />
            <Route path="account/team" element={<RequireAuth><AccountTeamPage /></RequireAuth>} />
            <Route path="team/join" element={<TeamJoinPage />} />
            <Route path="billing/return" element={<RequireAuth><BillingReturnPage /></RequireAuth>} />
            <Route path="account/buyer-profile" element={<RequireAuth><BuyerProfilePage /></RequireAuth>} />
            <Route path="messages" element={<RequireAuth><MessagesPage /></RequireAuth>} />
            <Route path="messages/:conversationId" element={<RequireAuth><MessagesPage /></RequireAuth>} />
            <Route path="github/callback" element={<RequireAuth><GitHubCallbackPage /></RequireAuth>} />
            <Route path="deals" element={<RequireAuth><DealsPage /></RequireAuth>} />
            <Route path="deals/:dealId" element={<RequireAuth><DealPage /></RequireAuth>} />
            <Route path="*" element={<NotFoundPage />} />
          </Route>
          <Route path="admin" element={<RequireAuth><RequireStaff><AdminLayout /></RequireStaff></RequireAuth>}>
            <Route element={<RouteErrorOutlet />}>
              <Route index element={<AdminHomePage />} />
              <Route path="listings" element={<AdminListingsPage />} />
              <Route path="listings/:listingId" element={<AdminListingPage />} />
              <Route path="disputes" element={<AdminDisputesPage />} />
              <Route path="disputes/:disputeId" element={<AdminDisputePage />} />
              <Route path="reports" element={<AdminReportsPage />} />
              <Route path="review-reports" element={<AdminReviewReportsPage />} />
              <Route path="social" element={<AdminSocialPage />} />
              <Route path="boosts" element={<AdminBoostsPage />} />
              <Route path="boosts/:boostId" element={<AdminBoostPage />} />
              <Route path="legal" element={<RequireAdmin><AdminLegalPage /></RequireAdmin>} />
              <Route path="users" element={<RequireAdmin><AdminUsersPage /></RequireAdmin>} />
              <Route path="audit" element={<RequireAdmin><AdminAuditPage /></RequireAdmin>} />
              <Route path="users/:userId" element={<RequireAdmin><AdminUserPage /></RequireAdmin>} />
              <Route path="integrations" element={<RequireAdmin><AdminIntegrationsPage /></RequireAdmin>} />
              <Route path="api-keys" element={<RequireAdmin><AdminApiKeysPage /></RequireAdmin>} />
              <Route path="billing/catalog" element={<RequireAdmin><AdminBillingPage /></RequireAdmin>} />
              <Route path="kpis" element={<RequireAdmin><AdminKpisPage /></RequireAdmin>} />
              <Route path="settings" element={<RequireAdmin><AdminSettingsPage /></RequireAdmin>} />
              <Route path="billing" element={<RequireAdmin><AdminBillingReportPage /></RequireAdmin>} />
              <Route path="emails/:key?" element={<RequireAdmin><AdminEmailsPage /></RequireAdmin>} />
              <Route path="newsletter" element={<RequireAdmin><AdminNewsletterPage /></RequireAdmin>} />
              <Route path="waitlist" element={<RequireAdmin><AdminWaitlistPage /></RequireAdmin>} />
              <Route path="valuation-leads" element={<RequireAdmin><AdminValuationLeadsPage /></RequireAdmin>} />
              <Route path="referrals" element={<RequireAdmin><AdminReferralsPage /></RequireAdmin>} />
              <Route path="leads" element={<RequireAdmin><AdminLeadsPage /></RequireAdmin>} />
              <Route path="managed/:listingId" element={<AdminManagedPage />} />
              <Route path="reviews" element={<AdminReviewsPage />} />
              <Route path="proof-of-funds" element={<RequireAdmin><AdminProofOfFundsPage /></RequireAdmin>} />
              <Route path="channel-reviews" element={<RequireAdmin><AdminChannelReviewsPage /></RequireAdmin>} />
              <Route path="case-studies" element={<RequireAdmin><AdminCaseStudiesPage /></RequireAdmin>} />
              <Route path="categories" element={<RequireAdmin><AdminCategoriesPage /></RequireAdmin>} />
            </Route>
          </Route>
        </Route>
        <Route element={<RequireAuth><StudioLayout /></RequireAuth>}>
          <Route element={<RouteErrorOutlet />}>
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
            <Route path="studio/archive" element={<StudioArchivePage />} />
            <Route path="studio/archive/:productId" element={<StudioArchiveProductPage />} />
            <Route path="studio/settings" element={<StudioSettingsPage />} />
          </Route>
        </Route>
      </Routes>
    </RoutedErrorBoundary>
  )
}
