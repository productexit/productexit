import Foundation
import Observation
import ProductExitKit

/// One card of `GET /api/v1/me/watchlist`: a marketplace card, and where the listing stands now. Sold and withdrawn
/// listings stay on the list.
public struct WatchedListing: Decodable, Hashable, Sendable, Identifiable {
    public let listing: Listing
    public let status: ListingStatus

    public var id: String { listing.id }

    public init(listing: Listing, status: ListingStatus) {
        self.listing = listing
        self.status = status
    }

    private enum Keys: String, CodingKey { case status }

    public init(from decoder: any Decoder) throws {
        listing = try Listing(from: decoder)
        status = try decoder.container(keyedBy: Keys.self).decode(ListingStatus.self, forKey: .status)
    }

    /// On the card, as the website labels it. Nil while it is for sale.
    public var label: String? {
        switch status {
        case .published: nil
        case .underOffer: "Under offer"
        case .ended: "Auction ended"
        case .sold: "Sold"
        case .withdrawn: "Withdrawn"
        case .removed, .unknown: "No longer listed"
        }
    }

    /// No longer for sale for good: the card is dimmed.
    public var isGone: Bool {
        switch status {
        case .sold, .withdrawn, .removed: true
        case .published, .underOffer, .ended, .unknown: false
        }
    }
}

/// What the free plan allows, from `GET /api/v1/settings`. The server enforces them; these are only for saying so.
@MainActor
@Observable
public final class FreeLimits {
    public private(set) var savedSearches: Int?
    public private(set) var watchlist: Int?

    @ObservationIgnored private let client: APIClient

    public init(client: APIClient) { self.client = client }

    /// Reads them unless they are known. A failure leaves them unknown, to be asked again next time.
    public func load() async {
        guard savedSearches == nil || watchlist == nil else { return }
        struct Settings: Decodable {
            let freeSavedSearchLimit: Int
            let freeWatchlistLimit: Int
        }
        guard let settings: Settings = try? await client.get("/api/v1/settings") else { return }
        savedSearches = settings.freeSavedSearchLimit
        watchlist = settings.freeWatchlistLimit
    }
}

/// Words for a refusal that needs a Pro membership: never a price, a link or a button (App Store guideline 3.1.1).
public enum ProMembership {
    public static let required = "This needs a Pro membership."
}

/// The watchlist's requests.
struct WatchlistAPI: Sendable {
    let client: APIClient

    func list() async throws -> [WatchedListing] {
        struct Answer: Decodable { let listings: [WatchedListing] }
        let answer: Answer = try await client.get("/api/v1/me/watchlist")
        return answer.listings
    }

    /// Doing it twice does no harm, nor does `unwatch`.
    func watch(_ listingID: String) async throws { try await client.send(.put, "/api/v1/listings/\(listingID)/watch") }

    func unwatch(_ listingID: String) async throws { try await client.send(.delete, "/api/v1/listings/\(listingID)/watch") }
}

/// Why a heart went back.
public struct WatchProblem: Equatable, Sendable {
    public let title: String
    public let message: String
}

/// The listings the person signed in watches, and every heart in the app. One for the whole app: it starts afresh
/// whenever someone else signs in.
///
/// A heart changes the moment it is tapped, and goes back with a `WatchProblem` if the server refuses.
@MainActor
@Observable
public final class Watchlist {
    public private(set) var state = Loadable<[WatchedListing]>.loading
    /// Why a refresh failed while the list stays on screen.
    public private(set) var reloadError: String?
    /// Listings whose heart is on its way to the server.
    public private(set) var working: Set<String> = []
    /// Why the last change of each listing's heart failed. Clear it once they have seen it.
    public private(set) var problems: [String: WatchProblem] = [:]

    /// Whose state this is.
    private var owner: String?
    /// What the server last said, for each listing heard of.
    private var known: [String: Bool] = [:]
    /// What a tap asked for, until the server answers.
    private var wanted: [String: Bool] = [:]
    @ObservationIgnored private var isStale = true
    @ObservationIgnored private var latest = 0
    @ObservationIgnored private let session: SessionModel
    @ObservationIgnored private let limits: FreeLimits

    public init(session: SessionModel, limits: FreeLimits) {
        self.session = session
        self.limits = limits
        owner = session.user?.id
    }

    private var api: WatchlistAPI { WatchlistAPI(client: session.client) }

    // MARK: Hearts

    /// Whether the heart is filled: what they last tapped, or else what the server last said.
    public func isWatched(listingID: String) -> Bool {
        guard let me = session.user?.id, me == owner else { return false }
        return wanted[listingID] ?? known[listingID] ?? false
    }

    /// A listing's page said whether they watch it, for the person signed in now.
    public func heard(listingID: String, watching: Bool) {
        personChanged()
        guard owner != nil, !working.contains(listingID) else { return }
        known[listingID] = watching
    }

    /// - Returns: whether the server agreed, for the person who tapped.
    @discardableResult
    public func watch(listingID: String) async -> Bool { await change(listingID, to: true) }

    @discardableResult
    public func unwatch(listingID: String) async -> Bool { await change(listingID, to: false) }

    @discardableResult
    public func toggle(listingID: String) async -> Bool {
        personChanged()
        return await change(listingID, to: !isWatched(listingID: listingID))
    }

    public func clearProblem(listingID: String) { problems[listingID] = nil }

    // MARK: The list

    public func load() async {
        personChanged()
        guard let asked = owner else { return }
        latest += 1
        let mine = latest
        if state.value == nil { state = .loading }
        do {
            let api = api
            let list = try await Task { try await api.list() }.value
            guard mine == latest, owner == asked else { return }
            state = .loaded(list)
            reloadError = nil
            isStale = false
            known = Dictionary(list.map { ($0.id, true) }, uniquingKeysWith: { first, _ in first })
        } catch is CancellationError {
        } catch {
            guard mine == latest, owner == asked else { return }
            if state.value == nil { state = .failed(message: error.userMessage) } else { reloadError = error.userMessage }
        }
    }

    /// Loads when a heart changed somewhere since the last load, or nothing is shown yet.
    public func loadIfStale() async {
        personChanged()
        if isStale || state.value == nil { await load() }
    }

    /// Loads unless this person's list is on hand, for the hearts on listing cards, which only it can fill (as the
    /// website's do). Signed out, it does nothing.
    public func loadIfNeeded() async {
        personChanged()
        if state.value == nil { await load() }
    }

    /// Reads the list again for the hearts on cards: on pulling down in Browse or a category page, and on coming back
    /// to the app, so a failed load recovers and a watch made on the website shows. Signed out, it does nothing.
    public func refreshHearts() async { await load() }

    /// Forgets everything when someone else is signed in. Safe to call at any time.
    public func personChanged() {
        let now = session.user?.id
        guard now != owner else { return }
        owner = now
        state = .loading
        reloadError = nil
        working = []
        problems = [:]
        known = [:]
        wanted = [:]
        isStale = true
        latest += 1
    }

    // MARK: Plumbing

    private func change(_ listingID: String, to watching: Bool) async -> Bool {
        personChanged()
        guard let asked = owner, !working.contains(listingID) else { return false }
        working.insert(listingID)
        wanted[listingID] = watching
        problems[listingID] = nil
        defer {
            if owner == asked {
                working.remove(listingID)
                wanted[listingID] = nil
            }
        }
        do {
            if watching { try await api.watch(listingID) } else { try await api.unwatch(listingID) }
            guard owner == asked, session.user?.id == asked else { return false }
            known[listingID] = watching
            isStale = true
            return true
        } catch is CancellationError {
            return false
        } catch {
            guard owner == asked, session.user?.id == asked else { return false }
            if error.mayHaveWorked { isStale = true }
            problems[listingID] = await problem(error, watching: watching)
            return false
        }
    }

    private func problem(_ error: any Error, watching: Bool) async -> WatchProblem {
        if error.code == .membershipRequired {
            await limits.load()
            let limit = limits.watchlist.map { "The free plan watches up to \($0) listings. " } ?? ""
            return WatchProblem(title: ProMembership.required, message: limit + "Remove one to watch another.")
        }
        let title = watching ? "Couldn't watch this listing" : "Couldn't stop watching this listing"
        if session.user == nil || error.code == .unauthorized {
            return WatchProblem(title: title, message: "You've been signed out. Log in, then try again.")
        }
        return WatchProblem(title: title, message: error.userMessage)
    }
}
