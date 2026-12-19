import Foundation
import ProductExitKit

public enum BoostStatus: String, ServerEnum {
    case approved, scheduled, running, paused, completed, cancelled, rejected, unknown
    case pendingApproval = "pending_approval", changesRequested = "changes_requested", needsRefund = "needs_refund"

    public var label: String {
        switch self {
        case .pendingApproval: "Waiting for approval"
        case .changesRequested: "Changes requested"
        case .approved: "Approved, waiting to launch"
        case .scheduled: "Scheduled"
        case .running: "Running"
        case .paused: "Paused"
        case .completed: "Completed"
        case .cancelled: "Cancelled"
        case .rejected: "Not approved"
        case .needsRefund: "Couldn't start"
        case .unknown: "Unknown"
        }
    }
}

/// A paid ad Product Exit runs for a listing, as the staff queue shows it.
public struct Boost: Decodable, Equatable, Identifiable, Sendable {
    public let id: String
    public let listingId: String
    public let listingName: String
    public let sellerName: String
    public let packageName: String
    public let status: BoostStatus
    public let pauseReason: String
    public let priceCents: Int64
    public let currency: String
    public let sellerApprovedAt: Date?
    public let staffApprovedAt: Date?
    public let startsAt: Date?
    public let endsAt: Date?
    public let refundCents: Int64
    public let refundIssuedCents: Int64
    public let refundFlaggedAt: Date?
    public let createdAt: Date

    public var name: String { listingName.isEmpty ? "Deleted listing" : listingName }
    public var price: Money { Money(cents: priceCents, currency: currency) }
    /// What is still owed, when anything is.
    public var refundOwed: Money? {
        refundFlaggedAt != nil && refundCents > refundIssuedCents ? Money(cents: refundCents - refundIssuedCents, currency: currency) : nil
    }
}

public enum BoostsAPI {
    public static func list(_ client: APIClient, tab: BoostTab) async throws -> [Boost] {
        struct Answer: Decodable { let boosts: [Boost] }
        return try await client.get("/api/v1/admin/boosts", query: .present(("tab", tab.rawValue)), as: Answer.self).boosts
    }
}
