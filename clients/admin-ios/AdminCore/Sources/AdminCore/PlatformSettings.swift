import Foundation
import ProductExitKit

/// Bids and offers at or above this need a verified identity. In US dollars; 0 turns the check off.
public struct IdentityThreshold: Decodable, Equatable, Sendable {
    let amountCents: Int64

    public var text: String { amountCents == 0 ? "Off" : Money(cents: amountCents, currency: "USD").formatted(trimZeroFraction: true) }
    public var dollars: String { String(amountCents / 100) }

    /// Whole dollars, up to the server's $100,000,000.
    public static func cents(from text: String) -> Int64? {
        FormParsing.wholeNumber(text).flatMap { $0 <= 100_000_000 ? Int64($0) * 100 : nil }
    }
}

/// Whether social channels can be listed.
public struct ChannelListings: Decodable, Equatable, Sendable {
    public let enabled: Bool
}

public enum SettingsAPI {
    private static let path = "/api/v1/admin/settings/identity-threshold"
    private static let channelsPath = "/api/v1/admin/settings/channel-listings"
    public static func identityThreshold(_ client: APIClient) async throws -> IdentityThreshold { try await client.get(path) }
    public static func setIdentityThreshold(_ client: APIClient, cents: Int64) async throws { try await client.send(.put, path, body: ["amountCents": cents]) }
    public static func channelListings(_ client: APIClient) async throws -> ChannelListings { try await client.get(channelsPath) }
    public static func setChannelListings(_ client: APIClient, enabled: Bool) async throws { try await client.send(.put, channelsPath, body: ["enabled": enabled]) }
}
