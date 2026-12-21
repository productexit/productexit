import Foundation
import ProductExitKit
import Testing
@testable import MarketplaceCore

private let summary = #"{"slug":"how-to-value-a-saas","title":"How to value a SaaS","description":"Multiples.","date":"2026-03-14","author":"Product Exit","tags":["selling","valuation"]}"#

@MainActor
@Suite(.timeLimit(.minutes(1)))
struct GuidesTests {
    private let server = FakeServer()

    @Test func listsAndReadsGuides() async throws {
        server["/api/v1/guides"] = .json(#"{"guides":[\#(summary)]}"#)
        server["/api/v1/guides/how-to-value-a-saas"] = .json("{\"guide\":" + summary.dropLast() + ",\"body\":\"## Start\\n\\nText.\"}}")
        let api = GuidesAPI(client: server.session().client)
        let first = try #require(try await api.list().first)
        // The day as written, wherever the phone is.
        #expect(first.byline(locale: Locale(identifier: "en_US")) == "Mar 14, 2026 · selling, valuation")
        let guide = try await api.guide(slug: first.slug)
        #expect(guide.summary.title == "How to value a SaaS" && guide.body.hasPrefix("## Start"))
        #expect(LegalText(markdown: guide.body).blocks.count == 2)
    }

    @Test func anUnreadableDateIsLeftOut() throws {
        let odd = try APIJSON.decoder().decode(GuideSummary.self, from: Data(summary.replacing("2026-03-14", with: "soon").utf8))
        #expect(odd.dateText() == nil && odd.byline() == "selling, valuation")
    }

    @Test(arguments: [
        ("/guides", PublicPage.guides), ("/guides/escrow-steps", .guide(slug: "escrow-steps")), ("/sold", .sold),
        ("/sold/d1", .sale(id: "d1")), ("/sold/stories/s1", .story(id: "s1")), ("/valuation", .valuation),
        ("/newsletter", .newsletter), ("/u/p1", .profile(userID: "p1")), ("https://site.test/guides/x?ref=1", .guide(slug: "x")),
        ("https://SITE.test/valuation/", .valuation),
    ])
    func linksTheAppShows(link: String, page: PublicPage) throws {
        #expect(PublicPage(link: try #require(URL(string: link)), host: "site.test") == page)
    }

    @Test(arguments: [
        "/studio/listings/new", "/deals/d1", "/pricing", "/help", "/sold/stories", "/guides/a/b", "https://other.test/guides/x",
        "mailto:a@x.test", "guides/x", "https://user@site.test/sold", "/",
    ])
    func linksTheWebsiteShows(link: String) throws {
        #expect(PublicPage(link: try #require(URL(string: link)), host: "site.test") == nil)
    }

    nonisolated private static let targets: [(String, PublicLinkTarget?)] = [
        ("/guides/x", .page(.guide(slug: "x"))),
        ("/listings/invoicely-a1b2c3d4?src=email", .listing(ListingRoute("/listings/invoicely-a1b2c3d4?src=email")!)),
        ("https://site.test/listings/a1b2c3d4", .listing(ListingRoute("a1b2c3d4")!)),
        ("/studio/listings/new", .website(path: "/studio/listings/new")),
        ("/deals/d1", .website(path: "/deals/d1")),
        ("/pricing", .website(path: "/pricing")),
        ("/help?q=fees", .website(path: "/help?q=fees")),
        ("https://site.test/account/team", .website(path: "/account/team")),
        ("/listings/not-a-listing", .website(path: "/listings/not-a-listing")),
        ("https://other.test/guides/x", .external(URL(string: "https://other.test/guides/x")!)),
        ("mailto:a@x.test", .external(URL(string: "mailto:a@x.test")!)),
        ("javascript:alert(1)", nil),
        ("https://user@site.test/sold", nil),
    ]

    /// Where a link in a guide goes: the app's own page, ComingNotice for the rest of the website, Safari for elsewhere.
    @Test(arguments: targets)
    func whereALinkGoes(link: String, target: PublicLinkTarget?) throws {
        #expect(PublicLinkTarget(try #require(URL(string: link)), host: "site.test") == target)
    }

    @Test func helpOpensGuidesInTheApp() {
        #expect(Help.articles.map(\.page) == [
            .guide(slug: "deal-room"), .guide(slug: "escrow-steps"), .guide(slug: "disputes"), .guide(slug: "contacting-support"),
            nil, .guides,
        ])
    }
}
