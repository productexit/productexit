import Foundation
import ProductExitKit
import Testing
@testable import MarketplaceCore

func saleJSON(
    id: String = "d1", visibility: String = "anonymous", name: String? = nil, price: Int64? = nil, category: String = "analytics",
    multiple: Int? = 320, days: Int? = 42, badges: [String] = ["revenue", "domain"]
) -> String {
    let name = name.map { #""\#($0)""# } ?? "null"
    return #"""
    {"id":"\#(id)","visibility":"\#(visibility)","name":\#(name),"priceCents":\#(price.map(String.init) ?? "null"),
    "currency":"USD","category":"\#(category)","categoryLabel":"Analytics","businessModel":"seat_based",
    "mrrBand":"$5k–$10k/month","priceBand":"$50k–$100k","multipleX100":\#(multiple.map(String.init) ?? "null"),
    "daysToSell":\#(days.map(String.init) ?? "null"),"completedOn":"2026-11-02T10:00:00Z","badges":[\#(badges.map { #""\#($0)""# }.joined(separator: ","))]}
    """#
}

private func sales(_ rows: String...) -> HTTPResponse { .json(#"{"sales":[\#(rows.joined(separator: ","))]}"#) }

private func decode<T: Decodable>(_ json: String) throws -> T { try APIJSON.decoder().decode(T.self, from: Data(json.utf8)) }

private func aggregates(sample: Int, median: Int?, minSample: Int = 5) -> HTTPResponse {
    .json(#"""
    {"categories":[{"category":"analytics","label":"Analytics","sampleSize":\#(sample),"medianMultipleX100":\#(median.map(String.init) ?? "null"),
    "medianDaysToSell":\#(median == nil ? "null" : "30")},
    {"category":"crm","label":"CRM","sampleSize":0,"medianMultipleX100":null,"medianDaysToSell":null}],"minSample":\#(minSample)}
    """#)
}

private let story = #"""
{"id":"s1","dealId":"d1","dealRef":"PE-1","headline":"From side project to sale","summary":"First part.\n\n  Second part.  \n\n",
"quotes":[{"text":"Smooth.","author":"Sam","role":"Seller"},{"text":"Great.","author":"Ana","role":""}],
"timeline":[{"at":"2026-10-01T00:00:00Z","label":"Listed"}],"multipleX100":320,"publishedAt":"2026-11-10T00:00:00Z",
"sale":\#(saleJSON()),"sellerConsent":true,"buyerConsent":true}
"""#

@Suite struct SoldSaleTests {
    private let us = Locale(identifier: "en_US")

    @Test func aFullSaleShowsItsNameAndPrice() throws {
        let sale: SoldSale = try decode(saleJSON(visibility: "full", name: "Acme", price: 7_500_000))
        #expect(sale.title == "Acme" && sale.price(locale: us) == "$75,000" && sale.isPriceExact)
        #expect(sale.multiple == "3.20x annual revenue" && sale.businessModelText == "seat based")
        #expect(sale.badgeLabels == ["Revenue verified", "Domain verified"])
    }

    /// The NDA hid its identity, so the server sent no name: the app never finds one.
    @Test func aMaskedSaleStaysMasked() throws {
        let sale: SoldSale = try decode(saleJSON(visibility: "anonymous"))
        #expect(sale.title == "Analytics software business" && sale.price(locale: us) == "$50k–$100k" && !sale.isPriceExact)
        // Even if a name or price came with an anonymous sale, it isn't shown.
        let leaky: SoldSale = try decode(saleJSON(visibility: "anonymous", name: "Secret Co", price: 7_500_000))
        #expect(leaky.title == "Analytics software business" && leaky.price(locale: us) == "$50k–$100k")
        let odd: SoldSale = try decode(saleJSON(visibility: "partial", name: "Secret Co", badges: ["new_badge"]))
        #expect(odd.visibility == .unknown && odd.title == "Analytics software business" && odd.badgeLabels.isEmpty)
    }

    @Test func noRevenueMeansNoMultiple() throws {
        let sale: SoldSale = try decode(saleJSON(multiple: nil, days: nil))
        #expect(sale.multiple == nil && sale.daysToSell == nil)
    }

    @Test func mediansAreAbsentBelowTheMinimumSample() throws {
        let below: SoldAggregates = try decode(String(decoding: aggregates(sample: 3, median: nil).body, as: UTF8.self))
        let stats = try #require(below.withSales.first)
        #expect(below.withSales.map(\.label) == ["Analytics"]) // a category with no sales isn't listed
        #expect(below.medianMultiple(stats) == "Needs 5 sales" && below.medianDays(stats) == nil)
        // A median that came with too small a sample is still not shown.
        let early: SoldAggregates = try decode(String(decoding: aggregates(sample: 3, median: 250).body, as: UTF8.self))
        #expect(early.medianMultiple(early.categories[0]) == "Needs 5 sales" && early.medianDays(early.categories[0]) == nil)
        let enough: SoldAggregates = try decode(String(decoding: aggregates(sample: 5, median: 305).body, as: UTF8.self))
        #expect(enough.medianMultiple(enough.categories[0]) == "3.05x" && enough.medianDays(enough.categories[0]) == "30 days")
    }

    @Test func aStoryReadsAsTheWebsites() throws {
        let story: CaseStudy = try decode(story)
        #expect(story.paragraphs == ["First part.", "Second part."])
        #expect(story.quotes.map(\.byline) == ["Sam, Seller", "Ana"])
        #expect(story.outcome(locale: us) == "Analytics software business sold for $50k–$100k · 3.20x annual revenue · 42 days to sell.")
    }
}

@MainActor
@Suite(.timeLimit(.minutes(1)))
struct SoldSalesTests {
    private let server = FakeServer()
    private let sold: SoldSales

    init() {
        server["/api/v1/sold"] = sales(saleJSON(id: "d1"), saleJSON(id: "d2"))
        server["/api/v1/sold/aggregates"] = aggregates(sample: 2, median: nil)
        server["/api/v1/sold/stories"] = .json(#"{"stories":[\#(story)]}"#)
        sold = SoldSales(client: server.session().client)
    }

    @Test func loadsSalesMediansAndStories() async {
        await sold.load()
        #expect(sold.sales.value?.map(\.id) == ["d1", "d2"])
        #expect(sold.aggregates.value?.minSample == 5 && sold.stories.map(\.id) == ["s1"] && !sold.isNothingSold)
        #expect(server.requests(to: "/api/v1/sold").first?.url?.query == nil)
    }

    @Test func filtersByCategory() async {
        await sold.load()
        await sold.show(category: "analytics")
        #expect(server.requests(to: "/api/v1/sold").last?.url?.query == "category=analytics")
        #expect(sold.categoryLabel == "Analytics")
        await sold.show(category: nil)
        #expect(server.requests(to: "/api/v1/sold").last?.url?.query == nil && sold.categoryLabel == nil)
    }

    /// A slow answer for the category chosen before never replaces the newer one.
    @Test func anOldCategorysAnswerIsDropped() async {
        await sold.load()
        server.holdNextReply(to: "/api/v1/sold")
        let first = Task { await sold.show(category: "analytics") }
        await server.waitForRequest(to: "/api/v1/sold")
        while server.requests(to: "/api/v1/sold").count < 2 { await Task.yield() }
        server["/api/v1/sold"] = sales(saleJSON(id: "crm1", category: "crm"))
        await sold.show(category: "crm")
        #expect(sold.sales.value?.map(\.id) == ["crm1"])
        server.releaseReply(to: "/api/v1/sold")
        await first.value
        #expect(sold.sales.value?.map(\.id) == ["crm1"] && sold.category == "crm")
    }

    /// Categories with sales first, with their counts; the rest say they have none.
    @Test func theCategoryPickerShowsCounts() async {
        server["/api/v1/sold/aggregates"] = .json(#"""
        {"categories":[{"category":"agriculture","label":"Agriculture","sampleSize":0,"medianMultipleX100":null,"medianDaysToSell":null},
        {"category":"crm","label":"CRM","sampleSize":1,"medianMultipleX100":null,"medianDaysToSell":null},
        {"category":"analytics","label":"Analytics","sampleSize":7,"medianMultipleX100":300,"medianDaysToSell":20}],"minSample":5}
        """#)
        await sold.load()
        #expect(sold.categoryChoices.map(\.label) == ["CRM (1 sale)", "Analytics (7 sales)", "Agriculture (no sales yet)"])
        #expect(sold.categoryChoices.map(\.category) == ["crm", "analytics", "agriculture"])
    }

    @Test func nothingSoldAnywhere() async {
        server["/api/v1/sold"] = sales()
        server["/api/v1/sold/aggregates"] = .json(#"{"categories":[],"minSample":5}"#)
        server["/api/v1/sold/stories"] = .json(#"{"stories":[]}"#)
        await sold.load()
        #expect(sold.isNothingSold)
    }

    @Test func storiesThatDontLoadAreLeftOut() async {
        server["/api/v1/sold/stories"] = .error(500, "INTERNAL", "Down.")
        await sold.load()
        #expect(sold.stories.isEmpty && sold.sales.value?.count == 2)
    }

    @Test func aFailureCanBeRetried() async {
        server["/api/v1/sold"] = .error(500, "INTERNAL", "Down.")
        await sold.load()
        #expect(sold.sales == .failed(message: "Down."))
        server["/api/v1/sold"] = sales(saleJSON())
        await sold.load()
        #expect(sold.sales.value?.count == 1)
    }

    @Test func oneSaleAndOneStory() async throws {
        server["/api/v1/sold/d1"] = .json(#"{"sale":\#(saleJSON())}"#)
        server["/api/v1/sold/stories/s1"] = .json(#"{"story":\#(story)}"#)
        let api = SoldAPI(client: server.session().client)
        #expect(try await api.sale(id: "d1").id == "d1")
        #expect(try await api.story(id: "s1").headline == "From side project to sale")
        #expect(PathSegment.escaped("../me") == "%2E%2E%2Fme")
    }
}
