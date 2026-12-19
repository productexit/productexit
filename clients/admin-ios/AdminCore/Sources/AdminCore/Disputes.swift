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

/// One dispute with the deal room beside it. The server logs every read.
public struct DisputeDetail: Decodable, Equatable, Sendable {
    public struct Deal: Decodable, Equatable, Sendable {
        public struct Escrow: Decodable, Equatable, Sendable {
            public let transactionId: String
            public let status: String
            public let buyerAgreed: Bool
            public let sellerAgreed: Bool
            public let url: String
        }

        public struct Agreement: Decodable, Equatable, Sendable {
            public let kind: AgreementKind
            public let buyerSignedAt: Date?
            public let sellerSignedAt: Date?
            public func label(supportDays: Int) -> String { kind.label(supportDays: supportDays) }
        }

        public struct Item: Decodable, Equatable, Identifiable, Sendable {
            public let id: String
            public let title: String
            public let sentAt: Date?
            public let confirmedAt: Date?
        }

        public let status: String
        public let currency: String
        public let supportDays: Int
        public let escrow: Escrow?
        public let agreements: [Agreement]
        public let items: [Item]
        public let activity: [DealActivity]
    }

    public struct PartyCheck: Decodable, Equatable, Sendable {
        public let id: String
        public let displayName: String
        public let kycStatus: String
        public let backgroundCheckStatus: String
    }

    public enum Visibility: String, ServerEnum { case `internal`, parties, unknown }

    public struct Note: Decodable, Equatable, Identifiable, Sendable {
        public let id: Int
        public let authorName: String
        public let body: String
        public let visibility: Visibility
        public let createdAt: Date
    }

    /// One party's copy of an executed document.
    public struct Document: Decodable, Equatable, Sendable {
        public let id: String
        public let title: String
        public let role: String
        public let status: String
        public let signedAt: Date
        public let filename: String
        public var isReady: Bool { status == "ready" }
    }

    /// The same fields the list shows.
    public let summary: Dispute
    public let deal: Deal
    public let notes: [Note]
    public let buyerCheck: PartyCheck
    public let sellerCheck: PartyCheck
    public let canResolve: Bool
    /// Money is, or may be, held by Escrow.com.
    public let funded: Bool
    public let documents: [Document]

    private enum CodingKeys: CodingKey { case deal, notes, buyerCheck, sellerCheck, canResolve, funded, documents }

    public init(from decoder: any Decoder) throws {
        summary = try Dispute(from: decoder)
        let box = try decoder.container(keyedBy: CodingKeys.self)
        deal = try box.decode(Deal.self, forKey: .deal)
        notes = try box.decode([Note].self, forKey: .notes)
        buyerCheck = try box.decode(PartyCheck.self, forKey: .buyerCheck)
        sellerCheck = try box.decode(PartyCheck.self, forKey: .sellerCheck)
        canResolve = try box.decode(Bool.self, forKey: .canResolve)
        funded = try box.decode(Bool.self, forKey: .funded)
        documents = try box.decode([Document].self, forKey: .documents)
    }
}

/// The ways a dispute may end.
public struct ResolveOptions: Sendable {
    public let allowed: [DisputeOutcome]
    public let initial: DisputeOutcome
    /// Closing the dispute changes nothing else, so there is no outcome to pick.
    public let dealHasEnded: Bool

    public init(_ dispute: DisputeDetail) {
        allowed = dispute.funded ? [.resume, .referToEscrow] : [.resume, .cancel]
        initial = dispute.funded ? .referToEscrow : .resume
        dealHasEnded = DealStatus.hasEnded(dispute.summary.dealStatus)
    }
}

public enum DisputesAPI {
    public static func detail(_ client: APIClient, id: String) async throws -> DisputeDetail {
        struct Answer: Decodable { let dispute: DisputeDetail }
        return try await client.get("/api/v1/admin/disputes/\(id)", as: Answer.self).dispute
    }

    public static func addNote(_ client: APIClient, id: String, body: String, visibility: DisputeDetail.Visibility) async throws {
        try await client.send(.post, "/api/v1/admin/disputes/\(id)/notes", body: ["body": body, "visibility": visibility.rawValue])
    }

    public static func resolve(_ client: APIClient, id: String, outcome: DisputeOutcome, note: String) async throws {
        try await client.send(.post, "/api/v1/admin/disputes/\(id)/resolve", body: ["outcome": outcome.rawValue, "note": note])
    }

    /// A signed PDF. Each download is written to the audit log.
    public static func document(_ client: APIClient, disputeID: String, documentID: String, party: String) async throws -> Data {
        try await client.data(.get, "/api/v1/admin/disputes/\(disputeID)/documents/\(documentID)", query: .present(("party", party)))
    }

    public static func page(_ client: APIClient, status: DisputeStatus?, cursor: String?) async throws -> StaffPage<Dispute> {
        struct Answer: Decodable { let disputes: [Dispute]; let nextCursor: String }
        let answer: Answer = try await client.get("/api/v1/admin/disputes", query: .present(("status", status?.rawValue), ("cursor", cursor)))
        return StaffPage(items: answer.disputes, next: answer.nextCursor.isEmpty ? nil : answer.nextCursor)
    }
}
