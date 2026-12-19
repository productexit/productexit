import Foundation
import ProductExitKit

/// Someone the person signed in has blocked.
public struct BlockedPerson: Decodable, Equatable, Identifiable, Sendable {
    public let userId: String
    public let displayName: String
    /// Empty when there is no photo.
    public let avatarUrl: String
    /// When they were blocked.
    public let createdAt: Date

    public var id: String { userId }
}

/// Who the person signed in has blocked. The server never says who has blocked them.
public struct BlocksAPI: Sendable {
    private let client: APIClient

    public init(client: APIClient) { self.client = client }

    /// Newest first.
    public func list() async throws -> [BlockedPerson] {
        struct Answer: Decodable { let blocks: [BlockedPerson] }
        let answer: Answer = try await client.get("/api/v1/me/blocks")
        return answer.blocks
    }

    /// Doing it twice does no harm. The same goes for `unblock`.
    public func block(_ userID: String) async throws { try await client.send(.put, "/api/v1/me/blocks/\(userID)") }

    public func unblock(_ userID: String) async throws { try await client.send(.delete, "/api/v1/me/blocks/\(userID)") }
}
