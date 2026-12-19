import Foundation
import ProductExitKit

public enum ServiceRequestStatus: String, CaseIterable, Identifiable, ServerEnum {
    case requested, delivered, cancelled, unknown
    case inProgress = "in_progress"
    /// The web's filters.
    public static var allCases: [ServiceRequestStatus] { [.requested, .inProgress, .delivered] }
    public var id: Self { self }
    public var title: String {
        switch self {
        case .requested: "Requested"
        case .inProgress: "In progress"
        case .delivered: "Delivered"
        case .cancelled: "Cancelled"
        case .unknown: "Unknown"
        }
    }
}

/// A buyer's paid, assisted due-diligence review.
public struct ServiceRequest: Decodable, Equatable, Identifiable, Sendable {
    public let id: String
    public let status: ServiceRequestStatus
    public let assigneeId: String?
    public let sellerConsentedAt: Date?
    public let createdAt: Date
    public let notes: String
    public let buyerName: String
    public let assigneeName: String
    public let dealNumber: Int

    public var reference: String { "SLB-\(dealNumber)" }
}

public enum DueDiligenceAPI {
    public static func list(_ client: APIClient, status: ServiceRequestStatus?) async throws -> [ServiceRequest] {
        try await client.get("/api/v1/admin/service-requests", query: .present(("status", status?.rawValue)), as: Items<ServiceRequest>.self).items
    }
}
