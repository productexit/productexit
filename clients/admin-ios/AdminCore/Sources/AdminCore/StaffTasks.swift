import Foundation
import ProductExitKit

public enum StaffTaskKind: String, ServerEnum {
    case reviewCall = "review_call"
    case boostPause = "boost_pause", boostResume = "boost_resume", boostStop = "boost_stop", boostRefund = "boost_refund"
    case boostLaunchFailed = "boost_launch_failed", boostMetaRejected = "boost_meta_rejected", boostReview = "boost_review"
    case escrowMismatch = "escrow_mismatch", paymentDispute = "payment_dispute"
    case unknown

    public var label: String {
        switch self {
        case .reviewCall: "Review call"
        case .boostPause: "Pause the campaign"
        case .boostResume: "Resume the campaign"
        case .boostStop: "Stop the campaign"
        case .boostRefund: "Refund in Stripe"
        case .boostLaunchFailed: "Fix the Meta launch"
        case .boostMetaRejected: "Meta rejected the ad"
        case .boostReview: "Review the new ad"
        case .escrowMismatch: "Check the Escrow.com transaction"
        case .paymentDispute: "Answer the payment dispute"
        case .unknown: "Staff task"
        }
    }
}

/// Something staff still owe a seller.
public struct StaffTask: Decodable, Equatable, Identifiable, Sendable {
    public enum Status: String, ServerEnum { case open, done, unknown }

    public let id: String
    public let kind: StaffTaskKind
    public let boostId: String?
    public let detail: String
    /// Nil for an Escrow.com or payment problem, and for a boost paid for a product deleted before the payment arrived.
    public let listingId: String?
    public let listingName: String
    public let sellerId: String
    public let sellerName: String
    public let sellerEmail: String
    public let status: Status
    public let note: String
    public let createdAt: Date
    public let completedAt: Date?
}

public enum StaffTasksAPI {
    public static func complete(_ client: APIClient, id: String, note: String) async throws {
        try await client.send(.post, "/api/v1/admin/billing/tasks/\(id)/complete", body: ["note": note])
    }

    static func open(_ client: APIClient) async throws -> [StaffTask] {
        struct Answer: Decodable { let tasks: [StaffTask] }
        return try await client.get("/api/v1/admin/billing/report", query: .present(("days", "30")), as: Answer.self).tasks.filter { $0.status == .open }
    }
}
