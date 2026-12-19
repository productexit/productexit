import Foundation
import ProductExitKit

/// A review the person it is about reported.
public struct ReportedReview: Decodable, Equatable, Identifiable, Sendable {
    public struct Reply: Decodable, Equatable, Sendable { public let body: String }
    public struct Report: Decodable, Equatable, Sendable {
        public let reporterName: String
        public let reason: String
        public let createdAt: Date
    }

    public let id: String
    public let reviewerId: String
    public let reviewerName: String
    public let revieweeId: String
    public let revieweeName: String
    public let rating: Int
    public let communication: Int
    public let body: String
    public let createdAt: Date
    public let reply: Reply?
    public let hidden: Bool
    public let hiddenReason: String
    public let listingName: String
    public let status: ReportStatus
    public let reports: [Report]
}

public enum ReviewReportsAPI {
    /// Open or closed.
    public static func find(_ client: APIClient, id: String) async throws -> ReportedReview {
        for status in ReportStatus.allCases {
            if let report = try await list(client, status: status).first(where: { $0.id == id }) { return report }
        }
        throw APIError.gone("This report is no longer listed.")
    }

    public static func dismiss(_ client: APIClient, id: String) async throws {
        try await client.send(.post, "/api/v1/admin/reviews/\(id)/dismiss-reports")
    }

    public static func hide(_ client: APIClient, id: String, reason: String) async throws {
        try await client.send(.post, "/api/v1/admin/reviews/\(id)/hide", body: ["reason": reason])
    }

    public static func unhide(_ client: APIClient, id: String) async throws {
        try await client.send(.post, "/api/v1/admin/reviews/\(id)/unhide")
    }

    public static func list(_ client: APIClient, status: ReportStatus) async throws -> [ReportedReview] {
        struct Answer: Decodable { let reviews: [ReportedReview] }
        return try await client.get("/api/v1/admin/review-reports", query: .present(("status", status.rawValue)), as: Answer.self).reviews
    }
}
