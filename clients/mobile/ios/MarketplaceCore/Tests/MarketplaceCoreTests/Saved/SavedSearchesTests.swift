import Foundation
import ProductExitKit
import Testing
@testable import MarketplaceCore

private let path = "/api/v1/me/saved-searches"

private func searchJSON(
    _ id: String, name: String = "Dev tools", query: String = "{}", frequency: String = "daily", paused: Bool = false,
    lastAlertedAt: String = "null"
) -> String {
    #"{"id":"\#(id)","name":"\#(name)","query":\#(query),"alertFrequency":"\#(frequency)","lastAlertedAt":\#(lastAlertedAt),"createdAt":"2026-12-19T11:24:48.938114-07:00","paused":\#(paused)}"#
}

private func one(_ json: String, status: Int = 200) -> HTTPResponse { .json(#"{"search":\#(json)}"#, status: status) }
private func list(_ rows: String...) -> HTTPResponse { .json(#"{"searches":[\#(rows.joined(separator: ","))]}"#) }

/// Everything Browse can narrow by.
private var everything: ListingFilter {
    var filter = ListingFilter()
    filter.text = "crm"
    filter.categories = ["developer_tools", "marketing"]
    filter.billingModels = [.subscription, .seatBased]
    filter.stage = .postRevenue
    filter.format = .auction
    filter.minPrice = 10_000
    filter.maxPrice = 250_000
    filter.currency = "EUR"
    filter.revenueVerified = true
    filter.codeScanPassed = true
    filter.maxChurn = 2.5
    filter.minNrr = 105
    filter.minGrowth = -5
    filter.minMargin = 33.25
    filter.techStack = ["Go", "React"]
    return filter
}

@Suite struct SavedSearchFilterTests {
    /// What the app saves is what it opens again, as Browse had it.
    @Test(arguments: [everything, ListingFilter(), ListingFilter(category: "marketing")])
    func aSavedSearchRoundTripsTheFilter(filter: ListingFilter) throws {
        let query = try JSONEncoder().encode(filter.savedSearchQuery)
        let json = searchJSON("s1", query: String(decoding: query, as: UTF8.self))
        let search = try APIJSON.decoder().decode(SavedSearch.self, from: Data(json.utf8))
        #expect(search.filter == filter)
    }

    /// The currency goes only with a bound, and comes back only with one.
    @Test func theCurrencyBelongsToThePriceBounds() throws {
        var filter = ListingFilter()
        filter.currency = "EUR"
        #expect(filter.savedSearchQuery.currency == nil)
        let query = SavedSearchQuery(currency: "EUR")
        #expect(ListingFilter(saved: query).currency == nil)
    }

    @Test func whatTheAppDoesNotKnowIsLeftOut() throws {
        let json = searchJSON("s1", query: #"{"stage":"pre_seed","listingType":"raffle","billingModel":["subscription","barter"],"minPriceCents":30,"maxPriceCents":12345}"#)
        let filter = try APIJSON.decoder().decode(SavedSearch.self, from: Data(json.utf8)).filter
        #expect(filter.stage == nil && filter.format == nil && filter.billingModels == [.subscription])
        #expect(filter.minPrice == nil && filter.maxPrice == 123)
    }

    @Test func itsNameSaysWhatItLooksFor() {
        let us = Locale(identifier: "en_US")
        var filter = ListingFilter(category: "developer_tools")
        filter.text = " crm "
        filter.maxPrice = 50_000
        filter.currency = "USD"
        filter.revenueVerified = true
        filter.sort = .priceAsc
        #expect(filter.searchName(locale: us) == "“crm” · Developer tools · Under $50,000 · Verified revenue")
        #expect(ListingFilter().searchName() == "All listings")
        var long = ListingFilter()
        long.text = String(repeating: "a", count: 140)
        #expect(long.searchName().unicodeScalars.count == 100)
    }

    @Test func aPausedSearchSaysWhy() throws {
        let paused = try APIJSON.decoder().decode(SavedSearch.self, from: Data(searchJSON("s1", paused: true).utf8))
        #expect(paused.pausedReason(limit: 3)
            == "Paused. The free plan sends alerts for 3 saved searches, and this one is over that, so it sends no alerts. Delete an older one to start it again.")
        #expect(paused.pausedReason(limit: nil)?.hasPrefix("Paused. This search is over the free plan's limit, so it sends no alerts.") == true)
        let running = try APIJSON.decoder().decode(SavedSearch.self, from: Data(searchJSON("s2").utf8))
        #expect(running.pausedReason(limit: 3) == nil)
        #expect(running.lastAlert() == "No alerts sent yet")
    }

    @Test func frequenciesInTheWebsitesWords() throws {
        #expect(AlertFrequency.choices.map(\.label) == ["Instantly (Pro)", "Daily digest", "Weekly digest", "No alerts"])
        let odd = try APIJSON.decoder().decode(SavedSearch.self, from: Data(searchJSON("s1", frequency: "hourly").utf8))
        #expect(odd.alertFrequency == .unknown && odd.alertFrequency.label == nil)
    }
}

@MainActor
@Suite(.timeLimit(.minutes(1)))
struct SavedSearchesTests {
    private let server = FakeServer()

    private func searches() async -> SavedSearches {
        let session = await server.signedIn()
        server["/api/v1/settings"] = limitsReply
        return SavedSearches(session: session, limits: FreeLimits(client: session.client))
    }

    @Test func savingSendsTheFilterAndOnlyDocumentedFields() async throws {
        let searches = await searches()
        server[path] = list(searchJSON("s0"))
        await searches.load()
        server.answer("POST \(path)", with: one(searchJSON("s1", name: "My search"), status: 201))
        let form = SavedSearchForm(new: everything, searches: searches)
        #expect(form.frequency == .daily && !form.hasChanges)
        form.name = "  My search "
        #expect(await form.save())
        let body = try #require(server.bodies(to: path).last)
        #expect(Set(body.keys) == ["name", "query", "alertFrequency"])
        #expect(body["name"] as? String == "My search" && body["alertFrequency"] as? String == "daily")
        let query = try #require(body["query"] as? [String: Any])
        #expect(Set(query.keys) == [
            "q", "category", "billingModel", "stage", "listingType", "techStack", "minPriceCents", "maxPriceCents", "currency",
            "revenueVerified", "codeScanPassed", "maxChurnBps", "minNrrBps", "minGrowthBps", "minMarginBps",
        ])
        #expect(query["currency"] as? String == "EUR" && query["minMarginBps"] as? Int == 3325)
        #expect(form.saved?.id == "s1" && !form.hasChanges)
        #expect(searches.state.value?.map(\.id) == ["s1", "s0"])
    }

    @Test func instantAlertsWithoutProAreRefusedOnTheirField() async {
        let searches = await searches()
        server[path] = .error(403, "MEMBERSHIP_REQUIRED", "Instant alerts are a Pro buyer benefit. Choose daily or weekly.")
        let form = SavedSearchForm(new: ListingFilter(category: "marketing"), searches: searches)
        form.frequency = .instant
        #expect(await !form.save())
        #expect(form.problems[.frequency] == "This needs a Pro membership. Choose daily or weekly alerts.")
        #expect(form.notice == nil && form.firstProblem == .frequency && form.saved == nil)
    }

    @Test func overTheFreeLimitSaysItNeedsProWithTheLimit() async {
        let searches = await searches()
        server[path] = .error(403, "MEMBERSHIP_REQUIRED", "The free plan keeps 3 saved searches. Upgrade to Pro for unlimited ones, or delete one.")
        let form = SavedSearchForm(new: ListingFilter(category: "marketing"), searches: searches)
        #expect(await !form.save())
        #expect(form.notice == "This needs a Pro membership. The free plan keeps 3 saved searches. Delete one to save another.")
        #expect(form.problems.isEmpty)
    }

    @Test func theNameIsCheckedBeforeSending() async {
        let searches = await searches()
        let form = SavedSearchForm(new: ListingFilter(), searches: searches)
        form.name = "   "
        #expect(await !form.save())
        #expect(form.problems[.name] == "Enter a name.")
        form.name = String(repeating: "é", count: 101)
        #expect(await !form.save())
        #expect(form.problems[.name] == "Use at most 100 characters.")
        #expect(server.requests(to: path).isEmpty)

        server[path] = .error(400, "VALIDATION_FAILED", "Name must be at most 100 characters.")
        form.name = "Fine"
        #expect(await !form.save())
        #expect(form.problems[.name] == "Name must be at most 100 characters.")
    }

    @Test func editingSendsOnlyWhatChanged() async throws {
        let searches = await searches()
        server[path] = list(searchJSON("s1", name: "Old", frequency: "daily", paused: true))
        await searches.load()
        let search = try #require(searches.state.value?.first)
        server["\(path)/s1"] = one(searchJSON("s1", name: "Old", frequency: "weekly", paused: true))
        let form = SavedSearchForm(editing: search, searches: searches)
        form.frequency = .weekly
        #expect(form.hasChanges)
        #expect(await form.save())
        let body = try #require(server.bodies(to: "\(path)/s1").last)
        #expect(body.count == 1 && body["alertFrequency"] as? String == "weekly")
        #expect(server.requests(to: "\(path)/s1").last?.httpMethod == "PATCH")
        #expect(searches.state.value?.first?.alertFrequency == .weekly && searches.state.value?.first?.paused == true)

        // Nothing changed: nothing is sent.
        let again = SavedSearchForm(editing: try #require(searches.state.value?.first), searches: searches)
        #expect(await again.save())
        #expect(server.requests(to: "\(path)/s1").count == 1)
    }

    @Test func deletingTakesTheRowOnlyOnceTheServerAgrees() async throws {
        let searches = await searches()
        server[path] = list(searchJSON("s1"), searchJSON("s2"))
        await searches.load()
        let first = try #require(searches.state.value?.first)
        server["\(path)/s1"] = .error(500, "INTERNAL", "Try again.")
        #expect(await !searches.delete(first))
        #expect(searches.state.value?.count == 2 && searches.problems["s1"] == "Try again.")
        server["\(path)/s1"] = HTTPResponse(status: 204)
        #expect(await searches.delete(first))
        #expect(searches.state.value?.map(\.id) == ["s2"] && searches.problems.isEmpty)
        #expect(server.requests(to: "\(path)/s1").map(\.httpMethod) == ["DELETE", "DELETE"])
    }

    @Test func theFreeLimitIsReadForThePausedReason() async {
        let searches = await searches()
        server[path] = list(searchJSON("s1", paused: true))
        await searches.load()
        #expect(searches.limits.savedSearches == 3 && searches.limits.watchlist == 25)
    }

    @Test func aFormStartedForSomeoneElseSendsNothing() async {
        let searches = await searches()
        let form = SavedSearchForm(new: ListingFilter(), searches: searches)
        await searches.session.signOut()
        #expect(await !form.save())
        #expect(form.notice == "Your sign-in changed. Close this and try again.")
        #expect(server.requests(to: path).isEmpty)
    }
}

/// When Browse and category pages offer to save a search, as the website does.
@MainActor
@Suite struct SaveSearchOfferTests {
    @Test func browseOffersItOnceSomethingNarrowsTheResultsOrNothingIsForSale() {
        var filter = ListingFilter()
        #expect(SaveSearchOffer.browse(filter, nothingListed: false) == nil)
        #expect(SaveSearchOffer.browse(filter, nothingListed: true) == "Get listing alerts")
        filter.sort = .priceAsc
        #expect(SaveSearchOffer.browse(filter, nothingListed: false) == nil) // sorting narrows nothing
        filter.stage = .preRevenue
        #expect(SaveSearchOffer.browse(filter, nothingListed: false) == "Save this search")
        #expect(SaveSearchOffer.browse(filter, nothingListed: true) == "Save this search")
    }

    /// Always on a category page, saving that category, named after it.
    @Test func aCategoryPageAlwaysOffersItsCategory() {
        #expect(SaveSearchOffer.category(slug: "developer_tools", label: "Developer tools", isEmpty: false) == "Save this search")
        #expect(SaveSearchOffer.category(slug: "developer_tools", label: "Developer tools", isEmpty: true) == "Alert me about Developer tools")
        #expect(SaveSearchOffer.category(slug: "other", label: "Other", isEmpty: true) == "Alert me about this category")
        let filter = ListingFilter(category: "developer_tools")
        #expect(filter.savedSearchQuery.category == ["developer_tools"])
        #expect(filter.searchName { _ in "Developer tools" } == "Developer tools")
    }

    /// "Your saved searches" after saving opens Saved at Searches; the invitations page's link opens the buyer profile.
    @Test func theLinksAfterSavingAndOnInvitationsGoStraightThere() {
        let navigation = AppNavigation()
        navigation.open(SaveSearchOffer.savedSearches, from: .browse)
        #expect(navigation.tab == .saved && navigation.take(.saved) == .savedSearches)
        navigation.open(.invitationSettings, from: .saved)
        #expect(navigation.account == .buyerProfile && navigation.tab == .saved)
    }
}
