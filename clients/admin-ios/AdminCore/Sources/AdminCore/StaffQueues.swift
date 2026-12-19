/// `GET /api/v1/admin/queues`: how much is waiting in each queue.
public struct StaffQueues: Decodable, Equatable, Sendable {
    public static let path = "/api/v1/admin/queues"

    public let pendingReview: Int
    public let openFlags: Int
    public let openDisputes: Int
    public let openReports: Int
    public let openReviewReports: Int
    public let boostsToReview: Int
    public let boostsNeedRefund: Int

    public subscript(queue: StaffQueue) -> Int {
        switch queue {
        case .pendingReview: pendingReview
        case .openFlags: openFlags
        case .openDisputes: openDisputes
        case .openReports: openReports
        case .openReviewReports: openReviewReports
        case .boostsToReview: boostsToReview
        case .boostsNeedRefund: boostsNeedRefund
        }
    }

    /// Queues with something in them, in the web portal's order.
    public var waiting: [StaffQueue] { StaffQueue.allCases.filter { self[$0] > 0 } }
    public var clear: [StaffQueue] { StaffQueue.allCases.filter { self[$0] <= 0 } }
    public var isAllClear: Bool { waiting.isEmpty }
}

/// In the order and with the names the web portal's home page uses.
public enum StaffQueue: CaseIterable, Identifiable, Sendable {
    case pendingReview, openFlags, openDisputes, openReports, openReviewReports, boostsToReview, boostsNeedRefund

    public var id: Self { self }

    public var title: String {
        switch self {
        case .pendingReview: "Listings to review"
        case .openFlags: "Flagged listings"
        case .openDisputes: "Open disputes"
        case .openReports: "Reported messages"
        case .openReviewReports: "Reported reviews"
        case .boostsToReview: "Boosts to review"
        case .boostsNeedRefund: "Boost refunds to issue"
        }
    }

    public var systemImage: String {
        switch self {
        case .pendingReview: "checklist"
        case .openFlags: "flag"
        case .openDisputes: "exclamationmark.bubble"
        case .openReports: "envelope.badge"
        case .openReviewReports: "star.bubble"
        case .boostsToReview: "megaphone"
        case .boostsNeedRefund: "arrow.uturn.backward.circle"
        }
    }
}
