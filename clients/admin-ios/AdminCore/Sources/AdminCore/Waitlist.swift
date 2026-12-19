import Foundation
import ProductExitKit

public struct WaitlistState: Decodable, Equatable, Sendable {
    public let enabled: Bool
    public let count: Int
}

public enum WaitlistAPI {
    private static let path = "/api/v1/admin/waitlist"

    public static func status(_ client: APIClient) async throws -> WaitlistState { try await client.get(path) }

    public static func setEnabled(_ client: APIClient, _ isEnabled: Bool) async throws {
        try await client.send(.put, path, body: ["enabled": isEnabled])
    }

    public static func csv(_ client: APIClient) async throws -> Data { try await client.data(.get, path + "/export.csv") }
}
