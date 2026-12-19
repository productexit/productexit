import Observation
import ProductExitKit

/// One page of a staff list.
public struct StaffPage<Item: Sendable>: Sendable {
    public let items: [Item]
    /// Where the next page starts. Nil when this is the last.
    public let next: String?
    /// How many match in all, when the server says.
    public let total: Int?

    public init(items: [Item], next: String?, total: Int? = nil) {
        self.items = items
        self.next = next
        self.total = total
    }
}

/// Searches a staff list a page at a time. The newest search wins, whatever order the answers arrive in.
@MainActor
@Observable
public final class StaffSearch<Item: Identifiable & Sendable> where Item.ID: Sendable {
    public typealias Fetch = @MainActor (_ text: String, _ cursor: String?) async throws -> StaffPage<Item>

    public private(set) var state = Loadable<StaffResult<[Item]>>.loading
    public private(set) var total: Int?
    /// Nil when everything is loaded.
    public private(set) var next: String?
    /// Why a refresh failed while older results stay on screen.
    public private(set) var reloadError: String?
    public private(set) var nextPageError: String?

    @ObservationIgnored private let debounce: Duration
    @ObservationIgnored private var fetch: Fetch
    @ObservationIgnored private var scope = ""
    @ObservationIgnored private var wanted: String?
    /// The search the results on screen answer.
    @ObservationIgnored private var shown: String?
    /// Counts loads, so an answer to an older one is dropped.
    @ObservationIgnored private var latest = 0

    public init(debounce: Duration = .milliseconds(350), fetch: @escaping Fetch) {
        self.debounce = debounce
        self.fetch = fetch
    }

    /// Call from `.task(id: text)`, which cancels the last search when the text changes.
    public func show(_ text: String) async {
        let text = text.split(whereSeparator: \.isWhitespace).joined(separator: " ")
        let isFirst = wanted == nil
        wanted = text
        if text == shown {
            latest += 1 // Forget the search this replaces.
            return
        }
        if !isFirst, !text.isEmpty {
            do { try await Task.sleep(for: debounce) } catch { return }
        }
        await load()
    }

    /// The same, through a different filter. `scope` names it.
    public func show(_ text: String, scope: String, fetch: @escaping Fetch) async {
        self.fetch = fetch
        if scope != self.scope {
            self.scope = scope
            shown = nil
            next = nil
            total = nil
            state = .loading
            wanted = nil // Not typing, so nothing to wait for.
        }
        await show(text)
    }

    /// For pull to refresh, and "Try again".
    public func reload() async {
        // Its own task: SwiftUI cancels a refresh when the view that started it goes away.
        await Task { await load() }.value
    }

    private func load() async {
        guard let text = wanted else { return }
        latest += 1
        let mine = latest
        if state.value == nil { state = .loading }
        do {
            let fetch = self.fetch
            let result = try await StaffResult.from { try await fetch(text, nil) }
            guard mine == latest else { return }
            shown = text
            reloadError = nil
            nextPageError = nil
            switch result {
            case .allowed(let page):
                state = .loaded(.allowed(Self.merged([], page.items)))
                next = page.next
                total = page.total
            case .twoFactorRequired:
                state = .loaded(.twoFactorRequired)
                next = nil
                total = nil
            }
        } catch is CancellationError {
            // The text changed, or the screen went away. Its next appearance asks again.
        } catch {
            guard mine == latest else { return }
            if text == shown {
                reloadError = error.userMessage
            } else {
                // Results for something else would be misleading.
                shown = nil
                next = nil
                total = nil
                reloadError = nil
                state = .failed(message: error.userMessage)
            }
        }
    }

    /// Call when the end of the list comes on screen.
    public func loadMore() async {
        guard let cursor = next, nextPageError == nil, let shown, case .allowed(let items)? = state.value else { return }
        let mine = latest
        do {
            let page = try await fetch(shown, cursor)
            guard mine == latest, cursor == next else { return }
            state = .loaded(.allowed(Self.merged(items, page.items)))
            next = page.next == cursor ? nil : page.next
        } catch is CancellationError {
            // Scrolled away. The end of the list asks again when it comes back.
        } catch {
            guard mine == latest, cursor == next else { return }
            nextPageError = error.userMessage
        }
    }

    public func retryNextPage() async {
        nextPageError = nil
        await loadMore()
    }

    /// Something added between two requests pushes the rest down, so a page can repeat a row already loaded.
    private static func merged(_ old: [Item], _ new: [Item]) -> [Item] {
        var seen = Set(old.map(\.id))
        return old + new.filter { seen.insert($0.id).inserted }
    }
}
