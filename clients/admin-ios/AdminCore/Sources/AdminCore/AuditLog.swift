import Foundation
import ProductExitKit

/// Who changed what.
public struct AuditEntry: Decodable, Equatable, Identifiable, Hashable, Sendable {
    public let id: Int
    public let actorId: String?
    public let actorName: String
    public let action: String
    public let entity: String
    public let entityId: String
    let data: [String: JSONValue]
    public let createdAt: Date

    /// The screen for what it is about, when the app has one.
    public var route: AdminRoute? {
        guard UUID(uuidString: entityId) != nil else { return nil }
        return switch entity {
        case "user": .user(entityId)
        case "listing": .listing(entityId)
        case "boost": .boost(entityId)
        case "dispute": .dispute(entityId)
        default: nil
        }
    }

    /// One fact a line.
    public var dataText: String {
        data.sorted { $0.key < $1.key }.map { "\($0.key): \($0.value.string ?? $0.value.text)" }.joined(separator: "\n")
    }
}

public enum AuditAPI {
    public static func page(_ client: APIClient, filter: AuditFilter, cursor: String?) async throws -> StaffPage<AuditEntry> {
        struct Answer: Decodable { let entries: [AuditEntry]; let nextCursor: String }
        let answer: Answer = try await client.get("/api/v1/admin/audit", query: filter.query(cursor: cursor))
        return StaffPage(items: answer.entries, next: answer.nextCursor.isEmpty ? nil : answer.nextCursor)
    }
}
