import Foundation
import ProductExitKit

public enum WeeklyEmailKind: String, Decodable, Equatable, Hashable, Sendable {
    case digest = "weekly_digest"
    case reports = "listing_weekly_report"
    case unknown

    public init(from decoder: any Decoder) throws {
        self = Self(rawValue: try decoder.singleValueContainer().decode(String.self)) ?? .unknown
    }

    public var title: String {
        switch self {
        case .digest: "Weekly digest"
        case .reports: "Seller reports"
        case .unknown: "Another email"
        }
    }
}

/// One weekly email and when it goes out by itself.
public struct WeeklyEmail: Decodable, Equatable, Identifiable, Sendable {
    public static let weekdays = ["Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"]

    public let kind: WeeklyEmailKind
    public let enabled: Bool
    /// 0 is Sunday.
    public let weekday: Int
    /// In UTC for the digest, in each seller's time zone for reports.
    public let hour: Int
    public let recipients: Int
    public var id: WeeklyEmailKind { kind }

    public var time: String {
        guard enabled, Self.weekdays.indices.contains(weekday) else { return "Off" }
        return "\(Self.weekdays[weekday])s at \(Self.hourLabel(hour)) \(kind == .digest ? "UTC" : "seller’s time")"
    }

    /// 14 is "2:00 PM".
    public static func hourLabel(_ hour: Int) -> String { "\(hour % 12 == 0 ? 12 : hour % 12):00 \(hour < 12 ? "AM" : "PM")" }
}

/// One send that was queued for a set time.
public struct ScheduledEmail: Decodable, Equatable, Identifiable, Sendable {
    public let id: String
    public let kind: WeeklyEmailKind
    public let sendAt: Date
    public let status: String
    public let recipients: Int
    /// Why nothing, or not everything, was sent.
    public let note: String

    public var canCancel: Bool { status == "scheduled" }

    public var result: String {
        switch status {
        case "scheduled": "Queued"
        case "sent": recipients == 0 ? "Nothing sent" : "Sent, \(recipients.formatted()) \(recipients == 1 ? "email" : "emails")"
        case "missed": "Missed"
        case "cancelled": "Cancelled"
        default: status
        }
    }
}

public struct WeeklyEmails: Decodable, Equatable, Sendable {
    public let emails: [WeeklyEmail]
    public let sends: [ScheduledEmail]
}

public enum WeeklyEmailsAPI {
    private static let path = "/api/v1/admin/weekly-emails"

    public static func overview(_ client: APIClient) async throws -> WeeklyEmails { try await client.get(path) }

    public static func setSchedule(_ client: APIClient, _ kind: WeeklyEmailKind, enabled: Bool, weekday: Int, hour: Int) async throws {
        struct Body: Encodable { let enabled: Bool, weekday: Int, hour: Int }
        try await client.send(.put, "\(path)/\(kind.rawValue)/schedule", body: Body(enabled: enabled, weekday: weekday, hour: hour))
    }

    public static func queue(_ client: APIClient, _ kind: WeeklyEmailKind, at sendAt: Date) async throws {
        struct Body: Encodable { let sendAt: Date }
        try await client.send(.post, "\(path)/\(kind.rawValue)/sends", body: Body(sendAt: sendAt))
    }

    /// Emails the signed-in person what would go out now.
    /// - Returns: where it went.
    public static func sendTest(_ client: APIClient, _ kind: WeeklyEmailKind) async throws -> String {
        struct Answer: Decodable { let sentTo: String, sample: Bool }
        let answer = try await client.post("\(path)/\(kind.rawValue)/test", as: Answer.self)
        return "Test sent to \(answer.sentTo)\(answer.sample ? ", with sample data because there is nothing to show yet" : "")."
    }

    public static func cancel(_ client: APIClient, id: String) async throws { try await client.send(.delete, "\(path)/sends/\(id)") }
}
