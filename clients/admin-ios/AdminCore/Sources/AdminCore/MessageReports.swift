import Foundation
import ProductExitKit

public enum ReportStatus: String, CaseIterable, Identifiable, ServerEnum {
    case open, closed, unknown
    public static var allCases: [ReportStatus] { [.open, .closed] }
    public var id: Self { self }
    public var title: String {
        switch self {
        case .open: "Open"
        case .closed: "Closed"
        case .unknown: "Unknown"
        }
    }
}

/// A reported inquiry message with the thread around it. One decision covers every report on it.
public struct ReportedMessage: Decodable, Equatable, Identifiable, Sendable {
    public struct Report: Decodable, Equatable, Sendable {
        public let reporterName: String
        public let reason: String
        public let details: String
        public let createdAt: Date
    }

    public struct Message: Decodable, Equatable, Identifiable, Sendable {
        public let id: String
        public let senderName: String
        public let body: String
        public let sentAt: Date
        public let reported: Bool
    }

    public let messageId: String
    public let listingName: String
    public let body: String
    public let removed: Bool
    public let sentAt: Date
    public let sender: Party
    public let senderSuspended: Bool
    public let status: ReportStatus
    public let reports: [Report]
    public let context: [Message]

    public var id: String { messageId }
}

public enum MessageReportsAPI {
    public static func list(_ client: APIClient, status: ReportStatus) async throws -> [ReportedMessage] {
        struct Answer: Decodable { let reports: [ReportedMessage] }
        return try await client.get("/api/v1/admin/message-reports", query: .present(("status", status.rawValue)), as: Answer.self).reports
    }
}
