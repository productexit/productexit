import Foundation
import ProductExitKit

public enum SocialNetwork: String, ServerEnum {
    case facebookPage = "facebook_page", x, unknown
    public var label: String {
        switch self {
        case .facebookPage: "Facebook Page"
        case .x: "X"
        case .unknown: "Another network"
        }
    }
}

public enum SocialPostStatus: String, CaseIterable, Identifiable, ServerEnum {
    case failed, pending, posted, deleted, skipped, unknown
    public static var allCases: [SocialPostStatus] { [.failed, .pending, .posted, .deleted, .skipped] }
    public var id: Self { self }
    /// For a filter.
    public var title: String {
        switch self {
        case .failed: "Failed"
        case .pending: "Waiting"
        case .posted: "Posted"
        case .deleted: "Taken down"
        case .skipped: "Not posted"
        case .unknown: "Other"
        }
    }
}

/// A new listing's post on one of Product Exit's own pages.
public struct SocialPost: Decodable, Equatable, Identifiable, Sendable {
    public let id: String
    public let listingId: String?
    let listingName: String
    public let listingStatus: String
    public let network: SocialNetwork
    public let status: SocialPostStatus
    public let url: String
    public let attempts: Int
    public let lastError: String
    public let postedAt: Date?
    let deleteRequestedAt: Date?
    public let deleteReason: String
    public let createdAt: Date
    let inDoubtAt: Date?

    public var name: String { listingName.isEmpty ? "Deleted listing" : listingName }

    public var statusLabel: String {
        switch status {
        case .pending: "Waiting to post"
        case .posted: deleteRequestedAt == nil ? "Posted" : "Being taken down"
        case .failed: deleteRequestedAt == nil ? "Failed" : "Take-down failed"
        case .deleted, .skipped, .unknown: status.title
        }
    }

    /// The last attempt ended without a clear answer, so it won't be posted again by itself.
    public var mayBeLive: Bool { inDoubtAt != nil && url.isEmpty }
    public var canRetry: Bool { status == .failed }
    public var canDelete: Bool {
        switch status {
        case .posted: deleteRequestedAt == nil
        case .pending: true
        case .failed: deleteRequestedAt == nil && url.isEmpty
        case .deleted, .skipped, .unknown: false
        }
    }
}

public struct SocialView: Decodable, Equatable, Sendable {
    struct Settings: Decodable, Equatable { let enabled: Bool, plans: [String] }
    public struct Network: Decodable, Equatable, Sendable {
        public let network: SocialNetwork
        let enabled: Bool, configured: Bool
        public var state: String { !configured ? "Credentials not set (skipped)" : enabled ? "Posting" : "Not enabled in the setting" }
    }

    let settings: Settings
    public let networks: [Network]
    public let posts: [SocialPost]

    public var summary: String {
        settings.enabled ? "Auto-posting is on for listings on \(settings.plans.isEmpty ? "every plan" : settings.plans.joined(separator: " and "))." : "Auto-posting is off."
    }
}

public enum SocialAPI {
    private static let path = "/api/v1/admin/social"

    public static func list(_ client: APIClient, status: SocialPostStatus?) async throws -> SocialView {
        try await client.get(path, query: .present(("status", status?.rawValue)))
    }

    public static func retry(_ client: APIClient, id: String) async throws { try await client.send(.post, "\(path)/\(id)/retry") }
    public static func delete(_ client: APIClient, id: String) async throws { try await client.send(.post, "\(path)/\(id)/delete") }
}
