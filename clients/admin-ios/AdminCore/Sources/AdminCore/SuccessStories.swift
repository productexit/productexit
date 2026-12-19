import Foundation
import ProductExitKit

public struct StoryQuote: Codable, Equatable, Sendable {
    public var text: String
    public var author: String
    public var role: String
    public init(text: String = "", author: String = "", role: String = "") {
        self.text = text
        self.author = author
        self.role = role
    }
}

/// A write-up of a completed deal both parties agreed to.
public struct SuccessStory: Decodable, Equatable, Identifiable, Sendable {
    struct Sale: Decodable, Equatable { let visibility: String }

    public let id: String
    public let dealRef: String
    public let headline: String
    public let summary: String
    public let quotes: [StoryQuote]
    public let publishedAt: Date?
    let sale: Sale
    public let sellerConsent: Bool
    public let buyerConsent: Bool

    private var hasConsent: Bool { sellerConsent && buyerConsent }
    public var status: String { publishedAt == nil ? "Draft" : hasConsent ? "Published" : "Consent withdrawn" }
    public var saleLabel: String { sale.visibility == "full" ? "Full sale" : "Anonymous sale" }
    /// Publishing needs both consents. Taking one down needs nothing.
    public var canChange: Bool { publishedAt != nil || hasConsent }
}

public struct StoryDraft: Equatable, Sendable {
    public static let headlineLimit = 120, summaryLimit = 4000, quoteLimit = 500, nameLimit = 80, quoteCount = 3

    /// An id, or the deal room's address.
    public var deal = ""
    public var headline = ""
    public var summary = ""
    public var quotes = [StoryQuote()]

    public init() {}

    public var dealID: String? {
        deal.firstMatch(of: /[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}/).map { $0.output.0.lowercased() }
    }

    public var isValid: Bool {
        dealID != nil && !headline.trimmingSpaces.isEmpty && headline.count <= Self.headlineLimit && summary.count <= Self.summaryLimit
            && quotes.count <= Self.quoteCount
            && quotes.allSatisfy { $0.text.count <= Self.quoteLimit && $0.author.count <= Self.nameLimit && $0.role.count <= Self.nameLimit }
    }
}

public enum StoriesAPI {
    private static let path = "/api/v1/admin/case-studies"

    public static func list(_ client: APIClient) async throws -> [SuccessStory] {
        struct Answer: Decodable { let stories: [SuccessStory] }
        return try await client.get(path, as: Answer.self).stories
    }

    public static func create(_ client: APIClient, _ draft: StoryDraft) async throws {
        struct Body: Encodable { let dealId: String, headline: String, summary: String, quotes: [StoryQuote] }
        guard draft.isValid, let id = draft.dealID else { throw APIError.response(.init(status: 400, code: .validationFailed, message: "Check the form.")) }
        try await client.send(.post, path, body: Body(
            dealId: id, headline: draft.headline.trimmingSpaces, summary: draft.summary.trimmingSpaces, quotes: draft.quotes.filter { !$0.text.trimmingSpaces.isEmpty }
        ))
    }

    public static func setPublished(_ client: APIClient, id: String, _ isPublished: Bool) async throws {
        try await client.send(.patch, "\(path)/\(id)", body: ["published": isPublished])
    }
}
