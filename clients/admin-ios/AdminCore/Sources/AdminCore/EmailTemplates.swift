import Foundation
import ProductExitKit

/// An email people receive. Its placeholders are filled in when it is sent.
public struct EmailTemplate: Decodable, Equatable, Identifiable, Sendable {
    public struct Variable: Decodable, Equatable, Identifiable, Sendable {
        let name: String
        public let help: String
        public var id: String { name }
        public var placeholder: String { "{{.\(name)}}" }
    }

    public let key: String
    public let name: String
    public let description: String
    public let variables: [Variable]
    public let subject: String
    public let body: String
    public let customized: Bool
    public let updatedAt: Date?
    public var id: String { key }
}

public struct EmailTemplates: Decodable, Equatable, Sendable {
    public let templates: [EmailTemplate]
    public let emailConfigured: Bool
}

public struct EmailPreview: Decodable, Equatable, Sendable {
    public let subject: String
    public let body: String
}

public struct EmailDelivery: Decodable, Equatable, Identifiable, Sendable {
    public enum Status: String, ServerEnum {
        case pending, sent, failed, skipped, unknown
        public var label: String { self == .pending ? "Queued" : rawValue.capitalized }
    }

    public let id: String
    public let templateKey: String
    public let recipient: String
    public let status: Status
    public let attempts: Int
    public let lastError: String
    public let sentAt: Date?
    public let createdAt: Date
}

public enum EmailRequeue: Encodable, Sendable {
    case one(String)
    /// From the last seven days.
    case allFailed(template: String)

    private enum CodingKeys: CodingKey { case ids, template }
    public func encode(to encoder: any Encoder) throws {
        var box = encoder.container(keyedBy: CodingKeys.self)
        switch self {
        case .one(let id): try box.encode([id], forKey: .ids)
        case .allFailed(let template): try box.encode(template, forKey: .template)
        }
    }
}

public enum EmailsAPI {
    private static let path = "/api/v1/admin/email-templates"
    private static let deliveriesPath = "/api/v1/admin/email-deliveries"

    public static func templates(_ client: APIClient) async throws -> EmailTemplates { try await client.get(path) }

    /// Applies to the next email sent.
    public static func save(_ client: APIClient, key: String, subject: String, body: String) async throws {
        try await client.send(.put, "\(path)/\(key)", body: ["subject": subject, "body": body])
    }

    /// Back to the built-in text.
    public static func reset(_ client: APIClient, key: String) async throws { try await client.send(.delete, "\(path)/\(key)") }

    /// With sample data.
    public static func preview(_ client: APIClient, key: String, subject: String, body: String) async throws -> EmailPreview {
        try await client.post("\(path)/\(key)/preview", body: ["subject": subject, "body": body])
    }

    /// - Returns: where it went: the signed-in person's own address.
    public static func sendTest(_ client: APIClient, key: String, subject: String, body: String) async throws -> String {
        struct Answer: Decodable { let sentTo: String }
        return try await client.post("\(path)/\(key)/test", body: ["subject": subject, "body": body], as: Answer.self).sentTo
    }

    /// The latest 100.
    public static func deliveries(_ client: APIClient, template: String?) async throws -> [EmailDelivery] {
        struct Answer: Decodable { let deliveries: [EmailDelivery] }
        return try await client.get(deliveriesPath, query: .present(("template", template)), as: Answer.self).deliveries
    }

    public static func requeue(_ client: APIClient, _ which: EmailRequeue) async throws -> String {
        struct Answer: Decodable { let requeued: Int }
        let count = try await client.post(deliveriesPath + "/requeue", body: which, as: Answer.self).requeued
        return count == 1 ? "1 email was requeued." : "\(count) emails were requeued."
    }
}

public enum TextInsertion {
    /// Puts `new` over `range`, which counts as a text view does.
    public static func insert(_ new: String, into text: String, at range: NSRange) -> (text: String, cursor: NSRange) {
        let old = text as NSString
        let start = min(max(range.location, 0), old.length)
        let safe = NSRange(location: start, length: min(max(range.length, 0), old.length - start))
        return (old.replacingCharacters(in: safe, with: new), NSRange(location: start + (new as NSString).length, length: 0))
    }
}
