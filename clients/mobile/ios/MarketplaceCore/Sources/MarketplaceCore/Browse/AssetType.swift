import Foundation
import ProductExitKit

/// The API's `AssetType`: what a listing sells, separate from its industry category.
public enum AssetType: String, ServerEnum {
    case webApp = "web_app"
    case mobileApp = "mobile_app"
    case browserExtension = "browser_extension"
    case api
    case company
    /// Only YouTube so far.
    case socialChannel = "social_channel"
    case other
    case unknown

    /// Every type the server has, in its order.
    static let all: [AssetType] = [.webApp, .mobileApp, .browserExtension, .api, .company, .socialChannel, .other]

    /// Nil for a value this app doesn't know.
    public var label: String? {
        switch self {
        case .webApp: "Web app"
        case .mobileApp: "Mobile app"
        case .browserExtension: "Browser extension"
        case .api: "API"
        case .company: "Company"
        case .socialChannel: "YouTube channel"
        case .other: "Other software"
        case .unknown: nil
        }
    }

    /// On a listing: nothing for a web app, which is what most are.
    var listingLabel: String? { self == .webApp ? nil : label }

    /// A type's name from its slug, as filters hold it: a saved search may name one this app doesn't know.
    public static func label(_ slug: String) -> String {
        AssetType(rawValue: slug)?.label ?? CategoryName.label(slug)
    }

    /// What can be filtered by.
    /// - Parameter channelListingsEnabled: from `GET /settings`. Nil from a server that has no types yet, whose search
    ///   would ignore the choice: nothing is offered.
    static func choices(channelListingsEnabled: Bool?) -> [AssetType] {
        guard let channelListingsEnabled else { return [] }
        return all.filter { $0 != .socialChannel || channelListingsEnabled }
    }
}

/// The API's `ListingChannel`: a social channel's facts, as its seller states them. Money is a monthly average in the
/// listing's currency. A null field is hidden by the NDA, or wasn't stated.
public struct ListingChannel: Decodable, Hashable, Sendable {
    public let channelUrl: String?
    public let niche: String
    public let subscribers: Int64?
    public let monthlyViews: Int64?
    /// In the YouTube Partner Program.
    public let monetized: Bool
    /// On a Brand Account, which is how a channel changes owner.
    public let brandAccount: Bool
    public let activeStrikes: Int
    public let contentNotes: String?
    public let monthlyRevenueCents: Int64?
    public let monthlyProfitCents: Int64?
    /// When staff checked the seller's revenue exports. Never to be called verified revenue.
    public let revenueReviewedAt: Date?
}

extension ListingsAPI {
    /// What the filters offer as types, from `GET /api/v1/settings`.
    public func assetTypes() async throws -> [AssetType] {
        struct Settings: Decodable { let channelListingsEnabled: Bool? }
        let settings: Settings = try await client.get("/api/v1/settings")
        return AssetType.choices(channelListingsEnabled: settings.channelListingsEnabled)
    }
}
