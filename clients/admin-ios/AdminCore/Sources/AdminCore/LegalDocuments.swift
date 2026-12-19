import Foundation
import ProductExitKit

public enum LegalKind: String, CaseIterable, Identifiable, ServerEnum {
    case terms, privacy, fees, cookies, unknown
    case acceptableUse = "acceptable_use"
    public static var allCases: [LegalKind] { [.terms, .privacy, .fees, .acceptableUse, .cookies] }
    public var id: Self { self }
    public var title: String {
        switch self {
        case .terms: "Terms"
        case .privacy: "Privacy"
        case .fees: "Fees"
        case .acceptableUse: "Acceptable use"
        case .cookies: "Cookies"
        case .unknown: "Other"
        }
    }
    public var canRequireReacceptance: Bool { self == .terms || self == .privacy }
}

/// One version of a legal document. A published one never changes.
public struct LegalDocument: Decodable, Equatable, Identifiable, Sendable {
    public let id: String
    public let kind: LegalKind
    public let title: String
    public let version: Int
    let body: String
    /// With its placeholders filled.
    let renderedBody: String
    public let effectiveAt: Date
    public let publishedAt: Date?
    public let requiresReacceptance: Bool
    public let draft: Bool
}

/// The text being written for one kind of document.
public struct LegalEdit: Equatable, Sendable {
    public let kind: LegalKind
    public let draft: LegalDocument?
    public var body: String
    public var effectiveAt: Date
    public var requiresReacceptance: Bool
    private let startingBody: String
    private let startingDate: Date

    /// From the draft, or else a copy of the latest version that would take effect in 15 days.
    public init(kind: LegalKind, documents: [LegalDocument], now: Date = .now) {
        let mine = documents.filter { $0.kind == kind }
        self.kind = kind
        draft = mine.first(where: \.draft)
        startingBody = (draft ?? mine.first { !$0.draft })?.body ?? ""
        startingDate = draft?.effectiveAt ?? now.addingTimeInterval(15 * 86_400)
        body = startingBody
        effectiveAt = startingDate
        requiresReacceptance = draft?.requiresReacceptance ?? false
    }

    public var title: String { draft.map { "Draft of version \($0.version)" } ?? "Start a new version" }
    public var isDirty: Bool {
        body != startingBody || effectiveAt != startingDate || requiresReacceptance != (draft?.requiresReacceptance ?? false)
    }
    /// Publishing publishes the saved draft, so there must be one and nothing newer on screen.
    public var canPublish: Bool { draft != nil && !isDirty }
    public var preview: String { draft.map { $0.body == body ? $0.renderedBody : body } ?? body }
}

public enum LegalAPI {
    private static let path = "/api/v1/admin/legal"

    public static func list(_ client: APIClient) async throws -> [LegalDocument] {
        struct Answer: Decodable { let documents: [LegalDocument] }
        return try await client.get(path, as: Answer.self).documents
    }

    /// Replaces the draft.
    public static func saveDraft(_ client: APIClient, _ edit: LegalEdit) async throws {
        struct Body: Encodable { let kind: LegalKind, body: String, effectiveAt: String, requiresReacceptance: Bool }
        try await client.send(.put, path, body: Body(
            kind: edit.kind, body: edit.body, effectiveAt: edit.effectiveAt.ISO8601Format(),
            requiresReacceptance: edit.kind.canRequireReacceptance && edit.requiresReacceptance
        ))
    }

    public static func publish(_ client: APIClient, id: String) async throws { try await client.send(.post, "\(path)/\(id)/publish") }
    public static func discard(_ client: APIClient, id: String) async throws { try await client.send(.delete, "\(path)/\(id)") }
}
