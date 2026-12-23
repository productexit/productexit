import Foundation
import ProductExitKit

// The listing's figures: headline metrics, SaaS ratios, traffic, bids and the MRR chart.

extension ListingSections {
    // MARK: Figures

    public struct Figure: Hashable, Sendable, Identifiable {
        public let label: String
        public let value: String
        /// The seller typed it in: Product Exit hasn't verified it.
        public let selfReported: Bool
        public var id: String { label }
    }

    public struct MetricsGrid: Hashable, Sendable {
        public let figures: [Figure]
        /// "Verified by Stripe · last synced 2 h ago", or "Verified by Stripe until December 1, 2026".
        public let verifiedBy: String?
        /// The connector is still connected.
        public let isCurrent: Bool

        init(_ d: ListingDetail, now: Date, format: Format) {
            let m = d.metrics
            let unverified = !d.passed(.revenue)
            var figures: [Figure] = []
            func add(_ label: String, _ value: String?, selfReported: Bool) {
                if let value { figures.append(Figure(label: label, value: value, selfReported: selfReported)) }
            }
            if d.type == .socialChannel {
                // The seller's own figures, reviewed or not: a review is a check on one date (`Channel.Review`).
                add("Subscribers", d.channel?.subscribers.map(format.count), selfReported: true)
                add("Monthly views", d.channel?.monthlyViews.map(format.count), selfReported: true)
                add("Monthly revenue", d.channel?.monthlyRevenueCents.map(format.money), selfReported: true)
                add("Monthly profit", d.channel?.monthlyProfitCents.map(format.money), selfReported: true)
                add("Age", "\(d.ageMonths) mo", selfReported: false)
                self.figures = figures
                verifiedBy = nil
                isCurrent = false
                return
            }
            if d.stage == .postRevenue {
                add("Monthly recurring revenue", m.mrrCents.map(format.money), selfReported: unverified)
                add("Trailing 12-mo revenue", m.trailingRevenueCents.map(format.money), selfReported: unverified)
                add("Paying customers", m.payingCustomers.map(format.count), selfReported: unverified)
                add("Monthly churn", m.churnBps.map(format.percent), selfReported: unverified)
            } else {
                var seen = Set<String>() // two signals with one label would share an id
                for signal in d.traction where seen.insert(signal.label).inserted {
                    add(signal.label, format.count(signal.value), selfReported: true)
                }
            }
            add("Monthly costs", m.monthlyCostsCents.map(format.money), selfReported: true)
            add("Net revenue retention", m.nrrBps.map(format.percent), selfReported: unverified)
            add("Age", "\(d.ageMonths) mo", selfReported: false)
            self.figures = figures

            let source = Format.sourceName(m.revenueSource)
            if let source, d.stage == .postRevenue, !unverified {
                verifiedBy = "Verified by \(source)" + (m.revenueSyncedAt.map { " · last synced \(Format.timeAgo($0, now: now))" } ?? "")
                isCurrent = true
            } else if let source, d.stage == .postRevenue, let until = m.revenueVerifiedUntil {
                verifiedBy = "Verified by \(source) until \(format.longDate(until))"
                isCurrent = false
            } else {
                verifiedBy = nil
                isCurrent = false
            }
        }
    }

    public struct SaaSFigure: Hashable, Sendable, Identifiable {
        public let label: String
        /// How it is worked out, the same on every listing.
        public let definition: String
        public let value: String
        public let source: ListingDetail.SaaSMetric.Source
        /// "Verified", "Self-reported" or "Partial".
        public let sourceLabel: String
        public let sourceHelp: String
        public var id: String { label }

        init?(_ m: ListingDetail.SaaSMetric, format: Format) {
            guard let (label, definition) = Self.definitions[m.key] else { return nil }
            self.label = label
            self.definition = definition
            value = if m.na { "n/a" } else {
                switch m.unit {
                case .bps: format.percent(Int(clamping: m.value))
                case .cents: format.money(m.value)
                case .unknown: m.value.formatted(.number.locale(format.locale))
                }
            }
            source = m.source
            (sourceLabel, sourceHelp) = switch m.source {
            case .verified: ("Verified", "Computed from the connected payment source.")
            case .selfReported: ("Self-reported", "Entered by the seller.")
            case .partial: ("Partial", "Mixes connected data with figures the seller entered, such as costs.")
            case .unknown: ("", "")
            }
        }

        /// The web's `metric-labels.ts`, which follows `internal/saasmetrics`.
        static let definitions: [SaaSMetricKey: (String, String)] = [
            .growth3m: ("MRR growth, 3 months", "Compounded monthly MRR growth over the last 3 months."),
            .growth6m: ("MRR growth, 6 months", "Compounded monthly MRR growth over the last 6 months."),
            .growth12m: ("MRR growth, 12 months", "Compounded monthly MRR growth over the last 12 months."),
            .grossChurn: ("Gross MRR churn", "Churned plus contraction MRR divided by starting MRR. Monthly, averaged over the last 3 months."),
            .nrr: ("Net revenue retention", "Starting MRR plus expansion and reactivation, minus contraction and churned MRR, divided by starting MRR. Annualised from the last 3 months."),
            .logoChurn: ("Logo churn", "Customers lost divided by customers at the start of the month. Monthly, averaged over the last 3 months."),
            .arpu: ("ARPU", "Average revenue per user: MRR divided by paying customers."),
            .ltv: ("LTV", "Lifetime value: ARPU times gross margin, divided by monthly logo churn. Not available when churn is zero."),
            .cac: ("CAC", "Customer acquisition cost: marketing spend divided by new customers over the last 3 months. Always self-reported."),
            .annualProfit: ("Annual profit", "Trailing 12-month revenue minus 12 months of the stated running costs."),
            .profitMargin: ("Profit margin", "Annual profit divided by trailing 12-month revenue."),
            .topCustomer: ("Largest customer", "The largest customer's share of MRR."),
            .top10Customers: ("Top 10 customers", "The ten largest customers' share of MRR."),
        ]
    }

    public struct Traffic: Hashable, Sendable {
        public let verifiedBy: String
        public let isCurrent: Bool
        public let facts: [Figure]
        /// Newest first, up to 12.
        public let months: [Month]

        public struct Month: Hashable, Sendable, Identifiable {
            public let label: String
            public let visitors: String
            public let pageviews: String
            /// Of the busiest month shown, for the bar.
            public let share: Double
            public var id: String { label }
        }

        init?(_ t: ListingDetail.VerifiedTraffic, now: Date, format: Format) {
            let months = Array(t.months.reversed().prefix(12))
            guard !months.isEmpty else { return nil }
            let name = t.source == .plausible ? "Plausible" : "the connected source"
            if let until = t.verifiedUntil {
                verifiedBy = "Verified by \(name) until \(format.longDate(until))"
                isCurrent = false
            } else {
                verifiedBy = "Verified by \(name)" + (t.syncedAt.map { " · synced \(Format.timeAgo($0, now: now))" } ?? "")
                isCurrent = true
            }
            let partial = t.verifiedUntil == nil // the newest month is still going
            var facts: [Figure] = []
            if let full = partial ? months.dropFirst().first : months.first {
                let month = format.month(full.period)
                facts.append(Figure(label: "Visitors, \(month)", value: format.count(full.visitors), selfReported: false))
                facts.append(Figure(label: "Pageviews, \(month)", value: format.count(full.pageviews), selfReported: false))
            }
            let total = months.reduce(Int64(0)) { $0 + $1.visitors }
            facts.append(Figure(label: "Visitors, last \(months.count) months", value: format.count(total), selfReported: false))
            self.facts = facts
            let peak = max(1, months.map(\.visitors).max() ?? 1)
            self.months = months.enumerated().map { index, m in
                Month(
                    label: format.month(m.period) + (partial && index == 0 ? " (so far)" : ""),
                    visitors: format.count(m.visitors), pageviews: format.count(m.pageviews),
                    share: Double(m.visitors) / Double(peak)
                )
            }
        }
    }

    public struct BidHistory: Hashable, Sendable {
        public let bids: [Row]
        /// When there are none.
        public let empty: String

        public struct Row: Hashable, Sendable {
            /// "You", or an alias such as "Bidder 2".
            public let bidder: String
            public let when: String
            public let amount: String
        }

        init(_ a: AuctionDetail, now: Date, format: Format) {
            bids = a.bids.map {
                Row(bidder: $0.isViewer ? "You" : $0.alias, when: Format.timeAgo($0.createdAt, now: now), amount: format.money($0.amountCents))
            }
            empty = "No bids yet. The starting bid is \(format.money(a.startingBidCents))."
        }
    }

    // MARK: MRR

    public struct MRRChart: Hashable, Sendable {
        public let title: String
        public let verifiedBy: String
        public let isCurrent: Bool
        public let points: [Point]
        /// Start, end and change, for VoiceOver and as the chart's caption.
        public let summary: String
        /// Which months a connector supplied.
        public let verifiedMonths: String
        /// Known limits of the connector's figures.
        public let caveats: [String]
        /// Pro buyers and the seller can download every month.
        public let canExport: Bool
        let currency: String
        let locale: Locale
        /// The ways the chart can be drawn: always MRR, then the others the figures allow.
        public let views: [View]
        /// New, expansion, contraction and churned MRR, for the months that have them.
        public let movement: Movement?
        /// Revenue, the stated running costs, and what's left.
        public let profit: Profit?

        public struct Point: Hashable, Sendable, Identifiable {
            /// The first of the month, in UTC.
            public let month: Date
            /// "Jan".
            public let label: String
            /// "January 2026".
            public let spokenMonth: String
            public let cents: Int64
            public let amount: String
            public let verified: Bool
            public var id: Date { month }
            /// For VoiceOver: "January 2026, $3,858.93, verified".
            public var spoken: String { "\(spokenMonth), \(amount), \(verified ? "verified" : "self-reported")" }
        }

        init?(_ d: ListingDetail, now: Date, format: Format) {
            let points = d.mrrHistory.compactMap { p -> Point? in
                guard let month = Format.monthDate(p.period) else { return nil }
                return Point(
                    month: month, label: format.monthShort(month), spokenMonth: format.month(month),
                    cents: p.mrrCents, amount: format.money(p.mrrCents), verified: p.verified
                )
            }
            guard d.stage == .postRevenue, points.count >= 2, let first = points.first, let last = points.last else { return nil }
            self.points = points
            title = "MRR, last \(points.count) months"
            let m = d.metrics
            let source = Format.sourceName(m.revenueSource)
            if let source, let until = m.revenueVerifiedUntil {
                (verifiedBy, isCurrent) = ("Verified by \(source) until \(format.longDate(until))", false)
            } else if let source, let synced = m.revenueSyncedAt {
                (verifiedBy, isCurrent) = ("Verified by \(source) · synced \(Format.timeAgo(synced, now: now))", true)
            } else {
                (verifiedBy, isCurrent) = ("Self-reported", false)
            }
            var change = ""
            if first.cents > 0 {
                let ratio = Double(last.cents - first.cents) / Double(first.cents)
                let percent = abs(ratio).formatted(.percent.precision(.fractionLength(0...1)).locale(format.locale))
                change = ratio == 0 ? ", no change" : ratio > 0 ? ", up \(percent)" : ", down \(percent)"
            }
            summary = "From \(first.amount) in \(first.spokenMonth) to \(last.amount) in \(last.spokenMonth)\(change)."
            verifiedMonths = Self.verifiedMonths(points)
            caveats = d.mrrCaveats.compactMap(Self.caveat)
            canExport = d.proViewer || d.viewer?.isSeller == true
            currency = d.currency
            locale = format.locale
            movement = Movement(d.mrrHistory, format: format)
            profit = Profit(d.mrrHistory, monthlyCostsCents: d.metrics.monthlyCostsCents, format: format)
            views = [.mrr] + (movement == nil ? [] : [.movement]) + (profit == nil ? [] : [.profit])
        }

        /// A short amount for the chart's axis: "$4K".
        public func axisLabel(_ cents: Int64) -> String {
            let amount = Decimal(sign: cents < 0 ? .minus : .plus, exponent: -Money.fractionDigits(currency), significand: Decimal(cents.magnitude))
            return amount.formatted(.currency(code: currency).notation(.compactName).precision(.significantDigits(1...3)).locale(locale))
        }

        static func verifiedMonths(_ points: [Point]) -> String {
            if points.allSatisfy(\.verified) { return "Every month is verified by the connected source." }
            if !points.contains(where: \.verified) { return "Every month is self-reported." }
            // Runs of verified months next to each other.
            var runs: [[Point]] = []
            for (index, point) in points.enumerated() where point.verified {
                if index > 0, points[index - 1].verified {
                    runs[runs.count - 1].append(point)
                } else {
                    runs.append([point])
                }
            }
            let named = runs.map { run in
                run.count == 1 ? run[0].spokenMonth : "\(run[0].spokenMonth) to \(run[run.count - 1].spokenMonth)"
            }
            return "Verified by the connected source: \(ListFormatter.localizedString(byJoining: named)). The other months are self-reported, and drawn lighter."
        }

        static func caveat(_ c: ListingDetail.MRRCaveat) -> String? {
            guard let source = Format.sourceName(c.source) else { return nil }
            let texts = c.codes.compactMap { code -> String? in
                switch code {
                case .rebuiltFromCurrentSubscriptions: "MRR is rebuilt from subscriptions as they are now, so past plan changes are not reflected in earlier months."
                case .discountsNotSubtracted: "Discounts are not subtracted, so MRR may be higher than what customers actually paid."
                case .currentVariantPrices: "MRR uses each plan variant's current price, not the price at the time."
                case .unknown: nil
                }
            }
            let text = (texts + (c.note.isEmpty ? [] : [c.note])).joined(separator: " ")
            return text.isEmpty ? nil : "\(source): \(text)"
        }
    }
}
