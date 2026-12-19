import Foundation
import ProductExitKit

/// A right someone bought or was given.
public struct Entitlement: Decodable, Equatable, Identifiable, Sendable {
    public enum State: Sendable {
        case active, revoked, ended
        /// Bought but not started, such as a featured placement waiting its turn.
        case scheduled
        public var canRevoke: Bool { self == .active || self == .scheduled }
    }

    public let id: String
    public let productName: String
    public let subjectType: SubjectType
    public let subjectId: String
    public let startsAt: Date
    public let endsAt: Date?
    public let source: String
    let revokedAt: Date?
    let active: Bool
    public let graceUntil: Date?

    public func state(now: Date = .now) -> State {
        active ? .active : revokedAt != nil ? .revoked : startsAt > now ? .scheduled : .ended
    }
}

public enum EntitlementsAPI {
    private static let path = "/api/v1/admin/billing/entitlements"

    public static func list(_ client: APIClient, userID: String) async throws -> [Entitlement] {
        struct Answer: Decodable { let entitlements: [Entitlement] }
        return try await client.get(path, query: .present(("userId", userID)), as: Answer.self).entitlements
    }

    /// - Parameter listingProductID: the listing's Studio product id, for something that applies to a listing.
    public static func grant(_ client: APIClient, userID: String, product: BillingProduct, listingProductID: String?) async throws {
        var body = ["userId": userID, "productKey": product.key, "subjectType": product.subject.rawValue]
        if product.subject == .listing { body["subjectId"] = listingProductID }
        try await client.send(.post, path, body: body)
    }

    public static func revoke(_ client: APIClient, id: String) async throws {
        try await client.send(.post, "\(path)/\(id)/revoke")
    }
}
