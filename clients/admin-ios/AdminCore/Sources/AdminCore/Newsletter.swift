import Foundation
import ProductExitKit

/// The weekly digest's reach, and visitor signups by page. Counts only, no addresses.
public struct NewsletterOverview: Decodable, Equatable, Sendable {
    public struct Issue: Decodable, Equatable, Sendable {
        /// The Monday it was for, such as "2026-12-28".
        public let week: String
        public let recipients: Int
    }

    public struct Source: Decodable, Equatable, Sendable {
        public let source: String
        public let active: Int
        public let waiting: Int
        public let unsubscribed: Int

        /// The names of the web's `pages/admin/newsletter-page.tsx`.
        public var name: String {
            switch source {
            case "newsletter_page": "Weekly digest page"
            case "homepage": "Homepage"
            case "marketplace": "Marketplace"
            case "listing": "Listing pages"
            case "guide": "Guides"
            case "sold": "Recently sold"
            case "valuation": "Valuation report"
            case "empty_marketplace": "Empty marketplace"
            case "empty_category": "Empty category"
            case "": "Unknown"
            default: source
            }
        }

        public var summary: String { "\(active) subscribed, \(waiting) not confirmed, \(unsubscribed) unsubscribed" }
    }

    public let nextIssueRecipients: Int
    public let lastIssue: Issue?
    public let sources: [Source]
}

public enum NewsletterAPI {
    public static func overview(_ client: APIClient) async throws -> NewsletterOverview { try await client.get("/api/v1/admin/newsletter") }
}
