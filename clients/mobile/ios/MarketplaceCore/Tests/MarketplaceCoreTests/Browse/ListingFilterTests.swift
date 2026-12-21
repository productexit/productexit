import Foundation
import Testing
@testable import MarketplaceCore

/// The expected values are what the website's own `toApiQuery` and `toSavedQuery` return for the same choices
/// (run with node on `features/marketplace/filters.ts` and `features/watch/search-query.ts`).
@Suite struct ListingFilterTests {
    private func items(_ query: String) -> [URLQueryItem] {
        query.split(separator: "&").map { pair in
            let parts = pair.split(separator: "=", maxSplits: 1).map { String($0).replacing("+", with: " ") }
            return URLQueryItem(name: parts[0], value: parts[1].removingPercentEncoding)
        }
    }

    private var everything: ListingFilter {
        var filter = ListingFilter()
        filter.text = "crm"
        filter.categories = ["developer_tools", "food_and_beverage"]
        filter.billingModels = [.subscription, .seatBased]
        filter.stage = .postRevenue
        filter.format = .auction
        filter.minPrice = 50_000
        filter.maxPrice = 90_000
        filter.revenueVerified = true
        filter.codeScanPassed = true
        filter.currency = "EUR"
        filter.maxChurn = 2.5
        filter.minNrr = 100
        filter.minGrowth = -5
        filter.minMargin = 0.125
        filter.techStack = ["Go", "React Native"]
        filter.sort = .mrrDesc
        return filter
    }

    @Test func anEmptyFilterSendsOnlyTheSort() {
        #expect(ListingFilter().query == [URLQueryItem(name: "sort", value: "newest")])
        #expect(ListingFilter().savedSearchQuery == SavedSearchQuery())
        #expect(!ListingFilter().isFiltered && ListingFilter().chips.isEmpty)
    }

    @Test func everyChoiceIsSentAsTheWebsiteSendsIt() {
        // Repeated categories, billing models and technologies; price bounds in cents with the currency they're in.
        let web = "q=crm&category=developer_tools&category=food_and_beverage&billingModel=subscription&billingModel=seat_based"
            + "&stage=post_revenue&listingType=auction&minPriceCents=5000000&maxPriceCents=9000000&revenueVerified=true"
            + "&codeScanPassed=true&currency=EUR&maxChurn=2.5&minNrr=100&minGrowth=-5&minMargin=0.125&techStack=Go"
            + "&techStack=React+Native&sort=mrr_desc"
        #expect(everything.query == items(web))
    }

    @Test func eachChoiceOnItsOwn() {
        func only(_ change: (inout ListingFilter) -> Void) -> [URLQueryItem] {
            var filter = ListingFilter()
            change(&filter)
            return Array(filter.query.dropLast())
        }
        #expect(only { $0.text = "crm" } == items("q=crm"))
        #expect(only { $0.categories = ["legal"] } == items("category=legal"))
        #expect(only { $0.billingModels = [.usageBased] } == items("billingModel=usage_based"))
        #expect(only { $0.stage = .preRevenue } == items("stage=pre_revenue"))
        #expect(only { $0.stage = .unknown } == [])
        #expect(only { $0.format = .fixedPrice } == items("listingType=fixed_price"))
        #expect(only { $0.maxPrice = 10 } == items("maxPriceCents=1000"))
        #expect(only { $0.revenueVerified = true } == items("revenueVerified=true"))
        #expect(only { $0.codeScanPassed = true } == items("codeScanPassed=true"))
        #expect(only { $0.techStack = ["Go"] } == items("techStack=Go"))
    }

    @Test func boundsOfZeroAreNotSent() {
        var filter = ListingFilter()
        filter.minPrice = 0
        filter.maxPrice = 0
        #expect(filter.query == items("sort=newest"))
        #expect(filter.savedSearchQuery == SavedSearchQuery())
        #expect(filter.chips.isEmpty)
    }

    @Test func percentagesAreWrittenAndRoundedAsTheWebsiteDoes() throws {
        var filter = ListingFilter()
        filter.maxChurn = 2.505
        filter.minNrr = 0
        filter.minGrowth = -2.505
        filter.minMargin = -0.5
        #expect(filter.query == items("maxChurn=2.505&minNrr=0&minGrowth=-2.505&minMargin=-0.5&sort=newest"))
        let saved = filter.savedSearchQuery
        #expect([saved.maxChurnBps, saved.minNrrBps, saved.minGrowthBps, saved.minMarginBps] == [251, 0, -250, -50])
    }

    @Test(arguments: [
        ListingSort.newest, .priceAsc, .priceDesc, .mrrDesc, .endingSoon, .profitDesc, .growthDesc,
    ].enumerated().map { ($0.offset, $0.element) })
    func sortNames(index: Int, sort: ListingSort) {
        let names = ["newest", "price_asc", "price_desc", "mrr_desc", "ending_soon", "profit_desc", "growth_desc"]
        #expect(ListingSort.allCases[index] == sort && sort.rawValue == names[index])
        var filter = ListingFilter()
        filter.sort = sort
        #expect(filter.query == [URLQueryItem(name: "sort", value: names[index])])
    }

    @Test func sortsAndLabelsMatchTheWebsite() throws {
        let web = try String(contentsOf: repository.appending(path: "clients/web/src/features/marketplace/labels.ts"), encoding: .utf8)
        let labels = web.matches(of: /case '([a-z_]+)':\s+return '([^']+)'/).map { (String($0.1), String($0.2)) }
        for sort in ListingSort.allCases {
            #expect(labels.contains { $0 == (sort.rawValue, sort.label) }, "\(sort)")
        }
        for model in BillingModel.choices { #expect(labels.contains { $0 == (model.rawValue, model.label) }) }
        #expect(BillingModel.unknown.label == nil)
        let contract = try String(contentsOf: repository.appending(path: "server/api/openapi.yaml"), encoding: .utf8)
        let billing = try #require(contract.firstMatch(of: /\ \ \ \ BillingModel:\n      type: string\n      enum: \[([^\]]*)\]/)).1
        #expect(billing.split(separator: ", ").map(String.init) == BillingModel.choices.map(\.rawValue))
        #expect(ListingStage.preRevenue.label == "Pre-revenue" && ListingStage.unknown.label == nil)
        for format in ListingFormat.allCases { #expect(labels.contains { $0 == (format.rawValue, format.label) }) }
        let schemas = try String(contentsOf: repository.appending(path: "clients/web/src/features/marketplace/schemas.ts"), encoding: .utf8)
        let sorts = try #require(schemas.firstMatch(of: /listingSortSchema = z\.enum\(\[([^\]]*)\]\)/)).1
            .matches(of: /'([a-z_]+)'/).map { String($0.1) }
        #expect(sorts == ListingSort.allCases.map(\.rawValue))
    }

    @Test func savesWhatTheWebsiteSaves() throws {
        let encoder = JSONEncoder()
        let ours = try JSONSerialization.jsonObject(with: encoder.encode(everything.savedSearchQuery)) as? NSDictionary
        let web = #"{"q":"crm","category":["developer_tools","food_and_beverage"],"billingModel":["subscription","seat_based"],"stage":"post_revenue","listingType":"auction","techStack":["Go","React Native"],"minPriceCents":5000000,"maxPriceCents":9000000,"revenueVerified":true,"codeScanPassed":true,"maxChurnBps":250,"minNrrBps":10000,"minGrowthBps":-500,"minMarginBps":13}"#
        let theirs = try JSONSerialization.jsonObject(with: Data(web.utf8)) as? NSDictionary
        let theirsWithCurrency = (theirs?.mutableCopy() as? NSMutableDictionary)
        theirsWithCurrency?["currency"] = "EUR" // the bounds' currency, which the website leaves out
        #expect(ours == theirsWithCurrency)
        #expect(String(decoding: try encoder.encode(ListingFilter().savedSearchQuery), as: UTF8.self) == "{}")
    }

    @Test func chipsCanEachBeRemoved() {
        let filter = everything
        #expect(filter.chips == [
            .category("developer_tools"), .category("food_and_beverage"), .billingModel(.subscription),
            .billingModel(.seatBased), .stage, .format, .price, .revenueVerified, .codeScanPassed, .maxChurn, .minNrr,
            .minGrowth, .minMargin, .tech("Go"), .tech("React Native"), .sort,
        ])
        for chip in filter.chips {
            let left = filter.removing(chip)
            #expect(!left.chips.contains(chip) && left.chips.count == filter.chips.count - 1, "\(chip)")
        }
        let cleared = filter.cleared()
        #expect(cleared.chips == [.sort] && cleared.text == "crm" && cleared.currency == nil)
        #expect(cleared.isFiltered) // the text still narrows it
        var sortedOnly = ListingFilter()
        sortedOnly.sort = .priceAsc
        #expect(!sortedOnly.isFiltered)
    }

    @Test func chipLabels() {
        let us = Locale(identifier: "en_US")
        var filter = everything
        filter.currency = nil
        #expect(filter.label(for: .price, currency: "USD", locale: us) == "$50,000–$90,000")
        filter.maxPrice = nil
        #expect(filter.label(for: .price, currency: "USD", locale: us) == "Over $50,000")
        filter.minPrice = nil
        filter.maxPrice = 900
        #expect(filter.label(for: .price, locale: us) == "Under 900")
        #expect(filter.label(for: .category("food_and_beverage")) == "Food & beverage")
        #expect(filter.label(for: .category("legal"), categoryName: { _ in "Law" }) == "Law")
        #expect(filter.label(for: .stage) == "Post-revenue")
        #expect(filter.label(for: .minGrowth) == "Growth ≥ -5%")
        #expect(filter.label(for: .maxChurn) == "Churn ≤ 2.5%")
        #expect(filter.label(for: .sort) == "Highest MRR")
    }

    @Test func readsWhatIsTypedAsTheWebsiteDoes() {
        #expect(ListingFilter.price(from: "50,000") == 50_000)
        #expect(ListingFilter.price(from: "$ 1 2") == 12)
        #expect(ListingFilter.price(from: "") == nil && ListingFilter.price(from: "abc") == nil)
        #expect(ListingFilter.price(from: "1000000000") == 1_000_000_000)
        #expect(ListingFilter.price(from: "1000000001") == nil)
        #expect(ListingFilter.price(from: "٣") == nil) // only ASCII digits, as /[^\d]/ keeps
        #expect(ListingFilter.percent(from: " 2.5 ") == 2.5)
        #expect(ListingFilter.percent(from: "-5") == -5)
        #expect(ListingFilter.percent(from: "") == nil && ListingFilter.percent(from: "x") == nil)
        #expect(ListingFilter.percent(from: "100001") == nil && ListingFilter.percent(from: "inf") == nil)
    }

    @Test func aPriceRangeTheWrongWayRound() {
        var filter = ListingFilter()
        filter.minPrice = 10
        filter.maxPrice = 5
        #expect(filter.hasInvalidPriceRange)
        filter.maxPrice = nil
        #expect(!filter.hasInvalidPriceRange)
    }

    @Test func theDraftKeepsWhatIsTypedAndSaysWhatIsWrongOnTheField() {
        let us = Locale(identifier: "en_US")
        var applied = ListingFilter()
        applied.text = "crm"
        applied.minPrice = 5
        applied.maxChurn = 2.5
        var draft = FilterDraft(applied, locale: us)
        #expect(draft[text: .minPrice] == "5" && draft[text: .maxChurn] == "2.5" && draft == FilterDraft(applied, locale: us))
        draft[text: .maxPrice] = "3"
        #expect(draft.problems == [.maxPrice: "Min price is higher than max price."] && draft.result == nil)
        draft[text: .maxPrice] = "1000000001"
        #expect(draft.problems == [.maxPrice: "Enter at most 1,000,000,000."])
        draft[text: .maxPrice] = "abc"
        #expect(draft.problems == [.maxPrice: "Enter a whole number."])
        draft[text: .maxPrice] = ""
        draft[text: .minGrowth] = "-101"
        draft[text: .minNrr] = "x"
        #expect(draft.problems == [.minGrowth: "Growth must be between -100% and 10000%.", .minNrr: "Enter a percentage, such as 2.5."])
        draft[text: .minGrowth] = "-5"
        draft[text: .minNrr] = ""
        var choices = draft.choices
        choices.categories = ["legal"]
        choices.minGrowth = 99 // the typed field wins
        draft.choices = choices
        let result = draft.result
        #expect(result?.minGrowth == -5 && result?.categories == ["legal"] && result?.minPrice == 5 && result?.maxPrice == nil)
        draft.reset()
        #expect(draft.result == {
            var empty = ListingFilter()
            empty.text = "crm"
            return empty
        }())
        #expect(draft[text: .minPrice] == "")
    }

    @Test func percentagesTypedWithTheDevicesDecimalComma() {
        let france = Locale(identifier: "fr_FR")
        #expect(ListingFilter.percent(from: "2,5", locale: france) == 2.5)
        #expect(ListingFilter.percent(from: "2.5", locale: france) == 2.5)
        #expect(ListingFilter.percent(from: "2,5") == nil)
        var draft = FilterDraft(ListingFilter(), locale: france)
        draft[text: .maxChurn] = "1,5"
        #expect(draft.result?.maxChurn == 1.5)
    }

    /// Alerts read the bounds in the currency they were typed in, as search does.
    @Test func aSavedSearchWithPriceBoundsKeepsTheirCurrency() {
        var filter = ListingFilter()
        filter.currency = "EUR"
        #expect(filter.savedSearchQuery.currency == nil) // no bounds, no currency
        filter.maxPrice = 90_000
        #expect(filter.savedSearchQuery.currency == "EUR")
        #expect(filter.label(for: .price, locale: Locale(identifier: "en_US")) == "Under €90,000")
        #expect(filter.query.contains(URLQueryItem(name: "currency", value: "EUR")))
        #expect(filter.removing(.price).currency == nil)
    }

    @Test func theDraftStampsTheCurrencyItsBoundsAreTypedIn() {
        var draft = FilterDraft(ListingFilter(), currency: "EUR")
        #expect(draft.currency == "EUR")
        #expect(draft.result?.currency == nil) // without bounds the search picks the person's currency
        draft[text: .minPrice] = "500"
        #expect(draft.result?.currency == "EUR")
        draft[text: .minPrice] = ""
        #expect(draft.result?.currency == nil)
        // Bounds already applied keep the currency they were typed in.
        var applied = ListingFilter()
        applied.minPrice = 5
        applied.currency = "GBP"
        #expect(FilterDraft(applied, currency: "EUR").currency == "GBP")
        #expect(FilterDraft(applied, currency: "EUR").result?.currency == "GBP")
        // Without a known currency they are each listing's own, and none is sent.
        var unknown = FilterDraft(ListingFilter(), currency: nil)
        unknown[text: .maxPrice] = "9"
        #expect(unknown.result?.currency == nil)
        #expect(unknown.result?.priced(in: "EUR").currency == nil)
    }

    @Test func aSearchIsPricedInThePersonsCurrencyUnlessItsBoundsSayOtherwise() {
        #expect(ListingFilter().priced(in: "EUR").currency == "EUR")
        #expect(ListingFilter().priced(in: nil).currency == nil)
        var bounded = ListingFilter()
        bounded.minPrice = 1
        #expect(bounded.priced(in: "EUR").currency == nil)
        bounded.currency = "GBP"
        #expect(bounded.priced(in: "EUR").currency == "GBP")
    }
}
