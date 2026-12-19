import Foundation
import Testing
@testable import MarketplaceCore

@Suite struct DeepLinkTests {
    private func link(_ text: String) -> DeepLink? { DeepLink(URL(string: text)!, host: "productexit.test") }

    @Test(arguments: [
        "https://productexit.test/verify-email?token=ab_C-1",
        "https://PRODUCTEXIT.test:443/verify-email/?utm_source=x&token=ab_C-1",
    ])
    func aConfirmationLink(text: String) { #expect(link(text) == .verifyEmail(token: "ab_C-1")) }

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
    ])
    func anythingElseIsNotOurs(text: String) { #expect(link(text) == nil) }

    @Test func theTokenIsNeverPrinted() throws {
        let link = try #require(link("https://productexit.test/verify-email?token=secret"))
        var dumped = ""
        dump(link, to: &dumped)
        #expect(!"\(link) \(String(reflecting: link)) \(dumped)".contains("secret"))
    }
}
