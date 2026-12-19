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

/// What to do about a reported message.
public enum MessageDecision: Sendable {
    case dismiss
    case removeMessage
    /// Removes the message too. The sender sees the reason word for word.
    case suspendSender(reason: String)
}

public enum MessageReportsAPI {
    /// Open or closed.
    public static func find(_ client: APIClient, id: String) async throws -> ReportedMessage {
        for status in ReportStatus.allCases {
            if let report = try await list(client, status: status).first(where: { $0.id == id }) { return report }
        }
        throw APIError.gone("This report is no longer listed.")
    }

    public static func resolve(_ client: APIClient, id: String, _ decision: MessageDecision) async throws {
        let body = switch decision {
        case .dismiss: ["action": "dismiss", "reason": ""]
        case .removeMessage: ["action": "remove_message", "reason": ""]
        case .suspendSender(let reason): ["action": "suspend_sender", "reason": reason]
        }
        try await client.send(.post, "/api/v1/admin/message-reports/\(id)/resolve", body: body)
    }

    public static func list(_ client: APIClient, status: ReportStatus) async throws -> [ReportedMessage] {
        struct Answer: Decodable { let reports: [ReportedMessage] }
        return try await client.get("/api/v1/admin/message-reports", query: .present(("status", status.rawValue)), as: Answer.self).reports
    }
}
