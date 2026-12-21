import Foundation
import ProductExitKit

extension ListingsAPI {
    private struct Featured: Decodable { let listings: [Listing] }

    /// `GET /api/v1/listings/featured`: at most six paid placements, kept apart from the results, whose order
    /// featuring never changes. Without a category it is the homepage's strip.
    public func featured(category: String? = nil) async throws -> [Listing] {
        let query = category.map { [URLQueryItem(name: "category", value: $0)] } ?? []
        let answer: Featured = try await client.get("/api/v1/listings/featured", query: query)
        return answer.listings
    }
}

/// What the featured strip says, as on the website.
public enum FeaturedWording {
    public static let title = "Featured"
    public static let note = "Sellers pay to appear here. It doesn't change the order of the results."
}
