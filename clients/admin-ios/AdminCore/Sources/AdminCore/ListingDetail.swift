import Foundation
import ProductExitKit

public enum FlagReason: String, ServerEnum {
    case misleading, scam, prohibited, ip, other, unknown
    case priceHigh = "price_high", mrrMismatch = "mrr_mismatch", domainUnverified = "domain_unverified", newSeller = "new_seller"
    case possibleShill = "possible_shill", partySuspended = "party_suspended"

    public var label: String {
        switch self {
        case .misleading: "Misleading"
        case .scam: "Scam"
        case .prohibited: "Prohibited business"
        case .ip: "IP infringement"
        case .other: "Other"
        case .priceHigh: "Price far above revenue"
        case .mrrMismatch: "Self-reported MRR above connected"
        case .domainUnverified: "Domain not verified"
        case .newSeller: "New seller account"
        case .possibleShill: "Possible shill"
        case .partySuspended: "Deal party suspended"
        case .unknown: "Flagged"
        }
    }
}

public struct ListingFlag: Decodable, Equatable, Identifiable, Sendable {
    public enum Source: String, ServerEnum { case user, system, unknown }
    public enum Status: String, ServerEnum { case open, dismissed, actioned, unknown }

    public let id: String
    public let source: Source
    public let reason: FlagReason
    public let detail: String
    public let status: Status
    public let reporterName: String
    public let createdAt: Date
    public let resolvedAt: Date?

    public var origin: String { source == .system ? "automated" : "reported by \(reporterName)" }
}

public enum PromotionRule: String, CaseIterable, Identifiable, ServerEnum {
    case days, date, unknown
    case untilSold = "until_sold", untilRemoved = "until_removed"
    public static var allCases: [PromotionRule] { [.days, .date, .untilSold, .untilRemoved] }
    public var id: Self { self }
    public var title: String {
        switch self {
        case .days: "For a number of days"
        case .date: "Until a date (UTC)"
        case .untilSold: "Until sold"
        case .untilRemoved: "Until removed"
        case .unknown: "Unknown"
        }
    }
}

/// A listing featured for free, with its success fee waived while it runs.
public struct ListingPromotion: Decodable, Equatable, Sendable {
    public let endRule: PromotionRule
    public let endsAt: Date?
    public let note: String
    public let createdByName: String
    public let createdAt: Date
    public let endedAt: Date?
    public let endReason: String
    public let active: Bool

    /// It ends at midnight UTC after its last day.
    public var lastDay: String? {
        endsAt?.addingTimeInterval(-1).formatted(Date.FormatStyle(locale: Locale(identifier: "en_US"), timeZone: .gmt).month(.abbreviated).day().year())
    }

    public var until: String {
        switch endRule {
        case .days, .date, .unknown: lastDay.map { "until \($0)" } ?? ""
        case .untilSold: "until sold"
        case .untilRemoved: "until removed"
        }
    }

    public var endedWhy: String {
        if !active, endedAt == nil { return "expired" }
        return switch endReason {
        case "sold": "sold"
        case "removed": "removed"
        case "relisted": "the listing was relisted, so promote the new listing"
        default: "ended by staff"
        }
    }
}

public enum ListingAction: Equatable, Sendable { case approve, requestChanges, remove, restore }

/// `GET /admin/listings/{id}`: as stored, with nothing masked.
public struct StaffListingDetail: Decodable, Equatable, Identifiable, Sendable {
    public struct Offer: Decodable, Equatable, Identifiable, Sendable {
        public let id: String
        public let buyerName: String
        public let amountCents: Int64
        public let status: String
        public let createdAt: Date
    }

    public struct Deal: Decodable, Equatable, Identifiable, Sendable {
        public let id: String
        public let reference: String
        public let status: String
        public let amountCents: Int64
        public let buyerName: String
        public let createdAt: Date
    }

    public struct Signature: Decodable, Equatable, Identifiable, Sendable {
        public let id: String
        public let signerName: String
        public let status: String
        public let signedAt: Date
    }

    public struct Event: Decodable, Equatable, Sendable {
        public let action: String
        public let actorName: String
        public let createdAt: Date
    }

    public let id: String
    public let name: String
    public let tagline: String
    public let description: String
    public let category: String
    public let websiteUrl: String
    public let saleReason: String
    public let sellerId: String
    public let sellerName: String
    public let sellerCreatedAt: Date
    public let status: ListingStatus
    public let listingType: ListingType
    public let askingPriceCents: Int64
    public let mrrCents: Int64?
    public let currency: String
    public let verifications: [String]
    public let publishedAt: Date?
    /// The version on screen. The server refuses an approval if the seller has changed the listing since.
    let submittedAt: ExactDate?
    public let createdAt: Date
    public let publicAt: Date?
    public let removedAt: Date?
    public let removalReason: String
    public let reviewNote: String
    public let promotion: ListingPromotion?
    public let canAct: Bool
    public let flags: [ListingFlag]
    public let offers: [Offer]
    public let deals: [Deal]
    public let signatures: [Signature]
    public let history: [Event]

    public var price: Money { money(askingPriceCents) }
    public var mrr: Money? { mrrCents.map(money) }
    public func money(_ cents: Int64) -> Money { Money(cents: cents, currency: currency) }
    public var openFlags: [ListingFlag] { flags.filter { $0.status == .open } }

    public func isInEarlyAccess(now: Date = .now) -> Bool { status == .published && (publicAt.map { $0 > now } ?? false) }

    /// The main one first.
    public var availableActions: [ListingAction] {
        guard canAct else { return [] }
        return switch status {
        case .pendingReview: [.approve, .requestChanges, .remove]
        case .draft, .published, .underOffer, .ended: [.remove]
        case .removed: [.restore]
        case .sold, .withdrawn, .unknown: []
        }
    }

    public var canPromote: Bool {
        canAct && ![.sold, .removed, .ended, .withdrawn].contains(status)
    }
}

public struct RemoveListing: Encodable, Sendable {
    let reason: String
    let notifySeller: Bool
    /// Needed from under offer: it cancels a deal still waiting for signatures.
    let force: Bool
    /// Flags a paid listing plan for a refund.
    let platformFault: Bool

    public init(reason: String, notifySeller: Bool, force: Bool, platformFault: Bool) {
        self.reason = reason
        self.notifySeller = notifySeller
        self.force = force
        self.platformFault = platformFault
    }
}

public struct PromotionInput: Encodable, Sendable {
    let endRule: PromotionRule
    let days: Int?
    let endsOn: String?
    let note: String
    let endEarlyAccess: Bool

    /// - Parameter lastDay: a day as picked on this device's calendar.
    public init(rule: PromotionRule, days: Int, lastDay: Date, note: String, endsEarlyAccess: Bool) {
        endRule = rule
        self.days = rule == .days ? days : nil
        endsOn = rule == .date ? lastDay.calendarDay : nil
        self.note = note
        endEarlyAccess = endsEarlyAccess
    }
}

extension Date {
    /// "2026-12-24", in this device's time zone, whatever calendar it shows.
    var calendarDay: String {
        let parts = Calendar(identifier: .gregorian).dateComponents([.year, .month, .day], from: self)
        return String(format: "%04d-%02d-%02d", parts.year!, parts.month!, parts.day!)
    }
}

public enum ListingActionsAPI {
    public static func detail(_ client: APIClient, id: String) async throws -> StaffListingDetail {
        struct Answer: Decodable { let listing: StaffListingDetail }
        return try await client.get("/api/v1/admin/listings/\(id)", as: Answer.self).listing
    }

    public static func approve(_ client: APIClient, _ listing: StaffListingDetail) async throws {
        try await client.send(.post, "/api/v1/admin/listings/\(listing.id)/approve", body: ["submittedAt": listing.submittedAt])
    }

    public static func requestChanges(_ client: APIClient, id: String, note: String) async throws {
        try await client.send(.post, "/api/v1/admin/listings/\(id)/request-changes", body: ["note": note])
    }

    public static func remove(_ client: APIClient, id: String, _ input: RemoveListing) async throws {
        try await client.send(.post, "/api/v1/admin/listings/\(id)/remove", body: input)
    }

    public static func restore(_ client: APIClient, id: String) async throws {
        try await client.send(.post, "/api/v1/admin/listings/\(id)/restore")
    }

    public static func setPromotion(_ client: APIClient, id: String, _ input: PromotionInput) async throws {
        try await client.send(.put, "/api/v1/admin/listings/\(id)/promotion", body: input)
    }

    public static func endPromotion(_ client: APIClient, id: String) async throws {
        try await client.send(.delete, "/api/v1/admin/listings/\(id)/promotion")
    }

    public static func showToEveryone(_ client: APIClient, id: String) async throws {
        try await client.send(.post, "/api/v1/admin/listings/\(id)/show-to-everyone")
    }

    public static func resolveFlag(_ client: APIClient, id: String, _ status: ListingFlag.Status) async throws {
        try await client.send(.post, "/api/v1/admin/listing-flags/\(id)/resolve", body: ["status": status.rawValue, "note": ""])
    }
}
