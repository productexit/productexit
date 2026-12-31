import Foundation
import ProductExitKit

/// The order of the marketplace's results. Names and labels follow the web's `labels.ts`.
public enum ListingSort: String, CaseIterable, Hashable, Sendable {
    case newest
    case priceAsc = "price_asc"
    case priceDesc = "price_desc"
    case mrrDesc = "mrr_desc"
    case endingSoon = "ending_soon"
    case profitDesc = "profit_desc"
    case growthDesc = "growth_desc"

    public var label: String {
        switch self {
        case .newest: "Newest listed"
        case .priceAsc: "Price: low to high"
        case .priceDesc: "Price: high to low"
        case .mrrDesc: "Highest MRR"
        case .endingSoon: "Auctions ending soonest"
        case .profitDesc: "Highest annual profit"
        case .growthDesc: "Fastest growth"
        }
    }
}

/// The API's `BillingModel`, for listings and for the filter alike.
public enum BillingModel: String, ServerEnum {
    case subscription
    case usageBased = "usage_based"
    case seatBased = "seat_based"
    case oneTime = "one_time"
    /// Free to use. Not called `none`, which reads as a missing optional.
    case free = "none"
    case unknown

    /// What can be filtered by, in the website's order.
    public static let choices: [BillingModel] = [.subscription, .usageBased, .seatBased, .oneTime, .free]

    /// Nil for a value this app doesn't know.
    public var label: String? {
        switch self {
        case .subscription: "Subscription"
        case .usageBased: "Usage-based"
        case .seatBased: "Seat-based"
        case .oneTime: "One-time purchase"
        case .free: "None (free)"
        case .unknown: nil
        }
    }

    /// How a product charges, in a sentence, as on the website. Nil for a value this app doesn't know.
    public var phrase: String? {
        switch self {
        case .subscription, .usageBased, .seatBased: label.map { "\($0) billing" }
        case .oneTime: label
        case .free: "Free, no billing"
        case .unknown: nil
        }
    }
}

public enum ListingFormat: String, CaseIterable, Hashable, Sendable {
    case fixedPrice = "fixed_price"
    case auction

    public var label: String {
        switch self {
        case .fixedPrice: "Fixed price"
        case .auction: "Auction"
        }
    }
}

/// What someone is looking for in the marketplace: every option of `GET /api/v1/listings`, as the website's
/// `MarketplaceFilters` has them.
///
/// Prices are whole units of `currency` (dollars, euros), as typed; the API gets cents. Metric floors are percent.
public struct ListingFilter: Hashable, Sendable {
    public var text = ""
    /// Category slugs, in the order they were chosen.
    public var categories: [String] = []
    /// What is being sold, as `AssetType` slugs: a saved search may name one this app doesn't know, and dropping it
    /// would widen the search.
    public var assetTypes: [String] = []
    public var billingModels: [BillingModel] = []
    /// Nil for every stage. Only `.preRevenue` and `.postRevenue` mean anything.
    public var stage: ListingStage?
    public var format: ListingFormat?
    public var minPrice: Int64?
    public var maxPrice: Int64?
    /// What the price bounds are typed in, and prices are shown in. Nil: `ListingsAPI` uses the person's currency.
    public var currency: String?
    public var revenueVerified = false
    public var codeScanPassed = false
    public var maxChurn: Double?
    public var minNrr: Double?
    public var minGrowth: Double?
    public var minMargin: Double?
    public var techStack: [String] = []
    public var sort = ListingSort.newest

    public init() {}

    /// Only a category, as the category pages search.
    public init(category: String) {
        categories = [category]
    }

    /// The largest whole price accepted, so cents stay a safe integer (the web's `maxPriceDollars`).
    public static let maxPrice: Int64 = 1_000_000_000

    // MARK: The request

    /// The query of `GET /api/v1/listings`, without `limit` and `offset`: the same items, in the same order, as the
    /// website's `toApiQuery`.
    public var query: [URLQueryItem] {
        var items: [URLQueryItem] = []
        func add(_ name: String, _ value: String) { items.append(URLQueryItem(name: name, value: value)) }
        if !text.isEmpty { add("q", text) }
        for category in categories { add("category", category) }
        for model in billingModels where model != .unknown { add("billingModel", model.rawValue) }
        for type in assetTypes { add("assetType", type) }
        if let stage = chosenStage { add("stage", stage.rawValue) }
        if let format { add("listingType", format.rawValue) }
        if let cents = Self.cents(minPrice) { add("minPriceCents", String(cents)) }
        if let cents = Self.cents(maxPrice) { add("maxPriceCents", String(cents)) }
        if revenueVerified { add("revenueVerified", "true") }
        if codeScanPassed { add("codeScanPassed", "true") }
        if let currency { add("currency", currency) }
        if let maxChurn { add("maxChurn", Self.percentText(maxChurn)) }
        if let minNrr { add("minNrr", Self.percentText(minNrr)) }
        if let minGrowth { add("minGrowth", Self.percentText(minGrowth)) }
        if let minMargin { add("minMargin", Self.percentText(minMargin)) }
        for tech in techStack { add("techStack", tech) }
        add("sort", sort.rawValue)
        return items
    }

    /// The `query` of `POST /api/v1/me/saved-searches`: what the website's `toSavedQuery` saves for the same filter.
    public var savedSearchQuery: SavedSearchQuery {
        SavedSearchQuery(
            q: text.isEmpty ? nil : text,
            category: categories.isEmpty ? nil : categories,
            billingModel: billingModels.allSatisfy { $0 == .unknown } ? nil : billingModels.filter { $0 != .unknown }.map(\.rawValue),
            assetType: assetTypes.isEmpty ? nil : assetTypes,
            stage: chosenStage?.rawValue,
            listingType: format?.rawValue,
            techStack: techStack.isEmpty ? nil : techStack,
            minPriceCents: Self.cents(minPrice),
            maxPriceCents: Self.cents(maxPrice),
            revenueVerified: revenueVerified ? true : nil,
            codeScanPassed: codeScanPassed ? true : nil,
            // The website leaves it out, so its alerts read the bounds in each listing's own currency; search doesn't.
            currency: hasPriceBounds ? currency : nil,
            maxChurnBps: maxChurn.map(Self.basisPoints),
            minNrrBps: minNrr.map(Self.basisPoints),
            minGrowthBps: minGrowth.map(Self.basisPoints),
            minMarginBps: minMargin.map(Self.basisPoints)
        )
    }

    // MARK: What is chosen

    /// Something narrows the results: text or a chip. The order of the results doesn't, nor the currency on its own.
    public var isFiltered: Bool { !text.isEmpty || chips.contains { $0 != .sort } }

    /// A price bound above zero is set: only those are sent.
    public var hasPriceBounds: Bool { Self.cents(minPrice) != nil || Self.cents(maxPrice) != nil }

    /// As searched for someone whose prices are shown in `currency`. Bounds keep the currency they were typed in, and
    /// without one they are each listing's own: converting them now would change what they mean.
    public func priced(in currency: String?) -> ListingFilter {
        guard self.currency == nil, !hasPriceBounds else { return self }
        var filter = self
        filter.currency = currency
        return filter
    }

    /// The minimum is above the maximum: the website searches nothing until it is fixed.
    public var hasInvalidPriceRange: Bool {
        if let minPrice, let maxPrice { minPrice > maxPrice } else { false }
    }

    /// Everything but the text and the order of results back to how it starts. The website's "Clear all filters".
    /// With the bounds goes the currency they were typed in.
    public func cleared() -> ListingFilter {
        var empty = ListingFilter()
        empty.text = text
        empty.sort = sort
        return empty
    }

    /// One choice that narrows the results, shown as a removable chip.
    public enum Chip: Hashable, Sendable, Identifiable {
        case category(String)
        case assetType(String)
        case billingModel(BillingModel)
        case stage
        case format
        case price
        case revenueVerified
        case codeScanPassed
        case maxChurn, minNrr, minGrowth, minMargin
        case tech(String)
        case sort

        public var id: Self { self }
    }

    /// In the order the sheet shows them, the order of results last.
    public var chips: [Chip] {
        var chips: [Chip] = categories.map(Chip.category)
        chips += assetTypes.map(Chip.assetType)
        chips += billingModels.map(Chip.billingModel)
        if chosenStage != nil { chips.append(.stage) }
        if format != nil { chips.append(.format) }
        if hasPriceBounds { chips.append(.price) }
        if revenueVerified { chips.append(.revenueVerified) }
        if codeScanPassed { chips.append(.codeScanPassed) }
        if maxChurn != nil { chips.append(.maxChurn) }
        if minNrr != nil { chips.append(.minNrr) }
        if minGrowth != nil { chips.append(.minGrowth) }
        if minMargin != nil { chips.append(.minMargin) }
        chips += techStack.map(Chip.tech)
        if sort != .newest { chips.append(.sort) }
        return chips
    }

    public func removing(_ chip: Chip) -> ListingFilter {
        var filter = self
        switch chip {
        case .category(let slug): filter.categories.removeAll { $0 == slug }
        case .assetType(let slug): filter.assetTypes.removeAll { $0 == slug }
        case .billingModel(let model): filter.billingModels.removeAll { $0 == model }
        case .stage: filter.stage = nil
        case .format: filter.format = nil
        case .price: filter.minPrice = nil; filter.maxPrice = nil; filter.currency = nil
        case .revenueVerified: filter.revenueVerified = false
        case .codeScanPassed: filter.codeScanPassed = false
        case .maxChurn: filter.maxChurn = nil
        case .minNrr: filter.minNrr = nil
        case .minGrowth: filter.minGrowth = nil
        case .minMargin: filter.minMargin = nil
        case .tech(let name): filter.techStack.removeAll { $0 == name }
        case .sort: filter.sort = .newest
        }
        return filter
    }

    /// What a chip says.
    /// - Parameters:
    ///   - categoryName: the category's name, from `GET /categories` when it has loaded.
    ///   - currency: what the price bounds are in, when `currency` is nil.
    public func label(
        for chip: Chip, categoryName: (String) -> String = CategoryName.label, currency fallback: String? = nil,
        locale: Locale = .current
    ) -> String {
        switch chip {
        case .category(let slug): return categoryName(slug)
        case .assetType(let slug): return AssetType.label(slug)
        case .billingModel(let model): return model.label ?? model.rawValue
        case .stage: return chosenStage?.label ?? ""
        case .format: return format?.label ?? ""
        case .price:
            let amount = { (value: Int64) in Self.priceText(value, currency: currency ?? fallback, locale: locale) }
            switch (minPrice.flatMap(Self.positive), maxPrice.flatMap(Self.positive)) {
            case let (min?, max?): return "\(amount(min))–\(amount(max))"
            case let (min?, nil): return "Over \(amount(min))"
            case let (nil, max?): return "Under \(amount(max))"
            case (nil, nil): return ""
            }
        case .revenueVerified: return "Verified revenue"
        case .codeScanPassed: return "Code scan passed"
        case .maxChurn: return "Churn ≤ \(Self.percentText(maxChurn ?? 0))%"
        case .minNrr: return "NRR ≥ \(Self.percentText(minNrr ?? 0))%"
        case .minGrowth: return "Growth ≥ \(Self.percentText(minGrowth ?? 0))%"
        case .minMargin: return "Margin ≥ \(Self.percentText(minMargin ?? 0))%"
        case .tech(let name): return name
        case .sort: return sort.label
        }
    }

    // MARK: Typing

    /// A whole price from what was typed, ignoring anything but digits, as the web's `parseDollars`. Nil when empty
    /// or too large.
    public static func price(from text: String) -> Int64? {
        let digits = text.filter { $0.isASCII && $0.isNumber }
        guard !digits.isEmpty, let value = Int64(digits), value <= maxPrice else { return nil }
        return value
    }

    /// A percentage such as "2.5" or "-5", as the web's `parsePercent`. Nil when empty or not a number.
    /// - Parameter locale: whose decimal separator the keyboard types ("2,5" in France); a point always works.
    public static func percent(from text: String, locale: Locale = Locale(identifier: "en_US_POSIX")) -> Double? {
        var trimmed = text.trimmingCharacters(in: .whitespaces)
        if let separator = locale.decimalSeparator, separator != "." { trimmed = trimmed.replacing(separator, with: ".") }
        guard !trimmed.isEmpty, let value = Double(trimmed), value.isFinite, abs(value) <= 100_000 else { return nil }
        return value
    }

    /// As JavaScript's `String(n)` writes it: "3", "2.5", "-0.25".
    public static func percentText(_ value: Double) -> String {
        if value == value.rounded(), abs(value) < 1e15 { return String(Int64(value)) }
        return String(value)
    }

    // MARK: Plumbing

    private var chosenStage: ListingStage? { stage == .unknown ? nil : stage }

    private static func positive(_ value: Int64) -> Int64? { value > 0 ? value : nil }

    /// The website sends a bound only above zero.
    private static func cents(_ whole: Int64?) -> Int64? { whole.flatMap(positive).map { $0 * 100 } }

    /// `Math.round(percent * 100)`: halves go up, also below zero.
    private static func basisPoints(_ percent: Double) -> Int {
        let value = percent * 100, below = value.rounded(.down)
        return Int(value - below >= 0.5 ? below + 1 : below)
    }

    private static func priceText(_ whole: Int64, currency: String?, locale: Locale) -> String {
        guard let currency else { return whole.formatted(.number.locale(locale)) }
        return whole.formatted(.currency(code: currency).precision(.fractionLength(0)).locale(locale))
    }
}

/// The saved-search body's `query`, named as `GET /api/v1/listings` names them. Nil fields are left out.
public struct SavedSearchQuery: Codable, Hashable, Sendable {
    public var q: String?
    public var category: [String]?
    public var billingModel: [String]?
    public var assetType: [String]?
    public var stage: String?
    public var listingType: String?
    public var techStack: [String]?
    public var minPriceCents: Int64?
    public var maxPriceCents: Int64?
    public var revenueVerified: Bool?
    public var codeScanPassed: Bool?
    /// What the price bounds are in. Only with a bound.
    public var currency: String?
    public var maxChurnBps: Int?
    public var minNrrBps: Int?
    public var minGrowthBps: Int?
    public var minMarginBps: Int?
}

/// A category's name from its slug, for when `GET /categories` hasn't said: "food_and_beverage" is "Food & beverage".
public enum CategoryName {
    public static func label(_ slug: String) -> String {
        let words = slug.replacing("_and_", with: " & ").replacing("_", with: " ")
        return words.prefix(1).uppercased() + words.dropFirst()
    }
}

/// The filter sheet's choices while they are made: the typed fields as typed, each with what is wrong with it.
public struct FilterDraft: Equatable, Sendable {
    public enum Field: Hashable, CaseIterable, Sendable {
        case minPrice, maxPrice, maxChurn, minNrr, minGrowth, minMargin
    }

    /// The choices, with the typed fields that can be read.
    public private(set) var filter: ListingFilter
    /// What price bounds are typed in: those already applied keep theirs, new ones take the person's. Nil: each
    /// listing's own currency.
    public let currency: String?
    private var texts: [Field: String]
    private let locale: Locale

    /// - Parameter currency: what the person's prices are shown in, as the search last sent it.
    public init(_ applied: ListingFilter, currency: String? = nil, locale: Locale = .current) {
        filter = applied
        self.currency = applied.hasPriceBounds ? applied.currency : (applied.currency ?? currency)
        self.locale = locale
        texts = [:]
        for field in Field.allCases {
            texts[field] = switch field {
            case .minPrice: applied.minPrice.map(String.init) ?? ""
            case .maxPrice: applied.maxPrice.map(String.init) ?? ""
            case .maxChurn: applied.maxChurn.map(ListingFilter.percentText) ?? ""
            case .minNrr: applied.minNrr.map(ListingFilter.percentText) ?? ""
            case .minGrowth: applied.minGrowth.map(ListingFilter.percentText) ?? ""
            case .minMargin: applied.minMargin.map(ListingFilter.percentText) ?? ""
            }
        }
    }

    /// The choices that aren't typed. Setting it keeps the typed fields.
    public var choices: ListingFilter {
        get { filter }
        set {
            filter = newValue
            for field in Field.allCases { read(field) }
        }
    }

    public subscript(text field: Field) -> String {
        get { texts[field] ?? "" }
        set {
            texts[field] = newValue
            read(field)
        }
    }

    /// The server's own bounds, in percent.
    private static let ranges: [Field: (min: Double, max: Double, name: String)] = [
        .maxChurn: (0, 100, "Churn"), .minNrr: (0, 1000, "Net revenue retention"),
        .minGrowth: (-100, 10_000, "Growth"), .minMargin: (-1000, 100, "Margin"),
    ]

    /// What is wrong with each typed field.
    public var problems: [Field: String] {
        var problems: [Field: String] = [:]
        for field in [Field.minPrice, .maxPrice] {
            let text = self[text: field].trimmingCharacters(in: .whitespaces)
            guard !text.isEmpty, ListingFilter.price(from: text) == nil else { continue }
            problems[field] = text.contains(where: { $0.isASCII && $0.isNumber })
                ? "Enter at most \(ListingFilter.maxPrice.formatted(.number.locale(locale)))." : "Enter a whole number."
        }
        if problems.isEmpty, filter.hasInvalidPriceRange { problems[.maxPrice] = "Min price is higher than max price." }
        for (field, range) in Self.ranges {
            let text = self[text: field].trimmingCharacters(in: .whitespaces)
            guard !text.isEmpty else { continue }
            guard let value = ListingFilter.percent(from: text, locale: locale) else {
                problems[field] = "Enter a percentage, such as 2.5."
                continue
            }
            if value < range.min || value > range.max {
                let low = ListingFilter.percentText(range.min), high = ListingFilter.percentText(range.max)
                problems[field] = "\(range.name) must be between \(low)% and \(high)%."
            }
        }
        return problems
    }

    /// The filter to apply. Nil while a field is wrong.
    /// The bounds carry the currency they were typed in, so the label, the chips and every page agree.
    public var result: ListingFilter? {
        guard problems.isEmpty else { return nil }
        var result = filter
        result.currency = result.hasPriceBounds ? currency : nil
        return result
    }

    /// Everything in the sheet back to how it starts, the order of results included. The search text stays.
    public mutating func reset() {
        var empty = ListingFilter()
        empty.text = filter.text
        self = FilterDraft(empty, currency: currency, locale: locale)
    }

    private mutating func read(_ field: Field) {
        let text = self[text: field]
        switch field {
        case .minPrice: filter.minPrice = ListingFilter.price(from: text)
        case .maxPrice: filter.maxPrice = ListingFilter.price(from: text)
        case .maxChurn: filter.maxChurn = ListingFilter.percent(from: text, locale: locale)
        case .minNrr: filter.minNrr = ListingFilter.percent(from: text, locale: locale)
        case .minGrowth: filter.minGrowth = ListingFilter.percent(from: text, locale: locale)
        case .minMargin: filter.minMargin = ListingFilter.percent(from: text, locale: locale)
        }
    }
}
