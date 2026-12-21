import Foundation
import ProductExitKit

// The MRR chart's other views, with the website's rules for when each is offered (`mrr-chart.tsx`).

extension ListingSections.MRRChart {
    public enum View: String, Hashable, Sendable, CaseIterable, Identifiable {
        case mrr, movement, profit

        public var label: String {
            switch self {
            case .mrr: "MRR"
            case .movement: "MRR movement"
            case .profit: "Revenue, costs and profit"
            }
        }

        public var id: String { rawValue }
    }

    /// One bar of a view: a month, a series and its amount. Amounts below zero go below the baseline.
    public struct Bar: Hashable, Sendable, Identifiable {
        public let spokenMonth: String
        /// "Jan".
        public let label: String
        public let series: String
        public let cents: Int64
        public var id: String { "\(spokenMonth)-\(series)" }
    }

    /// A month in words, for VoiceOver.
    public struct Month: Hashable, Sendable, Identifiable {
        public let spokenMonth: String
        public let spoken: String
        public var id: String { spokenMonth }
    }

    /// New and expansion MRR above the baseline, contraction and churn below it.
    public struct Movement: Hashable, Sendable {
        public static let series = ["New", "Expansion", "Contraction", "Churned"]
        public let bars: [Bar]
        public let months: [Month]
        /// What it adds up to, for VoiceOver and as the caption.
        public let summary: String

        /// Nil unless at least two months say how MRR moved.
        init?(_ history: [ListingDetail.MRRPoint], format: Format) {
            let points = history.filter { p in [p.newMrrCents, p.expansionMrrCents, p.contractionMrrCents, p.churnedMrrCents].contains { $0 != nil } }
            guard points.count >= 2 else { return nil }
            var bars: [Bar] = []
            var months: [Month] = []
            var totals: [Int64] = [0, 0, 0, 0]
            for p in points {
                guard let date = Format.monthDate(p.period) else { continue }
                let spokenMonth = format.month(date)
                let values = [p.newMrrCents, p.expansionMrrCents, p.contractionMrrCents, p.churnedMrrCents]
                var words: [String] = []
                for (index, value) in values.enumerated() {
                    let sign: Int64 = index < 2 ? 1 : -1
                    let name = Self.series[index]
                    guard let value else { words.append("\(name.lowercased()) n/a"); continue }
                    totals[index] += value
                    words.append("\(name.lowercased()) \(sign > 0 ? "+" : "-")\(format.money(value))")
                    bars.append(Bar(spokenMonth: spokenMonth, label: format.monthShort(date), series: name, cents: sign * value))
                }
                months.append(Month(spokenMonth: spokenMonth, spoken: "\(spokenMonth): \(words.joined(separator: ", "))"))
            }
            self.bars = bars
            self.months = months
            summary = "Over \(months.count) months: \(format.money(totals[0])) new, \(format.money(totals[1])) expansion, "
                + "\(format.money(totals[2])) contraction and \(format.money(totals[3])) churned MRR."
        }
    }

    /// Each month's revenue, the seller's stated monthly costs, and the profit left.
    public struct Profit: Hashable, Sendable {
        public static let series = ["Revenue", "Costs", "Profit"]
        public let bars: [Bar]
        public let months: [Month]
        public let summary: String
        public let note = "Costs are the seller's stated monthly running costs, the same every month."

        /// Nil without stated costs, or without any revenue.
        init?(_ history: [ListingDetail.MRRPoint], monthlyCostsCents: Int64?, format: Format) {
            guard let costs = monthlyCostsCents, history.contains(where: { $0.revenueCents > 0 }) else { return nil }
            var bars: [Bar] = []
            var months: [Month] = []
            var named: [(month: String, revenue: Int64)] = []
            for p in history {
                guard let date = Format.monthDate(p.period) else { continue }
                let spokenMonth = format.month(date)
                let values = [p.revenueCents, costs, p.revenueCents - costs]
                for (index, value) in values.enumerated() {
                    bars.append(Bar(spokenMonth: spokenMonth, label: format.monthShort(date), series: Self.series[index], cents: value))
                }
                months.append(Month(
                    spokenMonth: spokenMonth,
                    spoken: "\(spokenMonth): revenue \(format.money(values[0])), costs \(format.money(costs)), profit \(format.money(values[2]))"
                ))
                named.append((spokenMonth, p.revenueCents))
            }
            guard let first = named.first, let last = named.last else { return nil }
            self.bars = bars
            self.months = months
            summary = "Revenue went from \(format.money(first.revenue)) in \(first.month) to \(format.money(last.revenue)) in \(last.month). "
                + "Costs are \(format.money(costs)) a month, leaving \(format.money(last.revenue - costs)) profit in \(last.month)."
        }
    }
}
