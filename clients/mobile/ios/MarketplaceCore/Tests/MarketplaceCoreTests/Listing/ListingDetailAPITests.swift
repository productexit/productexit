import Foundation
import ProductExitKit
import Testing
@testable import MarketplaceCore

private let briefwell = "/api/v1/listings/20000104-0000-4000-8000-000000000104"

private extension FakeServer {
    static func withBriefwell() throws -> FakeServer {
        let server = FakeServer()
        server["/api/v1/settings"] = .json(#"{"supportedCurrencies":["USD","EUR"]}"#)
        server[briefwell] = HTTPResponse(status: 200, body: try fixture("fixed-buyer"))
        return server
    }

    func query(_ name: String, of index: Int, to path: String) -> String? {
        let url = requests(to: path)[index].url!
        return URLComponents(url: url, resolvingAgainstBaseURL: false)?.queryItems?.first { $0.name == name }?.value
    }
}

@MainActor
@Suite struct ListingDetailAPITests {
    @Test func onlyTheFirstLoadCountsAsAVisit() async throws {
        let server = try FakeServer.withBriefwell()
        let api = ListingDetailAPI(client: server.session().client)
        let page = ListingPageModel { try await api.load(idOrPath: "20000104-0000-4000-8000-000000000104", currency: nil, counted: $0) }
        await page.loadIfNeeded()
        await page.loadIfNeeded() // already showing: nothing sent
        await page.reload() // pull to refresh, or after an action
        await page.personChanged()
        #expect(server.requests(to: briefwell).count == 3)
        #expect(server.query("view", of: 0, to: briefwell) == nil)
        #expect(server.query("view", of: 1, to: briefwell) == "0")
        #expect(server.query("view", of: 2, to: briefwell) == "0")
        #expect(page.listing?.name == "Briefwell")
    }

    @Test func aFirstLoadThatFailedStillCountsWhenRetried() async throws {
        let server = try FakeServer.withBriefwell()
        let api = ListingDetailAPI(client: server.session().client)
        let page = ListingPageModel { try await api.load(idOrPath: "briefwell-20000104", currency: nil, counted: $0) }
        server["/api/v1/listings/briefwell-20000104"] = .error(500, "INTERNAL", "Something went wrong on our side.")
        await page.loadIfNeeded()
        #expect(page.state == .failed(message: "Something went wrong on our side."))
        server["/api/v1/listings/briefwell-20000104"] = HTTPResponse(status: 200, body: try fixture("fixed-buyer"))
        await page.reload()
        await page.reload()
        #expect(server.query("view", of: 1, to: "/api/v1/listings/briefwell-20000104") == nil)
        #expect(server.query("view", of: 2, to: "/api/v1/listings/briefwell-20000104") == "0")
    }

    /// Removed, sold, not public yet or unknown: the server's message, never a blank page.
    @Test func aListingThatIsNotThereSaysSo() async throws {
        let server = FakeServer()
        server["/api/v1/listings/20000102-0000-4000-8000-000000000102"] = HTTPResponse(status: 404, body: try fixture("not-found"))
        let api = ListingDetailAPI(client: server.session().client)
        let page = ListingPageModel { try await api.load(idOrPath: "/listings/tallymatch-20000102", currency: nil, counted: $0) }
        server["/api/v1/listings/tallymatch-20000102"] = HTTPResponse(status: 404, body: try fixture("not-found"))
        await page.loadIfNeeded()
        #expect(page.state == .missing(message: "Listing not found."))
        let nonsense = ListingPageModel { try await api.load(idOrPath: "/deals/x", currency: nil, counted: $0) }
        await nonsense.loadIfNeeded()
        #expect(nonsense.state == .missing(message: "Listing not found."))
    }

    /// Taken down, or its early access given to fewer people, while it was open: nothing on it can be done now.
    @Test func aListingThatGoesWhileOpenIsReplaced() async throws {
        let server = try FakeServer.withBriefwell()
        let api = ListingDetailAPI(client: server.session().client)
        let page = ListingPageModel { try await api.load(idOrPath: "20000104-0000-4000-8000-000000000104", currency: nil, counted: $0) }
        await page.loadIfNeeded()
        server[briefwell] = .error(404, "NOT_FOUND", "Listing not found.")
        await page.reload()
        #expect(page.state == .missing(message: "Listing not found."))
        #expect(page.reloadError == nil)
    }

    @Test func otherErrorsKeepThePageUp() async throws {
        let server = try FakeServer.withBriefwell()
        let api = ListingDetailAPI(client: server.session().client)
        let page = ListingPageModel { try await api.load(idOrPath: "20000104-0000-4000-8000-000000000104", currency: nil, counted: $0) }
        await page.loadIfNeeded()
        server.failure = URLError(.notConnectedToInternet)
        await page.reload()
        #expect(page.listing != nil)
        #expect(page.reloadError == APIError.network(URLError(.notConnectedToInternet)).message)
    }

    @Test(arguments: [("EUR", "EUR"), ("JPY", nil), (nil, nil)] as [(String?, String?)])
    func asksForAnApproximatePriceOnlyInACurrencyTheServerConverts(wanted: String?, asked: String?) async throws {
        let server = try FakeServer.withBriefwell()
        let api = ListingDetailAPI(client: server.session().client)
        let listing = try await api.load(idOrPath: "20000104-0000-4000-8000-000000000104", currency: wanted, counted: true)
        #expect(listing.displayCurrency == "EUR") // the fixture's
        #expect(server.query("currency", of: 0, to: briefwell) == asked)
    }

    @Test func signedInVisitorsGetTheirOwnState() async throws {
        let server = try FakeServer.withBriefwell()
        let session = await server.signedIn("buyer")
        let listing = try await ListingDetailAPI(client: session.client).load(idOrPath: "20000104-0000-4000-8000-000000000104", currency: nil, counted: false)
        #expect(listing.viewer == .init(isSeller: false, watching: false, productId: nil, pendingOffer: nil, dealId: nil))
        #expect(server.requests(to: briefwell).first?.value(forHTTPHeaderField: "Authorization") == "Bearer a-buyer")
    }

    @Test func everyCapturedListingDecodes() throws {
        for name in ["fixed-buyer", "auction-anon", "nda-anon", "nda-seller", "early-pro", "underoffer-anon", "prerevenue-anon"] {
            let listing = try detail(name)
            #expect(!listing.id.isEmpty, "\(name)")
        }
        #expect(try detail("early-pro").proViewer)
        #expect(try detail("nda-anon").viewer == nil)
        #expect(try detail("auction-anon").auction?.bids.count == 3)
    }

    // MARK: The CSV

    @Test func theCSVNeedsAProMembership() async throws {
        let server = FakeServer()
        server["\(briefwell)/metrics.csv"] = .error(403, "MEMBERSHIP_REQUIRED", "Exporting metrics is a Pro buyer benefit.")
        let session = await server.signedIn()
        let export = MetricsExport(api: ListingDetailAPI(client: session.client), listing: try detail("fixed-buyer"))
        await export.run()
        #expect(export.problem == "This needs a Pro membership.")
        #expect(export.file == nil)
    }

    @Test func theCSVIsSavedToShare() async throws {
        let server = FakeServer()
        let csv = "month,currency,mrr_cents\n2026-01-01,USD,385893\n"
        server["\(briefwell)/metrics.csv"] = HTTPResponse(status: 200, body: Data(csv.utf8))
        let session = await server.signedIn()
        let export = MetricsExport(api: ListingDetailAPI(client: session.client), listing: try detail("fixed-buyer"))
        await export.run()
        let file = try #require(export.file)
        #expect(file.lastPathComponent == "briefwell-20000104-metrics.csv")
        #expect(try String(contentsOf: file, encoding: .utf8) == csv)
        export.finished()
        #expect(!FileManager.default.fileExists(atPath: file.path))
        #expect(export.file == nil)
    }

    // MARK: Reporting

    @Test func reasonsAreTheServers() {
        #expect(ListingReportReason.allCases.map(\.rawValue) == ["misleading", "scam", "prohibited", "ip", "other"])
        #expect(ListingReportReason.allCases.map(\.label) == ["Misleading", "Scam", "Prohibited business", "IP infringement", "Other"])
    }

    @Test func aReportSendsTheReasonAndDetails() async throws {
        let server = FakeServer()
        server["\(briefwell)/report"] = HTTPResponse(status: 204)
        let session = await server.signedIn()
        let form = ListingReportForm(api: ListingDetailAPI(client: session.client), listingID: "20000104-0000-4000-8000-000000000104")
        form.reason = .scam
        form.detail = "  Asks for payment off the platform.  "
        #expect(form.hasEntries)
        #expect(await form.submit())
        let body = try #require(server.bodies(to: "\(briefwell)/report").first)
        #expect(body.count == 2)
        #expect(body["reason"] as? String == "scam")
        #expect(body["detail"] as? String == "Asks for payment off the platform.")
        #expect(form.isSent && !form.hasEntries)
        #expect(await form.submit()) // sent once only
        #expect(server.requests(to: "\(briefwell)/report").count == 1)
    }

    @Test func detailsLongerThanTheServerTakesStayOnTheField() async throws {
        let server = FakeServer()
        let session = await server.signedIn()
        let form = ListingReportForm(api: ListingDetailAPI(client: session.client), listingID: "20000104-0000-4000-8000-000000000104")
        form.detail = String(repeating: "é", count: 2000)
        form.detail += "x"
        #expect(!(await form.submit()))
        #expect(form.problem == "Use at most 2,000 characters.")
        #expect(server.requests(to: "\(briefwell)/report").isEmpty)
        form.detail.removeLast()
        #expect(form.problem == nil)
    }

    @Test(arguments: [
        (HTTPResponse.error(409, "CONFLICT", "You already reported this listing."), nil, "You've already reported this listing."),
        (.error(400, "VALIDATION_FAILED", "Choose a reason for the report."), "Choose a reason for the report.", nil),
        (.error(403, "FORBIDDEN", "You can't report your own listing."), nil, "You can't report your own listing."),
    ] as [(HTTPResponse, String?, String?)])
    func refusalsAreShownWhereTheyBelong(reply: HTTPResponse, problem: String?, notice: String?) async throws {
        let server = FakeServer()
        server["\(briefwell)/report"] = reply
        let session = await server.signedIn()
        let form = ListingReportForm(api: ListingDetailAPI(client: session.client), listingID: "20000104-0000-4000-8000-000000000104")
        form.detail = "It isn't theirs."
        #expect(!(await form.submit()))
        #expect(form.problem == problem)
        #expect(form.notice == notice)
        #expect(form.detail == "It isn't theirs.") // kept for another try
    }
}

@Suite struct ListingRouteTests {
    @Test(arguments: [
        ("20000104-0000-4000-8000-000000000104", "20000104-0000-4000-8000-000000000104", "20000104"),
        ("20000104-0000-4000-8000-000000000104".uppercased(), "20000104-0000-4000-8000-000000000104", "20000104"),
        ("20000104", "20000104", "20000104"),
        ("/listings/briefwell-20000104", "briefwell-20000104", "20000104"),
        ("/listings/briefwell-20000104?src=email#top", "briefwell-20000104", "20000104"),
        ("/listings/saas-business-20000002/", "saas-business-20000002", "20000002"),
        ("/listings/20000104-0000-4000-8000-000000000104", "20000104-0000-4000-8000-000000000104", "20000104"),
    ])
    func readsIdsAndPaths(text: String, ref: String, shortID: String) throws {
        let route = try #require(ListingRoute(text))
        #expect(route.ref == ref)
        #expect(route.shortID == shortID)
    }

    @Test(arguments: ["", "/deals/abc", "/listings/", "briefwell", "/listings/brief well-20000104", "../20000104", "2000010", "x20000104", "/listings/a/b-20000104"])
    func refusesWhatIsNotAListing(text: String) {
        #expect(ListingRoute(text) == nil)
    }

    @Test func knowsItsListing() throws {
        let route = try #require(ListingRoute("/listings/whatever-20000104"))
        #expect(route.names(try detail("fixed-buyer")))
        #expect(!route.names(try detail("nda-anon")))
    }
}
