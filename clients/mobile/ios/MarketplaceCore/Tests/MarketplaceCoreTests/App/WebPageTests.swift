import Foundation
import Testing
@testable import MarketplaceCore

@Suite struct WebPageTests {
    @Test(arguments: [
        ("https://verify.stripe.com/start/live_x#a", true), ("https://stripe.com/", true), ("HTTPS://Verify.Stripe.com:443/x", true),
        ("http://verify.stripe.com/x", false), ("https://notstripe.com/x", false), ("https://stripe.com.evil.test/x", false),
        ("https://verify.stripe.com@evil.test/x", false), ("https://me@verify.stripe.com/x", false),
        ("https://verify.stripe.com:8443/x", false), ("https://evil.test/stripe.com", false), ("javascript:alert(1)", false), ("/x", false),
    ])
    func onlyStripesOwnSecurePages(address: String, isAllowed: Bool) throws {
        #expect(WebPage.isAllowed(try #require(URL(string: address)), hosts: WebPage.stripeHosts) == isAllowed)
    }
}
