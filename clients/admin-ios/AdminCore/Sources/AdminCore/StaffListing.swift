import Foundation
import ProductExitKit

public enum ListingStatus: String, ServerEnum {
    case draft, published, ended, sold, withdrawn, removed, unknown
    case pendingReview = "pending_review"
    case underOffer = "under_offer"

    /// The web portal's names.
    public var label: String {
        switch self {
        case .draft: "Draft"
        case .pendingReview: "In review"
        case .published: "Live"
        case .underOffer: "Under offer"
        case .ended: "Auction ended"
        case .sold: "Sold"
        case .withdrawn: "Withdrawn"
        case .removed: "Removed"
        case .unknown: "Unknown"
        }
    }
}

public enum ListingType: String, ServerEnum {
    case fixedPrice = "fixed_price"
    case auction, unknown
}

/// A listing in any state, as `GET /api/v1/admin/listings` shows it.
public struct StaffListing: Decodable, Equatable, Identifiable, Sendable {
    public let id: String
    public let name: String
    public let sellerName: String
    public let status: ListingStatus
    public let listingType: ListingType
    public let askingPriceCents: Int64
    public let currency: String
    public let publishedAt: Date?
    public let submittedAt: Date?
    public let createdAt: Date
    public let offerCount: Int
    public let openFlags: Int

    public var price: Money { Money(cents: askingPriceCents, currency: currency) }

    /// The latest thing that happened to it.
    public var when: (label: String, date: Date) {
        if let publishedAt { return ("Published", publishedAt) }
        if let submittedAt { return ("Submitted", submittedAt) }
        return ("Created", createdAt)
    }
}

public enum StaffListingsAPI {
    public static func page(_ client: APIClient, text: String, cursor: String?) async throws -> StaffPage<StaffListing> {
        struct Answer: Decodable { let listings: [StaffListing]; let nextCursor: String }
        var query: [URLQueryItem] = []
        if !text.isEmpty { query.append(URLQueryItem(name: "q", value: text)) }
        if let cursor { query.append(URLQueryItem(name: "cursor", value: cursor)) }
        let answer: Answer = try await client.get("/api/v1/admin/listings", query: query)
        return StaffPage(items: answer.listings, next: answer.nextCursor.isEmpty ? nil : answer.nextCursor)
    }
}
