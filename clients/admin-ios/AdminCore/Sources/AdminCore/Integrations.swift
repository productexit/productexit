import Foundation
import ProductExitKit

public struct IntegrationSetting: Decodable, Equatable, Identifiable, Sendable {
    public enum Source: String, ServerEnum {
        case database, environment, unset, unknown
        public var label: String {
            switch self {
            case .database: "Saved here"
            case .environment: "From environment"
            case .unset, .unknown: "Not set"
            }
        }
    }

    public let key: String
    public let label: String
    public let help: String
    /// Its value never comes back from the server, only a hint.
    public let secret: Bool
    public let source: Source
    public let set: Bool
    let value: String
    public let hint: String
    public var id: String { key }
}

public struct IntegrationGroup: Decodable, Equatable, Identifiable, Sendable {
    public let id: String
    public let label: String
    public let help: String
    public let settings: [IntegrationSetting]
}

public struct IntegrationList: Decodable, Equatable, Sendable {
    public let groups: [IntegrationGroup]
    /// False when saved credentials are encrypted with the login secret.
    public let storageKeyDedicated: Bool
}

/// What has been typed over a group's settings. Never printed: it holds credentials.
public struct IntegrationEdits: Equatable, Sendable {
    private let original: [String: String]
    private var edits: [String: String] = [:]
    private var cleared: Set<String> = []

    public init(_ group: IntegrationGroup) {
        original = Dictionary(group.settings.map { ($0.key, $0.secret ? "" : $0.value) }, uniquingKeysWith: { $1 })
    }

    public subscript(key: String) -> String {
        get { edits[key] ?? original[key] ?? "" }
        set { edits[key] = newValue == original[key] ? nil : newValue }
    }

    public func isCleared(_ key: String) -> Bool { cleared.contains(key) }

    /// Removes the saved value, or keeps it after all.
    public mutating func toggleCleared(_ key: String) {
        edits[key] = nil
        if cleared.remove(key) == nil { cleared.insert(key) }
    }

    public var isEmpty: Bool { edits.isEmpty && cleared.isEmpty }
    /// An empty value removes the saved one.
    public var values: [String: String] { edits.merging(cleared.map { ($0, "") }) { $1 } }
}

extension IntegrationEdits: CustomStringConvertible, CustomDebugStringConvertible, CustomReflectable {
    public var description: String { "IntegrationEdits(\(values.keys.sorted().joined(separator: ", ")))" }
    public var debugDescription: String { description }
    public var customMirror: Mirror { Mirror(self, children: [:]) }
}

/// The Marketing API account boosts run from. The server caches it for five minutes.
public struct MetaAdsConnection: Decodable, Equatable, Sendable {
    public let configured: Bool
    public let missing: [String]
    public let ok: Bool
    public let error: String
    public let accountId: String
    public let accountStatus: String
    let active: Bool
    public let currency: String
    let amountSpentCents: Int64
    let spendCapCents: Int64?
    let remainingCents: Int64?
    public let checkedAt: Date?
    public let throttledUntil: Date?

    public var isHealthy: Bool { configured && ok && active }
    public var headline: String {
        if !configured { return "Not connected: boosts are run by hand in Ads Manager." }
        if !ok { return "Connection failing: boosts are not launched or synced." }
        if !active { return "Ad account \(accountStatus): boosts can't run." }
        return "Connected: approved boosts are launched and synced through the Marketing API."
    }

    private func money(_ cents: Int64) -> String { Money(cents: cents, currency: currency).formatted(trimZeroFraction: true) }
    public var spent: String { money(amountSpentCents) }
    public var limit: String {
        guard let spendCapCents, let remainingCents else { return "No account spending limit is set. Set one in Business Manager." }
        return "Spending limit \(money(spendCapCents)), \(money(remainingCents)) left"
    }
}

public enum IntegrationsAPI {
    private static let path = "/api/v1/admin/integrations"

    public static func list(_ client: APIClient) async throws -> IntegrationList { try await client.get(path) }
    /// Applies within seconds, with no restart.
    public static func save(_ client: APIClient, _ edits: IntegrationEdits) async throws { try await client.send(.put, path, body: ["values": edits.values]) }
    public static func metaAds(_ client: APIClient) async throws -> MetaAdsConnection { try await client.get(path + "/meta-ads") }
}
