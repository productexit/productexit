import Foundation
import Testing
@testable import MarketplaceCore

@Suite struct DeepLinkTests {
    private func link(_ text: String) -> AppLink? { DeepLink(URL(string: text)!, host: "productexit.test")?.link }

    @Test(arguments: [
        "https://productexit.test/verify-email?token=ab_C-1",
        "https://PRODUCTEXIT.test:443/verify-email/?utm_source=x&token=ab_C-1",
    ])
    func aConfirmationLink(text: String) { #expect(link(text) == .verifyEmail(token: "ab_C-1")) }

    @Test(arguments: [
        ("https://productexit.test/listings/tallymatch-20000102?src=email", AppLink.listing(ListingRoute("/listings/tallymatch-20000102?src=email")!)),
        ("https://productexit.test/listings/20000102-0000-4000-8000-000000000102", .listing(ListingRoute("20000102-0000-4000-8000-000000000102")!)),
        ("https://productexit.test/u/u2", .profile(userID: "u2")),
        ("https://productexit.test/messages/c1", .thread(id: "c1")),
        // Claimed, but nothing the app can open: Browse rather than nothing.
        ("https://productexit.test/listings/not-a-listing", .home),
    ])
    func linksTheAppTakes(text: String, opens: AppLink) { #expect(link(text) == opens) }

    @Test(arguments: [
        "http://productexit.test/verify-email?token=t",
        "productexit://productexit.test/verify-email?token=t",
        "https://evil.test/verify-email?token=t",
        "https://productexit.test.evil.test/verify-email?token=t",
        "https://productexit.test@evil.test/verify-email?token=t",
        "https://someone@productexit.test/verify-email?token=t",
        "https://productexit.test:8443/verify-email?token=t",
        "https://productexit.test/verify-email",
        "https://productexit.test/verify-email?token=",
        "https://productexit.test/verify-email?token",
        "https://productexit.test/verify-email?Token=t",
        "https://productexit.test/verify-email/more?token=t",
        "https://productexit.test/reset-password?token=t",
        "https://productexit.test/?token=t",
        "/verify-email?token=t",
        "https://evil.test/listings/tallymatch-20000102",
        "http://productexit.test/listings/tallymatch-20000102",
        "https://productexit.test/listings",
        "https://productexit.test/messages",
        "https://productexit.test/u",
        "https://productexit.test/deals/d1",
        "https://productexit.test/studio/offers",
        "https://productexit.test/watchlist",
        "https://productexit.test/guides/x",
    ])
    func anythingElseIsNotOurs(text: String) { #expect(link(text) == nil) }

    /// What `apple-app-site-association` claims is what `DeepLink` takes: nothing more for iOS to send the app.
    @Test func theAssociationFileClaimsTheSameLinks() throws {
        let file = repository.appending(path: "clients/web/public/.well-known/apple-app-site-association")
        let json = try #require(try JSONSerialization.jsonObject(with: Data(contentsOf: file)) as? [String: Any])
        let details = try #require((json["applinks"] as? [String: Any])?["details"] as? [[String: Any]])
        #expect(details.count == 1 && details.first?["appIDs"] as? [String] == ["5HUWV9W4G7.com.productexit.app"])
        let components = try #require(details.first?["components"] as? [[String: Any]])
        #expect(components.compactMap { $0["/"] as? String } == ["/verify-email", "/listings/*", "/u/*", "/messages/*"])
        #expect(components.allSatisfy { Set($0.keys).isSubset(of: ["/", "?"]) })
    }

    @Test func theTokenIsNeverPrinted() throws {
        let link = try #require(DeepLink(URL(string: "https://productexit.test/verify-email?token=secret")!, host: "productexit.test"))
        var dumped = ""
        dump(link, to: &dumped)
        #expect(!"\(link) \(String(reflecting: link)) \(dumped)".contains("secret"))
    }
}
