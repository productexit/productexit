import Foundation
import Observation
import ProductExitKit

/// Searches the marketplace a page at a time.
///
/// The screen calls `show` from `.task(id:)`, which cancels the previous search when the text changes.
/// The newest search wins, whatever order the answers arrive in.
@MainActor
@Observable
public final class ListingSearch {
    public typealias Fetch = @MainActor (_ text: String, _ offset: Int) async throws -> ListingPage

    /// Where to load from next. A new value means a new load, so use it as the `.task(id:)` of the list's footer.
    public struct NextPage: Hashable, Sendable {
        let offset: Int
        fileprivate let generation: Int
        fileprivate var attempt = 0
    }

    private struct Request: Equatable {
        let text: String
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

    @ObservationIgnored private let fetch: Fetch
    @ObservationIgnored private let debounce: Duration
    @ObservationIgnored private let sleep: @MainActor (Duration) async throws -> Void
    @ObservationIgnored private var wanted: Request?
    /// What the results on screen answer.
    @ObservationIgnored private var shown: Request?
    @ObservationIgnored private var latest = 0
    @ObservationIgnored private var generation = 0

    public convenience init(debounce: Duration = .milliseconds(350), fetch: @escaping Fetch) {
        self.init(debounce: debounce, sleep: { try await Task.sleep(for: $0) }, fetch: fetch)
    }

    /// - Parameter sleep: waits for the debounce. Tests supply their own.
    init(debounce: Duration = .zero, sleep: @escaping @MainActor (Duration) async throws -> Void, fetch: @escaping Fetch) {
        self.debounce = debounce
        self.sleep = sleep
        self.fetch = fetch
    }

    /// Shows the listings matching `text`. Does nothing when they are already on screen.
    /// - Parameter personID: who is signed in. Pro buyers see more, so a different person starts afresh.
    public func show(_ text: String, personID: String?) async {
        let request = Request(text: Self.normalized(text), personID: personID)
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
            nextPage = nil
            nextPageError = nil
            reloadError = nil
        } else if let previous, previous != request, !request.text.isEmpty {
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
        guard page == nextPage, nextPageError == nil, let shown, let listings = state.value else { return }
        do {
            let more = try await fetch(shown.text, page.offset)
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
            let page = try await fetch(request.text, 0)
            guard mine == latest else { return }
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
