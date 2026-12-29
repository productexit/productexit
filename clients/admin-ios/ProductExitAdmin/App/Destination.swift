import AdminCore
import ProductExitKit
import SwiftUI

extension View {
    /// Lets a tab's stack open every screen in the app.
    func adminDestinations(_ env: AdminEnvironment) -> some View {
        navigationDestination(for: AdminRoute.self) { Destination(route: $0, env: env) }
    }
}

private struct Destination: View {
    let route: AdminRoute
    let env: AdminEnvironment

    var body: some View {
        switch route {
        case .section(let section): SectionScreen(section: section, env: env)
        case .waiting(let section, let id): SectionScreen(section: section, env: env, focusID: id)
        case .accountsMatching(let text): UsersView(env: env, text: text)
        case .listingsMatching(let text): ListingsView(env: env, text: text)
        case .listings(let filter): ListingsView(env: env, filter: filter)
        case .listing(let id): ListingDetailView(env: env, id: id)
        case .dispute(let id): DisputeDetailView(env: env, id: id)
        case .messageReport(let id): MessageReportView(env: env, id: id)
        case .reviewReport(let id): ReviewReportView(env: env, id: id)
        case .user(let id): UserDetailView(env: env, id: id)
        case .managedListing(let id): ManagedListingView(env: env, id: id)
        case .entitlements(let userID, let name): EntitlementsView(env: env, userID: userID, name: name)
        case .boosts(let tab): BoostsView(env: env, tab: tab)
        case .boost(let id): BoostDetailView(env: env, id: id)
        case .audit(let filter): AuditView(env: env, filter: filter)
        }
    }
}

private struct SectionScreen: View {
    let section: AdminSection
    let env: AdminEnvironment
    var focusID: String?

    var body: some View {
        switch section {
        case .listings: ListingsView(env: env)
        case .accounts: UsersView(env: env)
        case .disputes: DisputesView(env: env)
        case .messageReports: MessageReportsView(env: env)
        case .reviewReports: ReviewReportsView(env: env)
        case .proofOfFunds: ProofOfFundsView(env: env, focusID: focusID)
        case .channelReviews: ChannelReviewsView(env: env, focusID: focusID)
        case .managedSales: ManagedSalesView(env: env, focusID: focusID)
        case .dueDiligence: DueDiligenceView(env: env, focusID: focusID)
        case .valuationLeads: ValuationLeadsView(env: env)
        case .newsletter: NewsletterView(env: env)
        case .waitlist: WaitlistView(env: env)
        case .referrals: ReferralsView(env: env, focusID: focusID)
        case .kpis: KPIsView(env: env)
        case .revenue: RevenueView(env: env, focusID: focusID)
        case .catalog: CatalogView(env: env)
        case .boosts: BoostsView(env: env)
        case .social: SocialPostsView(env: env)
        case .categories: CategoriesView(env: env)
        case .successStories: SuccessStoriesView(env: env)
        case .emails: EmailsView(env: env)
        case .legal: LegalView(env: env)
        case .settings: SettingsView(env: env)
        case .integrations: IntegrationsView(env: env)
        case .apiKeys: APIKeysView(env: env)
        case .audit: AuditView(env: env)
        }
    }
}
