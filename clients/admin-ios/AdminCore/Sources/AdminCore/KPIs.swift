import Foundation
import ProductExitKit

public enum KPIWindow: String, CaseIterable, Identifiable, ServerEnum {
    case week = "7d", month = "30d", quarter = "90d", unknown
    public static var allCases: [KPIWindow] { [.week, .month, .quarter] }
    public var id: Self { self }
    public var title: String { "Last " + rawValue.replacingOccurrences(of: "d", with: " days") }
}

public struct KPIs: Decodable, Equatable, Sendable {
    public struct Users: Decodable, Equatable, Sendable { public let signups: Int, total: Int, verified: Int }
    public struct Count: Decodable, Equatable, Sendable { public let status: String, count: Int }
    public struct Total: Decodable, Equatable, Sendable {
        let currency: String
        public let count: Int
        let amountCents: Int64
        public var amount: Money { Money(cents: amountCents, currency: currency) }
    }
    public struct Outbox: Decodable, Equatable, Sendable {
        public let failed: Int
        public let pending: Int
        let oldestPendingSeconds: Int?
        public var oldest: String {
            switch oldestPendingSeconds {
            case nil: "None waiting"
            case let seconds? where seconds < 120: "\(seconds)s"
            case let seconds? where seconds < 7200: "\((seconds + 30) / 60) min"
            case let seconds?: "\((seconds + 1800) / 3600) h"
            }
        }
    }

    public let generatedAt: Date
    public let users: Users
    public let listingsByStatus: [Count]
    public let dealsByStatus: [Count]
    /// One per currency, never added together.
    public let gmv: [Total]
    public let escrowSecured: [Total]
    public let billingRevenue: [Total]
    public let successFees: [Total]
    public let outbox: Outbox

    public var verifiedShare: String {
        users.total == 0 ? "n/a" : "\((users.verified * 200 + users.total) / (users.total * 2))%"
    }
}

public enum KPIsAPI {
    public static func load(_ client: APIClient, window: KPIWindow) async throws -> KPIs {
        try await client.get("/api/v1/admin/kpis", query: .present(("window", window.rawValue)))
    }
}
