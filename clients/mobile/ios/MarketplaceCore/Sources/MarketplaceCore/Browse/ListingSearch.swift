import Foundation
import Observation
import ProductExitKit

/// Searches the marketplace a page at a time.
///
/// The screen calls `show` from `.task(id:)`, which cancels the previous search when the filter changes.
/// The newest search wins, whatever order the answers arrive in. Typing waits for a pause; any other change of
/// the filter searches at once.
@MainActor
@Observable
public final class ListingSearch {
    public typealias Fetch = @MainActor (_ filter: ListingFilter, _ offset: Int) async throws -> ListingPage

    /// Where to load from next. A new value means a new load, so use it as the `.task(id:)` of the list's footer.
    public struct NextPage: Hashable, Sendable {
        let offset: Int
        fileprivate let generation: Int
        fileprivate var attempt = 0
    }

    private struct Request: Equatable {
        let filter: ListingFilter
        let personID: String?
    }

    public private(set) var state = Loadable<[Listing]>.loading
    /// A new search is on its way while older results stay on screen.
    public private(set) var isSearching = false
    /// Why a refresh failed while the results stay on screen.
    public private(set) var reloadError: String?
    /// Nil when everything is loaded.
    public private(set) var nextPage: NextPage?
    public private(set) var nextPageError: String?
    /// How many listings match, on every page together. Nil until the first answer.
    public private(set) var total: Int?
    /// What the prices on screen were converted to, and price bounds read in. Nil: each listing's own currency.
    public private(set) var sentCurrency: String?

    /// "12 listings", with "for “crm”" when there is text, as the website says it.
    public var summary: String? {
        guard let total, let shown else { return nil }
        let count = total == 1 ? "1 listing" : "\(total.formatted()) listings"
        return shown.filter.text.isEmpty ? count : "\(count) for “\(shown.filter.text)”"
    }

    @ObservationIgnored private let fetch: Fetch
    @ObservationIgnored private let currency: @MainActor () async -> String?
    /// What was sent for the results on screen, the currency included: their next pages ask the same.
    @ObservationIgnored private var sent: ListingFilter?
    @ObservationIgnored private let debounce: Duration
    @ObservationIgnored private let sleep: @MainActor (Duration) async throws -> Void
    @ObservationIgnored private var wanted: Request?
    /// What the results on screen answer.
    @ObservationIgnored private var shown: Request?
    @ObservationIgnored private var latest = 0
    @ObservationIgnored private var generation = 0

    /// - Parameter currency: what the person's prices are shown in (`ListingsAPI.priceCurrency`), asked once per search.
    public convenience init(
        debounce: Duration = .milliseconds(350), currency: @escaping @MainActor () async -> String? = { nil },
        fetch: @escaping Fetch
    ) {
        self.init(debounce: debounce, sleep: { try await Task.sleep(for: $0) }, currency: currency, fetch: fetch)
    }

    /// - Parameter sleep: waits for the debounce. Tests supply their own.
    init(
        debounce: Duration = .zero, sleep: @escaping @MainActor (Duration) async throws -> Void,
        currency: @escaping @MainActor () async -> String? = { nil }, fetch: @escaping Fetch
    ) {
        self.debounce = debounce
        self.sleep = sleep
        self.currency = currency
        self.fetch = fetch
    }

    /// What the results on screen answer. Nil before the first answer, and after one for another filter failed.
    public var shownFilter: ListingFilter? { shown?.filter }

    /// Shows the listings matching `filter`. Does nothing when they are already on screen.
    /// - Parameter personID: who is signed in. Pro buyers see more, so a different person starts afresh.
    public func show(_ filter: ListingFilter, personID: String?) async {
        var filter = filter
        filter.text = Self.normalized(filter.text)
        let request = Request(filter: filter, personID: personID)
        let previous = wanted
        wanted = request
        if request == shown {
            if request != previous {
                latest += 1 // Forget the search that was replaced.
                isSearching = false
            }
            return
        }
        if let previous, previous.personID != personID {
            state = .loading
            shown = nil
            sent = nil
            total = nil
            nextPage = nil
            nextPageError = nil
            reloadError = nil
        } else if let previous, previous != request, Self.onlyTyped(from: previous.filter, to: request.filter) {
            do {
                try await sleep(debounce)
                try Task.checkCancellation() // it may have been replaced just as the wait ended
            } catch { return }
        }
        await load()
    }

    /// For pull to refresh.
    public func refresh() async {
        // Its own task: SwiftUI cancels a refresh when the list it started from goes away.
        await Task { await load(showsLoading: false) }.value
    }

    /// For the "Try again" button.
    public func retry() async { await load() }

    /// Loads `page` if it is still the next one.
    public func loadMore(_ page: NextPage) async {
        guard page == nextPage, nextPageError == nil, let sent, let listings = state.value else { return }
        do {
            let more = try await fetch(sent, page.offset)
            guard page == nextPage else { return }
            state = .loaded(Self.merged(listings, more.listings))
            nextPage = following(more, at: page.offset)
        } catch is CancellationError {
            // Scrolled away. The footer asks again when it comes back.
        } catch {
            guard page == nextPage else { return }
            nextPageError = error.userMessage
        }
    }

    public func retryNextPage() {
        nextPageError = nil
        nextPage?.attempt += 1
    }

    // MARK: Plumbing

    private func load(showsLoading: Bool = true) async {
        guard let request = wanted else { return }
        latest += 1
        let mine = latest
        isSearching = request != shown
        if showsLoading, state.value == nil { state = .loading }
        do {
            let filter = request.filter.currency != nil || request.filter.hasPriceBounds
                ? request.filter : request.filter.priced(in: await currency())
            try Task.checkCancellation()
            guard mine == latest else { return }
            let page = try await fetch(filter, 0)
            guard mine == latest else { return }
            sent = filter
            sentCurrency = filter.currency
            total = page.total
            isSearching = false
            reloadError = nil
            nextPageError = nil
            shown = request
            generation += 1
            state = .loaded(Self.merged([], page.listings))
            nextPage = following(page, at: 0)
        } catch is CancellationError {
            if mine == latest { isSearching = false }
        } catch {
            guard mine == latest else { return }
            isSearching = false
            if request == shown {
                reloadError = error.userMessage
            } else {
                // Results for something else would be misleading.
                shown = nil
                sent = nil
                total = nil
                nextPage = nil
                reloadError = nil
                state = .failed(message: error.userMessage)
            }
        }
    }

    /// The server allows 100 characters and offsets up to 10,000.
    private static func normalized(_ text: String) -> String {
        let trimmed = text.trimmingCharacters(in: .whitespacesAndNewlines)
        return String(String.UnicodeScalarView(trimmed.unicodeScalars.prefix(100)))
    }

    /// Only the text changed, and some is left: they are typing.
    private static func onlyTyped(from old: ListingFilter, to new: ListingFilter) -> Bool {
        var old = old
        old.text = new.text
        return old == new && !new.text.isEmpty
    }

    private func following(_ page: ListingPage, at offset: Int) -> NextPage? {
        let next = offset + page.listings.count
        guard !page.listings.isEmpty, next < page.total, next <= 10_000 else { return nil }
        return NextPage(offset: next, generation: generation)
    }

    /// A listing published between two requests pushes the rest down, so a page can repeat one already loaded.
    private static func merged(_ old: [Listing], _ new: [Listing]) -> [Listing] {
        var seen = Set(old.map(\.id))
        return old + new.filter { seen.insert($0.id).inserted }
    }
}
