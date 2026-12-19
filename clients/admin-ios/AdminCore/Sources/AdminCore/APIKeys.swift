import Foundation
import ProductExitKit

/// A partner's key to the read-only listings API.
public struct PartnerAPIKey: Decodable, Equatable, Identifiable, Sendable {
    public let id: String
    public let name: String
    public let owner: String
    public let prefix: String
    /// Requests an hour.
    public let rateLimit: Int
    public let createdAt: Date
    public let lastUsedAt: Date?
    public let revokedAt: Date?
}

/// A new key. The server shows its secret once, so it is never printed or stored.
public struct IssuedAPIKey: Decodable, Equatable, Identifiable, Sendable {
    public let key: PartnerAPIKey
    public let secret: String
    public var id: String { key.id }
}

extension IssuedAPIKey: CustomStringConvertible, CustomDebugStringConvertible, CustomReflectable {
    public var description: String { "IssuedAPIKey(\(key.id))" }
    public var debugDescription: String { description }
    public var customMirror: Mirror { Mirror(self, children: ["id": key.id]) }
}

public enum APIKeysAPI {
    public static let rateLimits = 1...100_000
    private static let path = "/api/v1/admin/api-keys"

    public static func list(_ client: APIClient) async throws -> [PartnerAPIKey] {
        struct Answer: Decodable { let keys: [PartnerAPIKey] }
        return try await client.get(path, as: Answer.self).keys
    }

    public static func issue(_ client: APIClient, name: String, owner: String, rateLimit: Int) async throws -> IssuedAPIKey {
        struct Body: Encodable { let name: String, owner: String, rateLimit: Int }
        return try await client.post(path, body: Body(name: name, owner: owner, rateLimit: rateLimit))
    }

    public static func revoke(_ client: APIClient, id: String) async throws { try await client.send(.post, "\(path)/\(id)/revoke") }
}
