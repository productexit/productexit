import Foundation
import ProductExitKit

/// Someone who asked the public calculator for a report. Its figures are in US dollars.
public struct ValuationLead: Decodable, Equatable, Identifiable, Sendable {
    struct Inputs: Decodable, Equatable { let mrrCents: Int64 }
    struct Result: Decodable, Equatable { let lowCents: Int64, highCents: Int64 }

    public let id: String
    public let email: String
    let inputs: Inputs
    let result: Result
    /// Only these people may be emailed about anything but the report.
    public let consentMarketing: Bool
    public let createdAt: Date
    public let convertedUserId: String?

    public var mrr: String { Self.dollars(inputs.mrrCents) }
    public var estimate: String { "\(Self.dollars(result.lowCents))–\(Self.dollars(result.highCents))" }

    private static func dollars(_ cents: Int64) -> String {
        Money(cents: (cents + 50) / 100 * 100, currency: "USD").formatted(trimZeroFraction: true)
    }
}

public enum ValuationLeadsAPI {
    private static let pageSize = 50

    /// - Parameter cursor: an offset.
    public static func page(_ client: APIClient, cursor: String?) async throws -> StaffPage<ValuationLead> {
        struct Answer: Decodable { let leads: [ValuationLead]; let total: Int }
        let offset = cursor.flatMap { Int($0) } ?? 0
        let answer: Answer = try await client.get("/api/v1/admin/valuation-leads", query: .present(("limit", "\(pageSize)"), ("offset", "\(offset)")))
        let next = offset + pageSize
        return StaffPage(items: answer.leads, next: next < answer.total ? String(next) : nil, total: answer.total)
    }
}
