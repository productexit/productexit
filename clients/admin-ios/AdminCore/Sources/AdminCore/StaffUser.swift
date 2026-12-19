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

public struct UserFilter: Hashable, Sendable {
    public var role: PlatformRole?
    /// Nil for either.
    public var isSuspended: Bool?

    public init(role: PlatformRole? = nil, isSuspended: Bool? = nil) {
        self.role = role
        self.isSuspended = isSuspended
    }
}

public enum StaffUsersAPI {
    public static let pageSize = 50

    /// Everyone who could be given staff work, by name.
    public static func staff(_ client: APIClient) async throws -> [StaffUser] {
        async let admins = page(client, filter: UserFilter(role: .admin, isSuspended: false), text: "", cursor: nil)
        async let support = page(client, filter: UserFilter(role: .support, isSuspended: false), text: "", cursor: nil)
        return try await (admins.items + support.items).sorted { $0.displayName.localizedCompare($1.displayName) == .orderedAscending }
    }

    /// - Parameter cursor: an offset.
    public static func page(_ client: APIClient, filter: UserFilter = UserFilter(), text: String, cursor: String?) async throws -> StaffPage<StaffUser> {
        struct Answer: Decodable { let users: [StaffUser]; let total: Int }
        let offset = cursor.flatMap { Int($0) } ?? 0
        let answer: Answer = try await client.get("/api/v1/admin/users", query: .present(
            ("limit", String(pageSize)), ("offset", String(offset)), ("q", text), ("role", filter.role?.rawValue),
            ("status", filter.isSuspended.map { $0 ? "suspended" : "active" })
        ))
        let next = offset + answer.users.count
        let isLast = answer.users.isEmpty || next >= answer.total
        return StaffPage(items: answer.users, next: isLast ? nil : String(next), total: answer.total)
    }
}
