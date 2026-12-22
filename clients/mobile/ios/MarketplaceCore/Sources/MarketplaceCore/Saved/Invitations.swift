import Foundation
import Observation
import ProductExitKit

/// Why a buyer isn't interested in a listing they were invited to. Sellers see only the totals.
public enum DeclineReason: String, ServerEnum {
    case price, category, revenue, tech, notBuying = "not_buying", other, unknown

    /// What can be chosen, in the website's order.
    public static let choices: [DeclineReason] = [.price, .category, .revenue, .tech, .notBuying, .other]

    /// The website's words.
    public var label: String {
        switch self {
        case .price: "The price doesn’t work"
        case .category: "Not a market I buy in"
        case .revenue: "Revenue doesn’t fit"
        case .tech: "The technology doesn’t fit"
        case .notBuying: "I’m not buying right now"
        case .other, .unknown: "Another reason"
        }
    }
}

/// A seller asked this buyer to look at their listing (the API's `Invitation`).
public struct Invitation: Decodable, Hashable, Sendable, Identifiable {
    public let id: String
    public let createdAt: Date
    public let declinedAt: Date?
    public let declineReason: DeclineReason?
    public let listing: Listing

    public init(id: String, createdAt: Date, declinedAt: Date?, declineReason: DeclineReason?, listing: Listing) {
        self.id = id
        self.createdAt = createdAt
        self.declinedAt = declinedAt
        self.declineReason = declineReason
        self.listing = listing
    }

    /// Already marked "not interested": the card is dimmed and says why.
    public var isDeclined: Bool { declineReason != nil || declinedAt != nil }

    /// "Not interested: the price doesn’t work."
    public var declinedText: String? {
        guard isDeclined else { return nil }
        guard let reason = declineReason else { return "Not interested." }
        let words = reason.label
        let sentence = words.hasPrefix("I’") ? words : words.prefix(1).lowercased() + words.dropFirst()
        return "Not interested: \(sentence)."
    }
}

struct InvitationsAPI: Sendable {
    let client: APIClient

    func list() async throws -> [Invitation] {
        struct Answer: Decodable { let invitations: [Invitation] }
        let answer: Answer = try await client.get("/api/v1/me/invitations")
        return answer.invitations
    }

    func decline(_ id: String, reason: DeclineReason) async throws {
        struct Body: Encodable, Sendable { let reason: DeclineReason }
        try await client.send(.post, "/api/v1/me/invitations/\(id)/decline", body: Body(reason: reason))
    }
}

extension AppLink {
    /// "Change what you buy or turn invitations off" on the invitations page: the buyer profile itself, as on the
    /// website, not the top of Account.
    public static let invitationSettings = AppLink.buyerProfile
}

/// Listings sellers have invited the person signed in to look at. Make a new one for each person.
@MainActor
@Observable
public final class Invitations {
    public private(set) var state = Loadable<[Invitation]>.loading
    public private(set) var reloadError: String?
    /// Invitations being declined.
    public private(set) var working: Set<String> = []
    /// Why declining each one failed, shown on it.
    public private(set) var problems: [String: String] = [:]

    @ObservationIgnored private let session: SessionModel
    @ObservationIgnored private let owner: String?
    @ObservationIgnored private var latest = 0

    public init(session: SessionModel) {
        self.session = session
        owner = session.user?.id
    }

    private var api: InvitationsAPI { InvitationsAPI(client: session.client) }
    private var isMine: Bool { owner != nil && session.user?.id == owner }

    public func loadIfNeeded() async {
        if state.value == nil { await load() }
    }

    public func load() async {
        guard isMine else { return }
        latest += 1
        let mine = latest
        if state.value == nil { state = .loading }
        do {
            let api = api
            let list = try await Task { try await api.list() }.value
            guard mine == latest, isMine else { return }
            state = .loaded(list)
            reloadError = nil
        } catch is CancellationError {
        } catch {
            guard mine == latest, isMine else { return }
            if state.value == nil { state = .failed(message: error.userMessage) } else { reloadError = error.userMessage }
        }
    }

    /// Marks it "not interested". The card says so once the server has it.
    /// - Returns: whether the server recorded it.
    @discardableResult
    public func decline(_ invitation: Invitation, reason: DeclineReason) async -> Bool {
        guard isMine, reason != .unknown, !working.contains(invitation.id), !invitation.isDeclined else { return false }
        working.insert(invitation.id)
        problems[invitation.id] = nil
        defer { working.remove(invitation.id) }
        do {
            try await api.decline(invitation.id, reason: reason)
            guard isMine else { return false }
            if case .loaded(var list) = state, let index = list.firstIndex(where: { $0.id == invitation.id }) {
                let old = list[index]
                list[index] = Invitation(id: old.id, createdAt: old.createdAt, declinedAt: .now, declineReason: reason, listing: old.listing)
                state = .loaded(list)
            }
            return true
        } catch is CancellationError {
            return false
        } catch {
            guard isMine else { return false }
            problems[invitation.id] = session.user == nil || error.code == .unauthorized
                ? "You've been signed out. Log in, then try again." : error.userMessage
            return false
        }
    }
}
