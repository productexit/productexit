import Foundation
import ProductExitKit

public struct BoostCopy: Decodable, Equatable, Sendable {
    /// Meta's recommended lengths, which the server enforces.
    public static let headlineLimit = 40
    public static let primaryTextLimit = 125

    public let headline: String
    public let primaryText: String
    public let description: String

    /// As the server counts: code points.
    public static func length(_ text: String) -> Int { text.unicodeScalars.count }

    public static func isValid(headline: String, primaryText: String) -> Bool {
        !headline.trimmingSpaces.isEmpty && !primaryText.trimmingSpaces.isEmpty && length(headline) <= headlineLimit && length(primaryText) <= primaryTextLimit
    }
}

/// One boost for staff: the ad, the targeting, results, tasks and history.
public struct BoostDetail: Decodable, Equatable, Sendable {
    public enum Fulfilment: String, ServerEnum { case manual, metaAPI = "meta_api", unknown }

    public struct Creative: Decodable, Equatable, Sendable {
        /// Named by an approval: the server refuses one for an older ad.
        public let version: Int
        let contentHash: String
        public let copy: BoostCopy
        public let generated: BoostCopy
        public let editedBy: String

        /// The fields somebody rewrote.
        public var changes: [String] {
            [("Headline", copy.headline, generated.headline), ("Primary text", copy.primaryText, generated.primaryText), ("Description", copy.description, generated.description)]
                .filter { $0.1 != $0.2 }.map(\.0)
        }
    }

    public struct Day: Decodable, Equatable, Identifiable, Sendable {
        public let day: String
        public let impressions: Int
        public let reach: Int
        public let clicks: Int
        let spendCents: Int64
        public var id: String { day }
        /// Midnight UTC, for a chart.
        public var date: Date? { try? Date(day, strategy: Date.ISO8601FormatStyle().year().month().day()) }
        public func spend(_ currency: String) -> Money { Money(cents: spendCents, currency: currency) }
    }

    /// What happened on the listing while it ran. Never "caused by".
    public struct During: Decodable, Equatable, Sendable { public let paidViews: Int, ndaRequests: Int, messages: Int, watches: Int, offers: Int }

    public struct Targeting: Decodable, Equatable, Sendable {
        public let countries: [String]
        public let ageMin: Int
        public let interests: [String]
        public let removedCountries: [String]
        public let specialAdCategory: String?
        public let landingUrl: String
        public let campaignName: String
        public let lifetimeBudgetText: String
    }

    public struct Event: Decodable, Equatable, Sendable {
        public let action: String
        public let actorName: String
        let data: [String: JSONValue]?
        public let at: Date
        public var note: String { [data?["note"]?.string, data?["reason"]?.string].compactMap { $0 }.filter { !$0.isEmpty }.joined(separator: "\n") }
    }

    /// The campaign's objects and state in Meta.
    public struct Meta: Decodable, Equatable, Sendable {
        public let configured: Bool
        public let campaignId: String, adSetId: String, adId: String, creativeId: String
        public let campaignUrl: String, adSetUrl: String, adUrl: String
        public let desiredStatus: String
        public let appliedStatus: String
        public let effectiveStatus: String
        public let reviewFeedback: String
        public let lastError: String
        public let attempts: Int
        public let nextAttemptAt: Date?
        public let gaveUpAt: Date?
        public let statsFrozenAt: Date?
        public let canRetry: Bool
        public let canForceSync: Bool
        public var isBeingApplied: Bool { !desiredStatus.isEmpty && desiredStatus != appliedStatus }
    }

    /// The same fields the list shows.
    public let summary: Boost
    public let sellerId: String
    public let listingStatus: String
    public let listingPath: String
    let mediaBudgetCents: Int64
    let spendCents: Int64
    public let durationDays: Int
    public let minReach: Int
    public let creative: Creative
    public let previewUrls: [String: String]
    public let reviewNote: String
    public let staffApprover: String
    public let daysLeft: Int?
    public let endedAt: Date?
    public let endReason: String
    public let impressions: Int
    public let reach: Int
    public let clicks: Int
    public let lastSyncedAt: Date?
    public let daily: [Day]
    public let during: During?
    public let refundReason: String
    public let refundIssuedAt: Date?
    public let fulfilment: Fulfilment
    let external: [String: JSONValue]
    public let boostAgain: String
    public let tab: BoostTab
    public let targeting: Targeting
    public let history: [Event]
    public let tasks: [StaffTask]
    public let canAct: Bool
    public let meta: Meta?
    public let copyWarnings: [String]

    private enum CodingKeys: CodingKey {
        case sellerId, listingStatus, listingPath, mediaBudgetCents, spendCents, durationDays, minReach, creative, previewUrls, reviewNote, staffApprover, daysLeft
        case endedAt, endReason, impressions, reach, clicks, lastSyncedAt, daily, during, refundReason, refundIssuedAt, fulfilment, external, boostAgain, tab
        case targeting, history, tasks, canAct, meta, copyWarnings
    }

    public init(from decoder: any Decoder) throws {
        summary = try Boost(from: decoder)
        let box = try decoder.container(keyedBy: CodingKeys.self)
        func get<T: Decodable>(_ key: CodingKeys, _ type: T.Type = T.self) throws -> T { try box.decode(T.self, forKey: key) }
        func find<T: Decodable>(_ key: CodingKeys, _ type: T.Type = T.self) throws -> T? { try box.decodeIfPresent(T.self, forKey: key) }
        sellerId = try get(.sellerId)
        listingStatus = try get(.listingStatus)
        listingPath = try get(.listingPath)
        mediaBudgetCents = try get(.mediaBudgetCents)
        spendCents = try get(.spendCents)
        durationDays = try get(.durationDays)
        minReach = try get(.minReach)
        creative = try get(.creative)
        previewUrls = try get(.previewUrls)
        reviewNote = try get(.reviewNote)
        staffApprover = try get(.staffApprover)
        daysLeft = try find(.daysLeft)
        endedAt = try find(.endedAt)
        endReason = try get(.endReason)
        impressions = try get(.impressions)
        reach = try get(.reach)
        clicks = try get(.clicks)
        lastSyncedAt = try find(.lastSyncedAt)
        daily = try get(.daily)
        during = try find(.during)
        refundReason = try get(.refundReason)
        refundIssuedAt = try find(.refundIssuedAt)
        fulfilment = try get(.fulfilment)
        external = try get(.external)
        boostAgain = try get(.boostAgain)
        tab = try get(.tab)
        targeting = try get(.targeting)
        history = try get(.history)
        tasks = try get(.tasks)
        canAct = try get(.canAct)
        meta = try find(.meta)
        copyWarnings = try get(.copyWarnings)
    }

    public var mediaBudget: Money { Money(cents: mediaBudgetCents, currency: summary.currency) }
    public var spend: Money { Money(cents: spendCents, currency: summary.currency) }
    public var refundFlagged: Money { Money(cents: summary.refundCents, currency: summary.currency) }
    public var refundIssued: Money { Money(cents: summary.refundIssuedCents, currency: summary.currency) }
    /// The listing as a visitor opens it. The ad's own address would count as a paid visit.
    public var publicURL: URL? {
        guard var parts = URLComponents(string: targeting.landingUrl), parts.host != nil, !listingPath.isEmpty else { return nil }
        parts.path = listingPath
        parts.query = nil
        return parts.url
    }
    public var campaignID: String { external["meta_campaign_id"]?.string ?? "" }

    public var endReasonText: String {
        switch endReason {
        case "": ""
        case "seller_cancelled": "The seller cancelled it before it started."
        case "rejected": "Product Exit didn't approve the ad."
        case "not_started", "listing_unavailable": "The listing couldn't be boosted any more, so the boost never started."
        case "staff_cancelled": "Product Exit cancelled it."
        case "refunded": "The payment was refunded."
        case "removed": "The listing was removed."
        case "suspended": "The account was suspended."
        case "revoked": "Product Exit withdrew the boost."
        case "sold": "The listing sold."
        case "listing_ended": "The listing ended."
        case "staff_ended": "Product Exit ended it early."
        case "platform_rejected": "The ad platform stopped the ad after it had run, so it ended early."
        case "completed": "It ran for its full length."
        default: endReason.replacingOccurrences(of: "_", with: " ")
        }
    }
}
