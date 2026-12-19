import Foundation
import ProductExitKit

public enum DisputeStatus: String, ServerEnum { case open, resolved, unknown }

public enum DisputeOutcome: String, ServerEnum {
    case resume, cancel, unknown
    case referToEscrow = "refer_to_escrow"

    public var label: String {
        switch self {
        case .resume: "Resume the deal"
        case .cancel: "Cancel the deal"
        case .referToEscrow: "Refer to Escrow.com"
        case .unknown: "Unknown"
        }
    }
}

public struct Party: Decodable, Equatable, Sendable, Identifiable {
    public let id: String
    public let displayName: String
}

/// A row of `GET /admin/disputes`.
public struct Dispute: Decodable, Equatable, Identifiable, Sendable {
    public let id: String
    public let dealReference: String
    public let listingId: String
    public let listingName: String
    public let buyer: Party
    public let seller: Party
    public let amountCents: Int64
    public let currency: String
    public let dealStatus: String
    public let statusBeforeDispute: String?
    public let reason: String
    public let openedByName: String
    public let status: DisputeStatus
    public let outcome: DisputeOutcome?
    public let resolutionNote: String
    public let createdAt: Date
    public let resolvedAt: Date?
    public let escrowStatus: String?

    public var amount: Money { Money(cents: amountCents, currency: currency) }

    /// Open for two days or more.
    public func isOverdue(now: Date = .now) -> Bool { status == .open && now.timeIntervalSince(createdAt) >= 48 * 3600 }
}

public enum DisputesAPI {
    public static func page(_ client: APIClient, status: DisputeStatus?, cursor: String?) async throws -> StaffPage<Dispute> {
        struct Answer: Decodable { let disputes: [Dispute]; let nextCursor: String }
        let answer: Answer = try await client.get("/api/v1/admin/disputes", query: .present(("status", status?.rawValue), ("cursor", cursor)))
        return StaffPage(items: answer.disputes, next: answer.nextCursor.isEmpty ? nil : answer.nextCursor)
    }
}
