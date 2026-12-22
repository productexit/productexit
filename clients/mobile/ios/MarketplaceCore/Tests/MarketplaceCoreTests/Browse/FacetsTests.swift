import Foundation
import ProductExitKit
import Testing
@testable import MarketplaceCore

private struct Offline: Error {}

/// Counts when the test says so.
@MainActor
private final class FakeCounts {
    private(set) var asked: [ListingFilter] = []
    private(set) var facetLoads = 0
    var facets = ListingFacets(techStacks: [.init(name: "Go", count: 4), .init(name: "Swift", count: 1)])
    var facetsFail = false
    private var waiting: [Int: CheckedContinuation<Int, any Error>] = [:]

    func loadFacets() throws -> ListingFacets {
        facetLoads += 1
        if facetsFail { throw Offline() }
        return facets
    }

    func count(_ filter: ListingFilter) async throws -> Int {
        let index = asked.count
        asked.append(filter)
        return try await withTaskCancellationHandler {
            try Task.checkCancellation()
            return try await withCheckedThrowingContinuation { waiting[index] = $0 }
        } onCancel: {
            Task { @MainActor in waiting.removeValue(forKey: index)?.resume(throwing: CancellationError()) }
        }
    }

    func answer(_ call: Int, _ total: Int) async {
        await wait(for: call)
        waiting.removeValue(forKey: call)!.resume(returning: total)
    }

    func fail(_ call: Int) async {
        await wait(for: call)
        waiting.removeValue(forKey: call)!.resume(throwing: Offline())
    }

    func wait(for call: Int) async {
        for _ in 0..<5000 where waiting[call] == nil { try? await Task.sleep(for: .milliseconds(1)) }
        precondition(waiting[call] != nil, "count \(call) was never asked")
    }
}

@MainActor
@Suite(.timeLimit(.minutes(1)))
struct FacetsTests {
    private let api = FakeCounts()
    private let facets: FilterFacets
    private var slept: [Duration] { sleeps.value }
    private let sleeps = Box()

    @MainActor final class Box { var value: [Duration] = [] }

    init() {
        let api = api, sleeps = sleeps
        facets = FilterFacets(debounce: .milliseconds(5), sleep: { sleeps.value.append($0) }, facets: { try api.loadFacets() }) {
            try await api.count($0)
        }
    }

    private func filter(_ change: (inout ListingFilter) -> Void) -> ListingFilter {
        var filter = ListingFilter()
        change(&filter)
        return filter
    }

    @Test func theCountFollowsTheDraft() async {
        async let first: Void = facets.show(ListingFilter(), personID: nil)
        await api.answer(0, 12)
        await first
        #expect(facets.count == 12 && !facets.isCounting && facets.showTitle == "Show 12 results")
        #expect(facets.techStacks.map(\.name) == ["Go", "Swift"])

        let legal = filter { $0.categories = ["legal"] }
        async let second: Void = facets.show(legal, personID: nil)
        await api.wait(for: 1)
        #expect(facets.count == nil && facets.isCounting && facets.showTitle == "Show results")
        await api.answer(1, 3)
        await second
        #expect(facets.count == 3 && api.asked.last == legal)
        #expect(slept.isEmpty) // a choice counts at once
        #expect(api.facetLoads == 1)

        // The same draft again asks nothing.
        await facets.show(legal, personID: nil)
        #expect(api.asked.count == 2)
    }

    @Test func anOlderCountArrivingLateIsIgnored() async {
        let slow = Task { await facets.show(filter { $0.stage = .preRevenue }, personID: nil) }
        await api.wait(for: 0)
        let fast = Task { await facets.show(filter { $0.stage = .postRevenue }, personID: nil) }
        await api.answer(1, 7)
        await fast.value
        await api.answer(0, 99)
        await slow.value
        #expect(facets.count == 7)
    }

    @Test func typingAPriceWaitsForAPause() async {
        async let first: Void = facets.show(ListingFilter(), personID: nil)
        await api.answer(0, 12)
        await first
        async let typed: Void = facets.show(filter { $0.minPrice = 5 }, personID: nil)
        await api.answer(1, 2)
        await typed
        #expect(slept == [.milliseconds(5)] && facets.count == 2)
    }

    @Test func aRangeTheWrongWayRoundIsNotCounted() async {
        await facets.show(filter { $0.minPrice = 9; $0.maxPrice = 1 }, personID: nil)
        #expect(api.asked.isEmpty && facets.count == nil && !facets.isCounting)
    }

    @Test func aFailedCountShowsNoNumberAndIsAskedAgain() async {
        async let first: Void = facets.show(ListingFilter(), personID: nil)
        await api.fail(0)
        await first
        #expect(facets.count == nil && !facets.isCounting)
        async let again: Void = facets.show(ListingFilter(), personID: nil)
        await api.answer(1, 1)
        await again
        #expect(facets.count == 1 && facets.showTitle == "Show 1 result")
    }

    @Test func chosenTechnologiesStayOfferedAndFacetsAreReadPerPerson() async {
        api.facetsFail = true
        async let first: Void = facets.show(filter { $0.techStack = ["Rust"] }, personID: nil)
        await api.answer(0, 0)
        await first
        #expect(facets.techOptions(for: filter { $0.techStack = ["Rust"] }) == ["Rust"])
        api.facetsFail = false
        async let second: Void = facets.show(filter { $0.techStack = ["Go", "Rust"] }, personID: nil)
        await api.answer(1, 1)
        await second
        #expect(facets.techOptions(for: filter { $0.techStack = ["Go", "Rust"] }) == ["Go", "Swift", "Rust"])
        api.facets = ListingFacets(techStacks: [.init(name: "Elixir", count: 1)])
        async let pro: Void = facets.show(ListingFilter(), personID: "priya")
        await api.answer(2, 5)
        await pro
        #expect(facets.techStacks.map(\.name) == ["Elixir"] && api.facetLoads == 3)
    }

    @Test func readsFacetsAndCountsFromTheAPI() async throws {
        let server = FakeServer()
        server["/api/v1/listings/facets"] = .json(#"{"techStacks":[{"name":"Go","count":2}]}"#)
        server["/api/v1/listings"] = .json(#"{"listings":[],"total":41,"limit":1,"offset":0}"#)
        let api = ListingsAPI(client: server.session().client, preferredCurrency: nil)
        #expect(try await api.facets().techStacks == [.init(name: "Go", count: 2)])
        #expect(try await api.count(filter { $0.categories = ["legal"] }) == 41)
        let url = try #require(server.requests(to: "/api/v1/listings").first?.url)
        #expect(URLComponents(url: url, resolvingAgainstBaseURL: false)?.queryItems == [
            URLQueryItem(name: "category", value: "legal"), URLQueryItem(name: "sort", value: "newest"),
            URLQueryItem(name: "limit", value: "1"), URLQueryItem(name: "offset", value: "0"),
        ])
    }

    @Test func eachOpeningOfTheSheetCountsAfresh() async {
        async let first: Void = facets.show(ListingFilter(), personID: nil)
        await api.answer(0, 12)
        await first
        facets.sheetOpened()
        #expect(facets.count == nil && facets.showTitle == "Show results")
        async let again: Void = facets.show(ListingFilter(), personID: nil)
        await api.answer(1, 13)
        await again
        #expect(facets.count == 13)
    }
}
