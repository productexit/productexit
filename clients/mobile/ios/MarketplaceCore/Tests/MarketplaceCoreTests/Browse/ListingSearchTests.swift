import Foundation
import ProductExitKit
import Testing
@testable import MarketplaceCore

private struct Offline: Error {}

/// Answers searches when the test says so.
@MainActor
private final class FakeListings {
    struct Call: Equatable { let text: String; let offset: Int }
    private(set) var calls: [Call] = []
    private(set) var filters: [ListingFilter] = []
    private var waiting: [Int: CheckedContinuation<ListingPage, any Error>] = [:]

    func fetch(_ filter: ListingFilter, _ offset: Int) async throws -> ListingPage {
        let index = calls.count
        calls.append(Call(text: filter.text, offset: offset))
        filters.append(filter)
        return try await withTaskCancellationHandler {
            try Task.checkCancellation()
            return try await withCheckedThrowingContinuation { waiting[index] = $0 }
        } onCancel: {
            Task { @MainActor in waiting.removeValue(forKey: index)?.resume(throwing: CancellationError()) }
        }
    }

    func answer(_ call: Int, _ ids: [String], total: Int? = nil) async throws {
        let listings = try ids.map { try listing(["id": $0]) }
        await wait(for: call)
        waiting.removeValue(forKey: call)!.resume(returning: ListingPage(listings: listings, total: total ?? ids.count))
    }

    func fail(_ call: Int, _ error: any Error = Offline()) async {
        await wait(for: call)
        waiting.removeValue(forKey: call)!.resume(throwing: error)
    }

    func wait(for call: Int) async {
        for _ in 0..<5000 where waiting[call] == nil { try? await Task.sleep(for: .milliseconds(1)) }
        precondition(waiting[call] != nil, "request \(call) was never made")
    }
}

/// The wait before a search is sent. It ends at once, or when the test says so.
@MainActor
private final class FakeDebounce {
    var isHeld = false
    private var waiting: CheckedContinuation<Void, Never>?
    var isWaiting: Bool { waiting != nil }

    /// Ignores cancellation, as a sleep that has just ended does.
    func sleep() async {
        if isHeld { await withCheckedContinuation { waiting = $0 } }
    }

    func end() async {
        for _ in 0..<5000 where waiting == nil { try? await Task.sleep(for: .milliseconds(1)) }
        precondition(waiting != nil, "nothing is waiting")
        waiting?.resume()
        waiting = nil
    }
}

extension ListingSearch {
    /// A search for text alone.
    func show(_ text: String, personID: String?) async {
        var filter = ListingFilter()
        filter.text = text
        await show(filter, personID: personID)
    }
}

@MainActor
@Suite(.timeLimit(.minutes(1)))
struct ListingSearchTests {
    private let api = FakeListings()
    private let debounce = FakeDebounce()
    private let currencies = Currencies()
    private let search: ListingSearch

    /// The person's currency, one answer per search: nil when settings couldn't be read.
    @MainActor final class Currencies {
        var answers: [String?] = []
        private(set) var asked = 0
        func next() -> String? {
            asked += 1
            return answers.isEmpty ? nil : answers.removeFirst()
        }
    }

    init() {
        let api = api, debounce = debounce, currencies = currencies
        search = ListingSearch(sleep: { _ in await debounce.sleep() }, currency: { currencies.next() }) { try await api.fetch($0, $1) }
    }

    private var ids: [String]? { search.state.value?.map(\.id) }

    /// Loads a first page.
    private func start(_ ids: [String], total: Int? = nil) async throws {
        async let shown: Void = search.show("", personID: nil)
        try await api.answer(0, ids, total: total)
        await shown
    }

    @Test func loadsOnceAndNotAgainWhenTheScreenComesBack() async throws {
        try await start(["a", "b"])
        #expect(ids == ["a", "b"])
        #expect(search.nextPage == nil)
        await search.show("", personID: nil)
        await search.show("  ", personID: nil)
        #expect(api.calls.count == 1)
    }

    @Test func firstFailureThenRetry() async throws {
        async let shown: Void = search.show("", personID: nil)
        await api.fail(0)
        await shown
        guard case .failed = search.state else { Issue.record("not failed"); return }
        async let retried: Void = search.retry()
        try await api.answer(1, ["a"])
        await retried
        #expect(ids == ["a"])
    }

    @Test func typingWaitsAndSendsOnlyTheLastText() async throws {
        try await start(["a"])
        debounce.isHeld = true
        for text in ["s", "sa"] {
            let typed = Task { await search.show(text, personID: nil) }
            while !debounce.isWaiting { await Task.yield() }
            typed.cancel()
            await debounce.end()
            await typed.value
        }
        async let shown: Void = search.show(" saas ", personID: nil)
        await debounce.end()
        await api.wait(for: 1)
        #expect(ids == ["a"] && search.isSearching) // the old results stay
        try await api.answer(1, ["b"])
        await shown
        #expect(api.calls.dropFirst() == [.init(text: "saas", offset: 0)])
        #expect(ids == ["b"] && !search.isSearching)
    }

    @Test func anOlderAnswerArrivingLateIsIgnored() async throws {
        try await start(["a"])
        let slow = Task { await search.show("one", personID: nil) }
        await api.wait(for: 1)
        let fast = Task { await search.show("two", personID: nil) }
        try await api.answer(2, ["two"])
        await fast.value
        try await api.answer(1, ["one"])
        await slow.value
        #expect(ids == ["two"])
    }

    @Test func goingBackToTheTextOnScreenDropsTheSearch() async throws {
        try await start(["a"])
        let typed = Task { await search.show("x", personID: nil) }
        await api.wait(for: 1)
        await search.show("", personID: nil)
        #expect(!search.isSearching)
        try await api.answer(1, ["x"])
        await typed.value
        #expect(ids == ["a"])
    }

    @Test func aCancelledSearchRunsAgainWhenTheScreenComesBack() async throws {
        let first = Task { await search.show("", personID: nil) }
        await api.fail(0, CancellationError())
        await first.value
        async let again: Void = search.show("", personID: nil)
        try await api.answer(1, ["a"])
        await again
        #expect(ids == ["a"])
    }

    @Test func aFailedSearchDoesNotShowOtherResults() async throws {
        try await start(["a"], total: 2)
        async let shown: Void = search.show("x", personID: nil)
        await api.fail(1)
        await shown
        #expect(ids == nil && search.nextPage == nil)
    }

    @Test func aFailedRefreshKeepsTheResults() async throws {
        try await start(["a"])
        async let refreshed: Void = search.refresh()
        await api.fail(1)
        await refreshed
        #expect(ids == ["a"] && search.reloadError != nil)
        async let again: Void = search.refresh()
        try await api.answer(2, ["b"])
        await again
        #expect(ids == ["b"] && search.reloadError == nil)
    }

    @Test func pagesByOffsetWithoutDuplicates() async throws {
        try await start(["a", "b"], total: 5)
        let morePage = try #require(search.nextPage)
        async let more: Void = search.loadMore(morePage)
        try await api.answer(1, ["b", "c"], total: 5) // a new listing pushed b down
        await more
        #expect(ids == ["a", "b", "c"])
        let lastPage = try #require(search.nextPage)
        async let last: Void = search.loadMore(lastPage)
        try await api.answer(2, ["d"], total: 5)
        await last
        #expect(api.calls.map(\.offset) == [0, 2, 4])
        #expect(ids == ["a", "b", "c", "d"] && search.nextPage == nil)
    }

    @Test func anEmptyPageEndsTheList() async throws {
        try await start(["a"], total: 9)
        let morePage = try #require(search.nextPage)
        async let more: Void = search.loadMore(morePage)
        try await api.answer(1, [], total: 9)
        await more
        #expect(ids == ["a"] && search.nextPage == nil)
    }

    @Test func aFailedPageCanBeRetried() async throws {
        try await start(["a"], total: 2)
        let page = try #require(search.nextPage)
        async let more: Void = search.loadMore(page)
        await api.fail(1)
        await more
        #expect(ids == ["a"] && search.nextPageError != nil)
        search.retryNextPage()
        let retry = try #require(search.nextPage)
        #expect(retry != page) // so the footer's task runs again
        async let again: Void = search.loadMore(retry)
        try await api.answer(2, ["b"], total: 2)
        await again
        #expect(ids == ["a", "b"])
    }

    @Test func aPageFromBeforeARefreshIsIgnored() async throws {
        try await start(["a"], total: 3)
        let page = try #require(search.nextPage)
        let more = Task { await search.loadMore(page) }
        await api.wait(for: 1)
        async let refreshed: Void = search.refresh()
        try await api.answer(2, ["z"], total: 3)
        await refreshed
        try await api.answer(1, ["old"], total: 3)
        await more.value
        #expect(ids == ["z"])
        #expect(search.nextPage != page)
    }

    @Test func aDifferentPersonStartsAfresh() async throws {
        try await start(["a"], total: 2)
        async let shown: Void = search.show("", personID: "priya")
        await api.wait(for: 1)
        #expect(ids == nil && search.nextPage == nil)
        try await api.answer(1, ["early"])
        await shown
        #expect(ids == ["early"])
    }

    private func filter(_ change: (inout ListingFilter) -> Void) -> ListingFilter {
        var filter = ListingFilter()
        change(&filter)
        return filter
    }

    @Test func aFilterChangeSearchesAtOnceWithTheWholeFilter() async throws {
        try await start(["a"])
        debounce.isHeld = true // a wait would never end
        let legal = filter { $0.categories = ["legal"]; $0.sort = .priceAsc }
        async let shown: Void = search.show(legal, personID: nil)
        try await api.answer(1, ["law"])
        await shown
        #expect(api.filters.last == legal && ids == ["law"] && search.shownFilter == legal)
        // Typing after it waits, and keeps the category.
        let typed = Task { await search.show(filter { $0.categories = ["legal"]; $0.sort = .priceAsc; $0.text = "x" }, personID: nil) }
        await debounce.end()
        try await api.answer(2, ["x"])
        await typed.value
        #expect(api.filters.last?.categories == ["legal"] && api.filters.last?.text == "x")
    }

    @Test func aFilterChangeWhileAPageLoadsDropsTheOldAnswer() async throws {
        try await start(["a"])
        let old = Task { await search.show(filter { $0.stage = .preRevenue }, personID: nil) }
        await api.wait(for: 1)
        let new = Task { await search.show(filter { $0.stage = .postRevenue }, personID: nil) }
        try await api.answer(2, ["post"])
        await new.value
        try await api.answer(1, ["pre"])
        await old.value
        #expect(ids == ["post"] && search.shownFilter?.stage == .postRevenue)
    }

    @Test func aNextPageOfTheOldFilterIsDropped() async throws {
        try await start(["a"], total: 3)
        let page = try #require(search.nextPage)
        let more = Task { await search.loadMore(page) }
        await api.wait(for: 1)
        async let shown: Void = search.show(filter { $0.revenueVerified = true }, personID: nil)
        try await api.answer(2, ["v"], total: 1)
        await shown
        try await api.answer(1, ["old"], total: 3)
        await more.value
        #expect(ids == ["v"] && search.nextPage == nil)
        #expect(api.filters[1] == ListingFilter()) // the page asked for the filter it continued
    }

    @Test func aSearchIsPricedInOneCurrencyOnEveryPage() async throws {
        currencies.answers = [nil, "EUR"] // settings fail, then load
        try await start(["a"], total: 3)
        #expect(api.filters[0].currency == nil && search.sentCurrency == nil)
        let page = try #require(search.nextPage)
        async let more: Void = search.loadMore(page)
        try await api.answer(1, ["b"], total: 3)
        await more
        #expect(api.filters[1].currency == nil && currencies.asked == 1) // never converted halfway down
        async let refreshed: Void = search.refresh()
        try await api.answer(2, ["a"], total: 3)
        await refreshed
        #expect(api.filters[2].currency == "EUR" && search.sentCurrency == "EUR")
        #expect(search.shownFilter == ListingFilter()) // what was asked for, not what was sent
    }

    @Test func boundsKeepTheirOwnCurrency() async throws {
        currencies.answers = ["EUR"]
        var bounded = ListingFilter()
        bounded.minPrice = 5
        bounded.currency = "GBP"
        async let shown: Void = search.show(bounded, personID: nil)
        try await api.answer(0, ["a"])
        await shown
        #expect(api.filters[0].currency == "GBP" && search.sentCurrency == "GBP" && currencies.asked == 0)
    }

    @Test func saysHowManyMatch() async throws {
        #expect(search.summary == nil)
        try await start(["a"], total: 1)
        #expect(search.summary == "1 listing")
        async let shown: Void = search.show(filter { $0.text = "crm" }, personID: nil)
        try await api.answer(1, ["a", "b"], total: 1_200)
        await shown
        #expect(search.summary == "1,200 listings for “crm”")
        async let failed: Void = search.show(filter { $0.text = "x" }, personID: nil)
        await api.fail(2)
        await failed
        #expect(search.summary == nil)
    }
}
