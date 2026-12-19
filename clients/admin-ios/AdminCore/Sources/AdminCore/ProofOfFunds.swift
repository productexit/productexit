import Foundation
import ProductExitKit

public enum ProofStatus: String, ServerEnum { case pending, verified, rejected, expired, unknown }

public enum ProofTier: String, CaseIterable, Identifiable, ServerEnum {
    case none = ""
    case under50k = "under_50k", from50kTo250k = "50k_250k", from250kTo1m = "250k_1m", over1m = "1m_plus"
    case unknown

    /// The ones staff can set.
    public static var allCases: [ProofTier] { [.under50k, .from50kTo250k, .from250kTo1m, .over1m] }
    public var id: Self { self }
    public var label: String {
        switch self {
        case .none: "None"
        case .under50k: "Under $50k"
        case .from50kTo250k: "$50k–$250k"
        case .from250kTo1m: "$250k–$1m"
        case .over1m: "$1m+"
        case .unknown: "Unknown"
        }
    }
}

public struct ProofOfFunds: Decodable, Equatable, Identifiable, Sendable {
    public enum Method: String, ServerEnum { case document, plaid, unknown }

    public let id: String
    public let userId: String
    public let displayName: String
    public let email: String
    public let method: Method
    public let status: ProofStatus
    public let tier: ProofTier
    public let rejectionReason: String
    public let filename: String
    public let hasDocument: Bool
    public let createdAt: Date
    public let expiresAt: Date?
}

public enum ProofsAPI {
    public static func document(_ client: APIClient, id: String) async throws -> Data {
        try await client.data(.get, "/api/v1/admin/proof-of-funds/\(id)/document")
    }

    public static func verify(_ client: APIClient, id: String, tier: ProofTier) async throws {
        try await client.send(.post, "/api/v1/admin/proof-of-funds/\(id)/review", body: ["decision": "verified", "tier": tier.rawValue])
    }

    public static func reject(_ client: APIClient, id: String, reason: String) async throws {
        try await client.send(.post, "/api/v1/admin/proof-of-funds/\(id)/review", body: ["decision": "rejected", "reason": reason])
    }

    public static func list(_ client: APIClient, status: ProofStatus?) async throws -> [ProofOfFunds] {
        struct Answer: Decodable { let proofs: [ProofOfFunds] }
        return try await client.get("/api/v1/admin/proof-of-funds", query: .present(("status", status?.rawValue)), as: Answer.self).proofs
    }
}
