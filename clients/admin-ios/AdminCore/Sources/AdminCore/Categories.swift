import Foundation
import ProductExitKit

/// A category's landing page. Its intro is used in search results too.
public struct CategoryPage: Decodable, Equatable, Identifiable, Sendable {
    public static let introLimit = 1200

    public let category: String
    public let label: String
    public let intro: String
    public let listings: Int
    public var id: String { category }

    public static func isValid(intro: String) -> Bool { (1...introLimit).contains(intro.trimmingSpaces.utf16.count) }
}

public enum CategoriesAPI {
    /// The public list is what the admin edits.
    public static func list(_ client: APIClient) async throws -> [CategoryPage] {
        struct Answer: Decodable { let categories: [CategoryPage] }
        return try await client.get("/api/v1/categories", as: Answer.self).categories
    }

    public static func save(_ client: APIClient, category: String, intro: String) async throws {
        try await client.send(.put, "/api/v1/admin/categories/\(category)", body: ["intro": intro.trimmingSpaces])
    }
}
