import Foundation
import ProductExitKit

/// The API's `CategoryPage`: a category's name, the intro of its landing page and how many listings it has.
public struct CategoryPage: Decodable, Hashable, Sendable, Identifiable {
    /// The slug, as listings and filters name it.
    public let category: String
    public let label: String
    /// Plain text; a blank line starts a new paragraph.
    public let intro: String
    /// Published listings in the category.
    public let listings: Int

    public var id: String { category }

    public init(category: String, label: String, intro: String, listings: Int) {
        self.category = category
        self.label = label
        self.intro = intro
        self.listings = listings
    }

    /// The intro's paragraphs, as the website's `introParagraphs` splits them.
    public var paragraphs: [String] {
        intro.split(separator: /\n\s*\n/)
            .map { $0.replacing(/\s+/, with: " ").trimmingCharacters(in: .whitespaces) }
            .filter { !$0.isEmpty }
    }

    /// The landing page's heading, as on the website.
    public var heading: String { "\(label) software and SaaS businesses for sale" }

    /// The categories whose name or slug contain `text`, and those already chosen, as the website's sheet finds them.
    public static func matching(_ text: String, in all: [CategoryPage], chosen: [String]) -> [CategoryPage] {
        let needle = text.trimmingCharacters(in: .whitespaces).lowercased()
        guard !needle.isEmpty else { return all }
        return all.filter {
            $0.label.lowercased().contains(needle) || $0.category.replacing("_", with: " ").contains(needle)
                || chosen.contains($0.category)
        }
    }
}

extension ListingsAPI {
    private struct Categories: Decodable { let categories: [CategoryPage] }
    private struct OneCategory: Decodable { let category: CategoryPage }

    /// `GET /api/v1/categories`: every category, with its listing count.
    public func categories() async throws -> [CategoryPage] {
        let answer: Categories = try await client.get("/api/v1/categories")
        return answer.categories
    }

    /// `GET /api/v1/categories/{category}`.
    public func category(_ slug: String) async throws -> CategoryPage {
        let answer: OneCategory = try await client.get("/api/v1/categories/\(slug)")
        return answer.category
    }
}
