import Foundation
import ProductExitKit

/// A referral that earns nothing until somebody checks it.
public struct FlaggedReferral: Decodable, Equatable, Identifiable, Sendable {
    public let id: String
    public let referrerId: String
    public let referredUserId: String
    public let flags: [String]
    public let createdAt: Date
    public let referrerName: String
    public let referredName: String
    public let referredEmail: String

    /// The server sends this list under Go's field names, so either spelling is read.
    public init(from decoder: any Decoder) throws {
        let box = try AnyCaseContainer(decoder)
        id = try box.get("id")
        referrerId = try box.get("referrerId")
        referredUserId = try box.get("referredUserId")
        flags = try box.get("flags")
        createdAt = try box.get("createdAt")
        referrerName = try box.get("referrerName")
        referredName = try box.get("referredName")
        referredEmail = try box.get("referredEmail")
    }

    public var reasons: [String] {
        flags.map {
            switch $0 {
            case "same_email_domain": "Same company email domain"
            case "same_ip_24h": "Same network as the referrer, within a day"
            case "same_device": "Same browser as the referrer"
            default: $0
            }
        }
    }
}

public struct ReferralReward: Decodable, Equatable, Identifiable, Sendable {
    public let id: String
    public let referrerId: String
    public let referrerName: String
    public let dealNumber: Int
    public let amountCents: Int64
    public let currency: String
    public let status: String
    public let availableAt: Date
    public let paidAt: Date?
    public let payoutReference: String
    let salePriceCents: Int64?
    let sellerNoteCents: Int64?
    let collectedFeeCents: Int64?

    public var amount: Money { Money(cents: amountCents, currency: currency) }

    /// What to check before paying it. Nil from a server that doesn't say.
    public var basis: String? {
        guard let salePriceCents, let collectedFeeCents else { return nil }
        let money = { Money(cents: $0, currency: currency).formatted() }
        var text = "Sale price \(money(salePriceCents)). Success fee received \(money(collectedFeeCents))."
        if let sellerNoteCents, sellerNoteCents > 0 { text += " \(money(sellerNoteCents)) of the price is paid later on a seller note." }
        return text
    }
}

public struct ReferralsPage: Equatable, Sendable {
    /// Nil when it didn't load.
    public let flagged: [FlaggedReferral]?
    public let rewards: [ReferralReward]?
    /// What didn't load, and why.
    public let problem: String?
}

public enum ReferralsAPI {
    /// Both lists. One failing doesn't hide the other.
    public static func page(_ client: APIClient) async throws -> ReferralsPage {
        async let flaggedResult = result { try await flagged(client) }
        async let rewardsResult = result { try await rewardsToPay(client) }
        let (flagged, rewards) = await (flaggedResult, rewardsResult)
        var problem: String?
        switch (flagged, rewards) {
        case (.success, .success): break
        case (.failure(let error), .success): problem = "Flagged referrals didn't load. \(error.userMessage)"
        case (.success, .failure(let error)): problem = "Rewards didn't load. \(error.userMessage)"
        case (.failure(let error), .failure): throw error
        }
        return ReferralsPage(flagged: try? flagged.get(), rewards: try? rewards.get(), problem: problem)
    }

    /// It's genuine.
    public static func clear(_ client: APIClient, id: String) async throws {
        try await client.send(.post, "/api/v1/admin/referrals/\(id)/clear")
    }

    /// It earns nothing.
    public static func void(_ client: APIClient, id: String) async throws {
        try await client.send(.post, "/api/v1/admin/referrals/\(id)/void")
    }

    /// Records a payment made outside Product Exit.
    public static func pay(_ client: APIClient, rewardID: String, reference: String) async throws {
        try await client.send(.post, "/api/v1/admin/referral-rewards/\(rewardID)/pay", body: ["reference": reference])
    }

    /// The referrer's W-9.
    public static func taxForm(_ client: APIClient, referrerID: String) async throws -> Data {
        try await client.data(.get, "/api/v1/admin/referrers/\(referrerID)/tax-form")
    }

    public static func flagged(_ client: APIClient) async throws -> [FlaggedReferral] {
        try await client.get("/api/v1/admin/referrals", as: Items<FlaggedReferral>.self).items
    }

    /// Approved and not yet paid.
    public static func rewardsToPay(_ client: APIClient) async throws -> [ReferralReward] {
        try await client.get("/api/v1/admin/referral-rewards", query: .present(("status", "approved")), as: Items<ReferralReward>.self).items
    }
}
