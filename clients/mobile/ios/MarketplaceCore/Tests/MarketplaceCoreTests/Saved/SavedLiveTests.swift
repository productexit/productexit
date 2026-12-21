import Foundation
import ProductExitKit
import Testing
@testable import MarketplaceCore

/// `PE_LIVE_API`, or nil when it is unset or empty.
private let liveAPI = ProcessInfo.processInfo.environment["PE_LIVE_API"].flatMap { $0.isEmpty ? nil : $0 }

/// Against a real API with the demo data, started afresh (it watches and saves):
/// `PE_LIVE_API=http://localhost:18081 swift test --filter SavedLiveTests`.
@MainActor
@Suite(.serialized, .enabled(if: liveAPI != nil, "Set PE_LIVE_API to run"), .timeLimit(.minutes(2)))
struct SavedLiveTests {
    private func signedIn(_ email: String) async throws -> SessionModel {
        let configuration = try APIConfiguration(baseURL: liveAPI ?? "", allowsLocalHTTP: true)
        let transport = URLSessionTransport()
        let auth = AuthSession(configuration: configuration, store: InMemoryRefreshTokenStore(token: nil), transport: transport)
        let session = SessionModel(session: auth, client: APIClient(configuration: configuration, session: auth, transport: transport))
        await session.signIn(email: email, password: "productexit-demo")
        try #require(session.user != nil)
        return session
    }

    @Test func watchingAListingPutsItOnTheWatchlist() async throws {
        let buyer = try await signedIn("marcus@productexit.invalid")
        let listing = "20000002-0000-4000-8000-000000000002" // Formwell, which Priya sells
        let watchlist = Watchlist(session: buyer, limits: FreeLimits(client: buyer.client))
        #expect(await watchlist.watch(listingID: listing), "\(String(describing: watchlist.problems[listing]))")
        await watchlist.load()
        let card = try #require(watchlist.state.value?.first { $0.id == listing })
        #expect(card.status == .published && card.label == nil && watchlist.isWatched(listingID: listing))
        let page = try await ListingDetailAPI(client: buyer.client).load(route: try #require(ListingRoute(listing)), currency: nil, counted: false)
        #expect(page.viewer?.watching == true)
        #expect(await watchlist.unwatch(listingID: listing))
        await watchlist.load()
        #expect(watchlist.state.value?.contains { $0.id == listing } == false)
    }

    /// The server keeps the price currency and the metric floors, so what is opened again is what was saved.
    @Test func aSavedSearchComesBackAsTheSameFilter() async throws {
        let buyer = try await signedIn("marcus@productexit.invalid")
        let searches = SavedSearches(session: buyer, limits: FreeLimits(client: buyer.client))
        await searches.load()
        for old in searches.state.value ?? [] { await searches.delete(old) }
        var filter = ListingFilter(category: "developer_tools")
        filter.text = "invoices"
        filter.minPrice = 10_000
        filter.maxPrice = 90_000
        filter.currency = "EUR"
        filter.maxChurn = 2.5
        filter.minNrr = 100
        filter.minGrowth = -5
        filter.minMargin = 20
        filter.billingModels = [.subscription]
        let form = SavedSearchForm(new: filter, searches: searches)
        #expect(await form.save(), "\(form.notice ?? "") \(form.problems)")
        await searches.load()
        let saved = try #require(searches.state.value?.first { $0.id == form.saved?.id })
        #expect(saved.filter == filter && saved.alertFrequency == .daily)

        let instant = SavedSearchForm(editing: saved, searches: searches)
        instant.frequency = .instant
        #expect(await !instant.save())
        #expect(instant.problems[.frequency] == "This needs a Pro membership. Choose daily or weekly alerts.")
        #expect(await searches.delete(saved))
    }

    @Test func invitationsLoad() async throws {
        let buyer = try await signedIn("marcus@productexit.invalid")
        let invitations = Invitations(session: buyer)
        await invitations.load()
        #expect(invitations.state.value != nil)
    }
}
