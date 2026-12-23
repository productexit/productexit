import Foundation
import ProductExitKit

public enum ListingStage: String, ServerEnum {
    case preRevenue = "pre_revenue", postRevenue = "post_revenue", unknown

    /// Nil for a value this app doesn't know.
    public var label: String? {
        switch self {
        case .preRevenue: "Pre-revenue"
        case .postRevenue: "Post-revenue"
        case .unknown: nil
        }
    }
}

/// The API's `ListingSummary`: one marketplace card. Only the fields this app uses, so a change to another
/// doesn't break an app already installed. The server has already removed whatever an NDA hides.
public struct Listing: Decodable, Hashable, Sendable, Identifiable {
    public let id: String
    public let name: String
    /// A path on the API host. Empty when there is no logo, or the NDA hides it.
    public let logoUrl: String
    public let tagline: String
    public let category: String
    public let stage: ListingStage
    public let techStack: [String]
    /// The fixed price, or the auction's starting bid.
    public let askingPriceCents: Int64
    public let auction: Auction?
    public let currency: String
    /// Approximate, and only when the request named a currency. For an auction, the current bid.
    public let displayPriceCents: Int64?
    public let displayCurrency: String?
    public let ageMonths: Int
    /// Null when there is no revenue, or the NDA hides it.
    public let mrrCents: Int64?
    public let payingCustomers: Int?
    public let traction: [TractionSignal]
    public let revenueVerified: Bool
    public let codeScanPassed: Bool
    public let domainUnverified: Bool
    public let ndaRequired: Bool
    public let earlyAccess: Bool
    private let featured: Bool?
    private let assetType: AssetType?
    /// Set only for a social channel.
    public let channel: ListingChannel?

    /// What is being sold. Unknown from a server that doesn't say.
    public var type: AssetType { assetType ?? .unknown }

    /// A paid placement: true only in the featured strip, which the card labels.
    public var isFeatured: Bool { featured == true }
}

public struct Auction: Decodable, Hashable, Sendable {
    public let startingBidCents: Int64
    public let currentBidCents: Int64?
    public let bidCount: Int
    public let endsAt: Date?
    public let reserveMet: Bool
}

public struct TractionSignal: Decodable, Hashable, Sendable {
    public let label: String
    public let value: Int64
}

public struct ListingPage: Decodable, Sendable {
    public let listings: [Listing]
    /// How many match, on every page together.
    public let total: Int

    public init(listings: [Listing], total: Int) {
        self.listings = listings
        self.total = total
    }
}
