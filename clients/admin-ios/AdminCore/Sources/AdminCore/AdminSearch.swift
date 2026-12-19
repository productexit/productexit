import Foundation
import Observation
import ProductExitKit

public struct AdminSearchResults: Equatable, Sendable {
    public let users: [StaffUser]
    public let userTotal: Int
    public let listings: [StaffListing]
    public let hasMoreListings: Bool
    /// One half didn't load.
    public let isPartial: Bool
    public var isEmpty: Bool { users.isEmpty && listings.isEmpty }
}

/// Accounts and listings from one box. Support staff can't read accounts, so they aren't asked for.
public enum AdminSearch {
    public static func load(_ client: APIClient, role: PlatformRole, text: String) async throws -> AdminSearchResults {
        let text = text.trimmingCharacters(in: .whitespacesAndNewlines)
        async let listings = result { try await StaffListingsAPI.page(client, text: text, cursor: nil) }
        async let users = role == .admin ? result { try await StaffUsersAPI.page(client, text: text, cursor: nil) } : nil
        let (foundListings, foundUsers) = await (listings, users)
        try Task.checkCancellation()
        let listingPage = try? foundListings.get(), userPage = try? foundUsers?.get()
        if listingPage == nil, userPage == nil { _ = try foundListings.get() }
        return AdminSearchResults(
            users: userPage?.items ?? [], userTotal: userPage?.total ?? 0, listings: listingPage?.items ?? [], hasMoreListings: listingPage?.next != nil,
            isPartial: listingPage == nil || (role == .admin && userPage == nil)
        )
    }
}

/// Holds on to an error, so one part of a screen can fail alone.
func result<T: Sendable>(_ work: @Sendable () async throws -> T) async -> Result<T, any Error> {
    do { return .success(try await work()) } catch { return .failure(error) }
}

/// What this person searched for lately, on this device. Forgotten at sign-out.
@MainActor
@Observable
public final class RecentSearches {
    public private(set) var items: [String]
    @ObservationIgnored private let defaults: UserDefaults
    @ObservationIgnored private let key: String

    public init(userID: String, defaults: UserDefaults = .standard) {
        self.defaults = defaults
        key = "recentSearches.\(userID)"
        items = defaults.stringArray(forKey: key) ?? []
    }

    public func add(_ text: String) {
        let text = text.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !text.isEmpty else { return }
        items = Array(([text] + items.filter { $0.caseInsensitiveCompare(text) != .orderedSame }).prefix(8))
        defaults.set(items, forKey: key)
    }

    public func clear() {
        items = []
        defaults.removeObject(forKey: key)
    }
}
