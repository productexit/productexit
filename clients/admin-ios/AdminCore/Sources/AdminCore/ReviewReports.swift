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
    public static func list(_ client: APIClient, status: ReportStatus) async throws -> [ReportedReview] {
        struct Answer: Decodable { let reviews: [ReportedReview] }
        return try await client.get("/api/v1/admin/review-reports", query: .present(("status", status.rawValue)), as: Answer.self).reviews
    }
}
