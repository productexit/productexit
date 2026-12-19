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

public enum ManagedSalesAPI {
    public static func leads(_ client: APIClient, status: LeadStatus?) async throws -> [ManagedLead] {
        try await client.get("/api/v1/admin/leads", query: .present(("status", status?.rawValue)), as: Items<ManagedLead>.self).items
    }
}

struct Items<Item: Decodable>: Decodable { let items: [Item] }
