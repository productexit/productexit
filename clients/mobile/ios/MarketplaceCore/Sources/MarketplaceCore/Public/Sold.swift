import Foundation
import Observation
import ProductExitKit

/// A business that sold on Product Exit, as public as its seller chose. The server leaves out hidden sales, and the name
/// and exact price of anonymous ones (an NDA that hides the business's identity makes a sale anonymous).
public struct SoldSale: Decodable, Hashable, Identifiable, Sendable {
    public enum Visibility: String, ServerEnum { case full, anonymous, unknown }

    public enum Badge: String, ServerEnum {
        case revenue, codeScan = "code_scan", domain, traffic, unknown

        public var label: String? {
            switch self {
            case .revenue: "Revenue verified"
            case .codeScan: "Code scanned"
            case .domain: "Domain verified"
            case .traffic: "Traffic verified"
            case .unknown: nil
            }
        }
    }

    /// The deal's.
    public let id: String
    public let visibility: Visibility
    let name: String?
    let priceCents: Int64?
    public let currency: String
    public let category: String
    public let categoryLabel: String
    public let businessModel: String
    /// A range in the sale's currency, such as "$5k–$10k/month", or "Pre-revenue".
    public let mrrBand: String
    public let priceBand: String
    let multipleX100: Int?
    public let daysToSell: Int?
    public let completedOn: Date
    public let badges: [Badge]

    /// Only a full sale is named. Anything else is its category, whatever else came with it.
    public var title: String {
        if visibility == .full, let name, !name.isEmpty { return name }
        return "\(categoryLabel) software business"
    }

    /// Whether `price` is the exact figure rather than a range.
    public var isPriceExact: Bool { visibility == .full && priceCents != nil }

    /// The exact price of a full sale, otherwise the range it falls in.
    public func price(locale: Locale = .current) -> String {
        guard isPriceExact, let priceCents else { return priceBand }
        return Money(cents: priceCents, currency: currency).formatted(trimZeroFraction: true, locale: locale)
    }

    /// "3.20x annual revenue", or nil when it had no revenue.
    public var multiple: String? { multipleX100.map { "\(SoldText.multiple($0)) annual revenue" } }

    /// "seat based" for "seat_based".
    public var businessModelText: String { businessModel.replacing("_", with: " ") }

    public var badgeLabels: [String] { badges.compactMap(\.label) }
}

/// One category's public sales.
public struct SoldCategoryStats: Decodable, Hashable, Identifiable, Sendable {
    public let category: String
    public let label: String
    public let sampleSize: Int
    let medianMultipleX100: Int?
    public let medianDaysToSell: Int?

    public var id: String { category }
}

/// Every category's sales, and how many a category needs before its medians are shown.
public struct SoldAggregates: Decodable, Equatable, Sendable {
    public let categories: [SoldCategoryStats]
    public let minSample: Int

    /// Categories with at least one public sale.
    public var withSales: [SoldCategoryStats] { categories.filter { $0.sampleSize > 0 } }

    /// "3.20x", or "Needs 5 sales" below the minimum sample.
    public func medianMultiple(_ stats: SoldCategoryStats) -> String {
        guard stats.sampleSize >= minSample, let median = stats.medianMultipleX100 else { return "Needs \(minSample) sales" }
        return SoldText.multiple(median)
    }

    /// "42 days", or nil below the minimum sample.
    public func medianDays(_ stats: SoldCategoryStats) -> String? {
        guard stats.sampleSize >= minSample, let days = stats.medianDaysToSell else { return nil }
        return SoldText.days(days)
    }
}

/// A success story both sides agreed to publish.
public struct CaseStudy: Decodable, Hashable, Identifiable, Sendable {
    public struct Quote: Decodable, Hashable, Sendable {
        public let text: String
        public let author: String
        public let role: String

        /// "Sam Lee, Founder".
        public var byline: String { role.isEmpty ? author : "\(author), \(role)" }
    }

    public struct Event: Decodable, Hashable, Sendable {
        public let at: Date
        public let label: String
    }

    public let id: String
    public let headline: String
    public let summary: String
    public let quotes: [Quote]
    public let timeline: [Event]
    let multipleX100: Int?
    public let sale: SoldSale

    /// The summary's paragraphs, which blank lines separate.
    public var paragraphs: [String] {
        summary.split(separator: /\n\s*\n/).map { $0.trimmingCharacters(in: .whitespacesAndNewlines) }.filter { !$0.isEmpty }
    }

    /// The first 160 characters, for a list.
    public var excerpt: String { summary.count > 160 ? "\(summary.prefix(160))…" : summary }

    /// "Analytics software business sold for $50k–$100k · 3.20x annual revenue · 42 days to sell."
    public func outcome(locale: Locale = .current) -> String {
        var parts = ["\(sale.title) sold for \(sale.price(locale: locale))"]
        if let multipleX100 { parts.append("\(SoldText.multiple(multipleX100)) annual revenue") }
        if let days = sale.daysToSell { parts.append("\(SoldText.days(days)) to sell") }
        return parts.joined(separator: " · ") + "."
    }
}

enum SoldText {
    /// 320 is "3.20x".
    static func multiple(_ x100: Int) -> String {
        let sign = x100 < 0 ? "-" : ""
        let value = x100.magnitude
        return "\(sign)\(value / 100).\(String(format: "%02d", value % 100))x"
    }

    static func days(_ days: Int) -> String { days == 1 ? "1 day" : "\(days) days" }

    static func sales(_ count: Int) -> String { count == 1 ? "1 sale" : "\(count) sales" }
}

/// The public sales: `GET /api/v1/sold…`. No account needed.
public struct SoldAPI: Sendable {
    private let client: APIClient

    public init(client: APIClient) { self.client = client }

    /// Newest first. Nil for every category.
    public func sales(category: String?) async throws -> [SoldSale] {
        struct Answer: Decodable { let sales: [SoldSale] }
        let query = category.map { [URLQueryItem(name: "category", value: $0)] } ?? []
        let answer: Answer = try await client.get("/api/v1/sold", query: query)
        return answer.sales
    }

    public func sale(id: String) async throws -> SoldSale {
        struct Answer: Decodable { let sale: SoldSale }
        let answer: Answer = try await client.get("/api/v1/sold/\(PathSegment.escaped(id))")
        return answer.sale
    }

    public func aggregates() async throws -> SoldAggregates { try await client.get("/api/v1/sold/aggregates") }

    public func stories() async throws -> [CaseStudy] {
        struct Answer: Decodable { let stories: [CaseStudy] }
        let answer: Answer = try await client.get("/api/v1/sold/stories")
        return answer.stories
    }

    public func story(id: String) async throws -> CaseStudy {
        struct Answer: Decodable { let story: CaseStudy }
        let answer: Answer = try await client.get("/api/v1/sold/stories/\(PathSegment.escaped(id))")
        return answer.story
    }
}

/// The Sold screen: sales in a category or all of them, the category medians, and the success stories.
@MainActor
@Observable
public final class SoldSales {
    public private(set) var sales = Loadable<[SoldSale]>.loading
    public private(set) var aggregates = Loadable<SoldAggregates>.loading
    /// Empty when there are none, or they couldn't load: the screen does without them.
    public private(set) var stories: [CaseStudy] = []
    /// Nil for every category.
    public private(set) var category: String?
    /// Why the sales couldn't be read again, while older ones stay on screen.
    public private(set) var reloadError: String?

    @ObservationIgnored private let api: SoldAPI
    /// Goes up with every load of the sales: only the newest answer is shown.
    @ObservationIgnored private var latest = 0

    public init(client: APIClient) { api = SoldAPI(client: client) }

    /// No public sale anywhere yet: one message instead of an empty table and an empty list.
    public var isNothingSold: Bool {
        guard let aggregates = aggregates.value else { return false }
        return aggregates.withSales.isEmpty && stories.isEmpty
    }

    /// What the category filter offers, with its label.
    public var categories: [SoldCategoryStats] { aggregates.value?.categories ?? [] }

    /// What the category picker offers: categories with public sales first, with how many, then the rest.
    public var categoryChoices: [(category: String, label: String)] {
        let withSales = categories.filter { $0.sampleSize > 0 }.map { ($0.category, "\($0.label) (\(SoldText.sales($0.sampleSize)))") }
        let without = categories.filter { $0.sampleSize <= 0 }.map { ($0.category, "\($0.label) (no sales yet)") }
        return withSales + without
    }

    public var categoryLabel: String? {
        category.map { chosen in categories.first { $0.category == chosen }?.label ?? chosen }
    }

    /// Everything, for the first appearance and pull to refresh.
    public func load() async {
        async let sales: Void = loadSales()
        async let aggregates: Void = loadAggregates()
        async let stories: Void = loadStories()
        _ = await (sales, aggregates, stories)
    }

    /// Nil for every category. An answer for the one chosen before is dropped.
    public func show(category: String?) async {
        guard category != self.category else { return }
        self.category = category
        sales = .loading
        reloadError = nil
        await loadSales()
    }

    private func loadSales() async {
        latest += 1
        let mine = latest
        let category = category
        if case .failed = sales { sales = .loading }
        do {
            // Its own task, as in `Loader`: changing state can remove the view that started it.
            let found = try await Task { [api] in try await api.sales(category: category) }.value
            guard mine == latest else { return }
            reloadError = nil
            sales = .loaded(found)
        } catch is CancellationError {
        } catch {
            guard mine == latest else { return }
            if sales.value == nil { sales = .failed(message: error.userMessage) } else { reloadError = error.userMessage }
        }
    }

    private func loadAggregates() async {
        do {
            aggregates = .loaded(try await Task { [api] in try await api.aggregates() }.value)
        } catch is CancellationError {
        } catch {
            if aggregates.value == nil { aggregates = .failed(message: error.userMessage) }
        }
    }

    private func loadStories() async {
        if let found = try? await Task(operation: { [api] in try await api.stories() }).value { stories = found }
    }
}
