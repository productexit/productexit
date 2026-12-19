import Foundation
import ProductExitKit

public struct BillingReport: Decodable, Equatable, Sendable {
    public struct Product: Decodable, Equatable, Identifiable, Sendable {
        let productKey: String
        public let productName: String
        let currency: String
        public let payments: Int
        let grossCents: Int64, refundedCents: Int64, netCents: Int64, last30DaysCents: Int64
        public let activeGrants: Int

        public var id: String { "\(productKey)-\(currency)" }
        public var gross: Money { Money(cents: grossCents, currency: currency) }
        public var refunded: Money { Money(cents: refundedCents, currency: currency) }
        public var net: Money { Money(cents: netCents, currency: currency) }
        public var last30Days: Money { Money(cents: last30DaysCents, currency: currency) }
    }

    /// A plan removed for a platform fault. It leaves once Stripe confirms the refund.
    public struct Refund: Decodable, Equatable, Identifiable, Sendable {
        public let listingId: String
        public let listingName: String
        public let plan: String
        let amountCents: Int64
        let currency: String
        public let paymentIntent: String
        public let dueSince: Date
        public var id: String { paymentIntent }
        public var amount: Money { Money(cents: amountCents, currency: currency) }
    }

    /// Boosts bought in the period.
    public struct Boosts: Decodable, Equatable, Sendable {
        public let periodDays: Int
        let byStatus: [String: Int]
        let sold: Int
        let currency: String
        let grossCents: Int64, feeRevenueCents: Int64, mediaBudgetCents: Int64, mediaSpendCents: Int64
        let refundsFlagged: Int, refundFlaggedCents: Int64, refundsIssued: Int, refundIssuedCents: Int64
        let clicks: Int, paidViews: Int
        let costPerClickCents: Int64?, costPerPaidViewCents: Int64?
        let repeatSellers: Int, sellers: Int, againYes: Int, againNo: Int

        public var statuses: [(BoostStatus, Int)] {
            byStatus.filter { $0.value > 0 }.sorted { $0.key < $1.key }.map { (BoostStatus(rawValue: $0.key) ?? .unknown, $0.value) }
        }

        public var rows: [(String, String)] {
            func money(_ cents: Int64) -> String { Money(cents: cents, currency: currency.isEmpty ? "USD" : currency).formatted(trimZeroFraction: true) }
            return [
                ("Boosts sold", sold.formatted()), ("Gross", money(grossCents)), ("Fee revenue (price − media budget)", money(feeRevenueCents)),
                ("Media budget", money(mediaBudgetCents)), ("Media spend", money(mediaSpendCents)),
                ("Refunds flagged", "\(refundsFlagged.formatted()) · \(money(refundFlaggedCents))"),
                ("Refunds issued", "\(refundsIssued.formatted()) · \(money(refundIssuedCents))"),
                ("Clicks", clicks.formatted()), ("Paid listing views", paidViews.formatted()),
                ("Cost per click", costPerClickCents.map(money) ?? "None yet"), ("Cost per paid listing view", costPerPaidViewCents.map(money) ?? "None yet"),
                ("Sellers who boosted again", "\(repeatSellers.formatted()) of \(sellers.formatted())"),
                ("Would boost again", againYes + againNo == 0 ? "No answers yet" : "\(againYes.formatted()) yes, \(againNo.formatted()) no"),
            ]
        }
    }

    public let products: [Product]
    public let refundsDue: [Refund]
    public let tasks: [StaffTask]
    public let boosts: Boosts
}

public enum BillingReportAPI {
    /// - Parameter boostDays: for the boosts section only.
    public static func load(_ client: APIClient, boostDays: Int) async throws -> BillingReport {
        try await client.get("/api/v1/admin/billing/report", query: .present(("days", "\(boostDays)")))
    }
}
