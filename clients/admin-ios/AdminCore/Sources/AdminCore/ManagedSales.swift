import Foundation
import ProductExitKit

public enum LeadStatus: String, CaseIterable, Identifiable, ServerEnum {
    case new, contacted, won, closed, unknown
    public static var allCases: [LeadStatus] { [.new, .contacted, .won, .closed] }
    public var id: Self { self }
    public var title: String { rawValue.capitalized }
}

/// A seller's enquiry about a managed sale.
public struct ManagedLead: Decodable, Equatable, Identifiable, Sendable {
    public let id: String
    public let listingId: String
    public let productName: String
    public let sellerName: String
    public let sellerEmail: String
    public let askingPriceCents: Int64
    /// Empty once the listing is gone.
    public let currency: String
    public let message: String
    public let status: LeadStatus
    public let createdAt: Date

    public var name: String { productName.isEmpty ? "Listing" : productName }

    public var askingPrice: String {
        if currency.isEmpty {
            return Decimal(sign: .plus, exponent: -2, significand: Decimal(askingPriceCents)).formatted() + " (currency unknown)"
        }
        return Money(cents: askingPriceCents, currency: currency).formatted(trimZeroFraction: true)
    }
}

/// What a managed listing's broker sees: the seller's Studio and the buyer inquiries.
public struct BrokerView: Decodable, Equatable, Sendable {
    public struct Listing: Decodable, Equatable, Sendable {
        public let status: ListingStatus
        public let sellerName: String
        let askingPriceCents: Int64
        let currency: String
    }

    public struct Studio: Decodable, Equatable, Sendable {
        struct Step: Decodable, Equatable { let done: Bool, optional: Bool }
        public let name: String
        public let tagline: String
        public let stage: String
        let mrrCents: Int64?
        let readiness: [Step]
    }

    public struct Inquiry: Decodable, Equatable, Identifiable, Sendable {
        public struct Message: Decodable, Equatable, Sendable {
            public let senderName: String
            public let body: String
            public let createdAt: Date
        }

        public let conversationId: String
        public let buyerName: String
        public let lastMessageAt: Date
        public let messages: [Message]
        public var id: String { conversationId }
    }

    public let listing: Listing
    public let studio: Studio
    public let inquiries: [Inquiry]

    private enum CodingKeys: CodingKey { case listing, studio, inquiries }

    public init(from decoder: any Decoder) throws {
        let box = try decoder.container(keyedBy: CodingKeys.self)
        listing = try box.decode(Listing.self, forKey: .listing)
        studio = try box.decode(Studio.self, forKey: .studio)
        // Null, not an empty list, when nobody has written.
        inquiries = try box.decodeIfPresent([Inquiry].self, forKey: .inquiries) ?? []
    }

    public var askingPrice: Money { Money(cents: listing.askingPriceCents, currency: listing.currency) }
    public var mrr: Money? { studio.mrrCents.map { Money(cents: $0, currency: listing.currency) } }
    public var readinessText: String {
        let required = studio.readiness.filter { !$0.optional }
        return "\(required.count(where: \.done)) of \(required.count) required steps done"
    }
}

public enum ManagedSalesAPI {
    public static func setStatus(_ client: APIClient, id: String, _ status: LeadStatus) async throws {
        try await client.send(.post, "/api/v1/admin/leads/\(id)/status", body: ["status": status.rawValue])
    }

    /// - Parameters:
    ///   - feeBasisPoints: up to 1000. Nil uses the plan's fee.
    ///   - brokerID: a staff member who can read this listing's inquiries.
    public static func setTerms(_ client: APIClient, listingID: String, feeBasisPoints: Int?, brokerID: String?) async throws {
        struct Terms: Encodable {
            let feeBps: Int?, brokerId: String?
            enum CodingKeys: CodingKey { case feeBps, brokerId }
            // The server needs both, so an empty one is sent as null.
            func encode(to encoder: any Encoder) throws {
                var box = encoder.container(keyedBy: CodingKeys.self)
                try box.encode(feeBps, forKey: .feeBps)
                try box.encode(brokerId, forKey: .brokerId)
            }
        }
        try await client.send(.put, "/api/v1/admin/listings/\(listingID)/managed-terms", body: Terms(feeBps: feeBasisPoints, brokerId: brokerID))
    }

    /// Every view is logged.
    public static func brokerView(_ client: APIClient, listingID: String) async throws -> BrokerView {
        try await client.get("/api/v1/admin/managed-listings/\(listingID)")
    }

    public static func leads(_ client: APIClient, status: LeadStatus?) async throws -> [ManagedLead] {
        try await client.get("/api/v1/admin/leads", query: .present(("status", status?.rawValue)), as: Items<ManagedLead>.self).items
    }
}

struct Items<Item: Decodable>: Decodable { let items: [Item] }
