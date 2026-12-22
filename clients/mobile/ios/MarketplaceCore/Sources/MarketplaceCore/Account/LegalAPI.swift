import Foundation
import ProductExitKit

public enum LegalKind: String, ServerEnum, CaseIterable {
    case terms, privacy, fees, cookies, unknown
    case acceptableUse = "acceptable_use"

    /// How addresses spell it.
    var slug: String { self == .acceptableUse ? "acceptable-use" : rawValue }

    /// The document that a link inside another one leads to, such as `/legal/fees`. Nil for any other link.
    public init?(link: URL) {
        guard link.scheme == nil, link.host() == nil, link.pathComponents.count == 3, link.path.hasPrefix("/legal/"),
              let kind = Self.allCases.first(where: { $0 != .unknown && $0.slug == link.lastPathComponent })
        else { return nil }
        self = kind
    }
}

/// The version of a document that is in force.
public struct LegalSummary: Decodable, Hashable, Sendable {
    public let kind: LegalKind
    public let title: String
    public let version: Int
}

public struct LegalDocument: Decodable, Sendable {
    public let kind: LegalKind
    public let title: String
    public let version: Int
    public let effectiveAt: Date
    /// Markdown: read it with `LegalText`.
    public let body: String
}

/// `GET /api/v1/legal`. Public: it works signed out.
public struct LegalAPI: Sendable {
    private let client: APIClient

    public init(client: APIClient) { self.client = client }

    /// What is in force now. A kind that has nothing in force is left out.
    public func current() async throws -> [LegalSummary] {
        struct Answer: Decodable { let documents: [LegalSummary] }
        let answer: Answer = try await client.get("/api/v1/legal")
        return answer.documents
    }

    /// - Parameter version: a published version, or nil for the one in force.
    public func document(kind: LegalKind, version: Int? = nil) async throws -> LegalDocument {
        struct Answer: Decodable { let document: LegalDocument }
        let path = "/api/v1/legal/\(kind.slug)" + (version.map { "/versions/\($0)" } ?? "")
        let answer: Answer = try await client.get(path)
        return answer.document
    }
}
