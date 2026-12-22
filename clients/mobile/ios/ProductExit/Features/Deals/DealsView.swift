import MarketplaceCore
import ProductExitKit
import SwiftUI

/// The Offers tab until deal rooms come to the app: every negotiation the buyer started, newest first, each opening
/// its history and answers.
struct DealsView: View {
    let client: APIClient
    let settings: NotificationSettings
    @Environment(AppNavigation.self) private var navigator
    @State private var path = NavigationPath()

    var body: some View {
        NavigationStack(path: $path) {
            SignedInContent(title: "Offers", prompt: "Sign in to see the offers you've made.", systemImage: "tag") { _ in
                OffersList(client: client, settings: settings)
            }
            .tabHeader()
        }
        // A link to the buyer's offers (`/deals`, `/me/offers`): the list itself.
        .onChange(of: navigator.request, initial: true) {
            if navigator.take(.deals) == .offers { path = NavigationPath() }
        }
    }
}

private struct OfferThreadRoute: Hashable { let id: String }

private struct OffersList: View {
    let settings: NotificationSettings
    @State private var offers: MyOffers
    @State private var api: OffersAPI
    @State private var detailAPI: ListingDetailAPI
    @Environment(\.scenePhase) private var scenePhase

    init(client: APIClient, settings: NotificationSettings) {
        self.settings = settings
        let api = OffersAPI(client: client)
        _api = State(initialValue: api)
        _offers = State(initialValue: MyOffers(api: api))
        _detailAPI = State(initialValue: ListingDetailAPI(client: client))
    }

    var body: some View {
        VStack(spacing: 0) {
            if let error = offers.reloadError, offers.state.value != nil {
                ProblemText("This may be out of date. \(error)").padding(.horizontal, 20).padding(.vertical, 8)
            }
            LoadableView(list: offers.state, empty: MyOffers.empty, retry: offers.load) { threads in
                List(threads) { thread in
                    NavigationLink(value: OfferThreadRoute(id: thread.threadId)) { OfferRow(summary: OfferThreadSummary(thread)) }
                }
                .listStyle(.plain)
            }
            .refreshable { await offers.load() }
        }
        .background(Color.pePage.ignoresSafeArea())
        .navigationTitle("Offers")
        .task { await offers.load() } // each time it appears: an answer may have come
        .onChange(of: scenePhase) { if scenePhase == .active { Task { await offers.load() } } }
        .navigationDestination(for: OfferThreadRoute.self) { OfferThreadView(threadID: $0.id, offers: offers, api: api) }
        .navigationDestination(for: ListingRoute.self) { ListingPage(route: $0, api: detailAPI, settings: settings) }
    }
}

private struct OfferRow: View {
    let summary: OfferThreadSummary

    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            AdaptiveRow {
                Text(summary.title).font(.pe(17, .semibold)).foregroundStyle(Color.peInk)
                Spacer(minLength: 8)
                Text(summary.amount).font(.peMono(16)).foregroundStyle(Color.peInk)
            }
            Text(summary.status).font(.peSmall).foregroundStyle(Color.peTextSecondary)
        }
        .padding(.vertical, 8)
        .frame(minHeight: 44)
        .accessibilityElement(children: .combine)
    }
}
