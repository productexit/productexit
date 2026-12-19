import Foundation
import ProductExitKit

/// An account, as `GET /api/v1/admin/users` shows it. Admins only.
public struct StaffUser: Decodable, Equatable, Identifiable, Sendable {
    public let id: String
    public let email: String
    public let displayName: String
    public let platformRole: PlatformRole
    public let kycStatus: KYCStatus
    public let suspendedAt: Date?
    public let createdAt: Date

    public var isSuspended: Bool { suspendedAt != nil }
}

public enum StaffUsersAPI {
    public static let pageSize = 50

    /// - Parameter cursor: an offset.
    public static func page(_ client: APIClient, text: String, cursor: String?) async throws -> StaffPage<StaffUser> {
        struct Answer: Decodable { let users: [StaffUser]; let total: Int }
        let offset = cursor.flatMap { Int($0) } ?? 0
        var query = [
            URLQueryItem(name: "limit", value: String(pageSize)), URLQueryItem(name: "offset", value: String(offset)),
        ]
        if !text.isEmpty { query.append(URLQueryItem(name: "q", value: text)) }
        let answer: Answer = try await client.get("/api/v1/admin/users", query: query)
        let next = offset + answer.users.count
        let isLast = answer.users.isEmpty || next >= answer.total
        return StaffPage(items: answer.users, next: isLast ? nil : String(next), total: answer.total)
    }
}
