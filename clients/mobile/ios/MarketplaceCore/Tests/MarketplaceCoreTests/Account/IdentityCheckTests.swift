import Foundation
import ProductExitKit
import Testing
@testable import MarketplaceCore

private let path = "/api/v1/me/identity-verification"

@MainActor
@Suite(.timeLimit(.minutes(1)))
struct IdentityCheckTests {
    private let server = FakeServer()
    private let session: SessionModel
    private let check: IdentityCheck

    init() async {
        session = await server.signedIn(profile: Self.status("unverified"))
        check = IdentityCheck(session: session)
        server["\(path)/refresh"] = .json("{}")
    }

    private static func status(_ status: String) -> String { #","kycStatus":"\#(status)""# }
    private static func page(_ url: String) -> HTTPResponse { .json(#"{"user":{},"verificationUrl":"\#(url)"}"#) }

    @Test func opensStripeThenReadsHowItWent() async {
        #expect(check.canStart)
        server[path] = Self.page("https://verify.stripe.com/start/x")
        await check.start()
        #expect(check.page?.host() == "verify.stripe.com")
        server.after("\(path)/refresh", "/api/v1/me", answers: .me(profile: Self.status("pending")))
        await check.pageClosed()
        #expect(check.page == nil && check.status == .pending && !check.canStart)
        var waits = 0
        await check.watch { _ in
            waits += 1
            if waits == 2 { server.after("\(path)/refresh", "/api/v1/me", answers: .me(profile: Self.status("verified"))) }
        }
        #expect(waits == 2 && check.status == .verified && !check.canStart)
    }

    @Test(arguments: ["https://evil.test/stripe.com", "http://verify.stripe.com/x", ""])
    func opensNothingElse(address: String) async {
        server[path] = Self.page(address)
        await check.start()
        #expect(check.page == nil && (check.notice == nil) == address.isEmpty)
    }

    @Test func withoutStripeItSaysSoPlainly() async {
        server[path] = .error(503, "UNAVAILABLE", "Identity verification is not configured. Add a Stripe secret key to enable it.")
        await check.start()
        #expect(check.notice?.contains("isn't available") == true && check.notice?.contains("key") == false)
    }

    @Test func aFailedReadingSaysSo() async {
        server["\(path)/refresh"] = .error(500, "INTERNAL", "Oops")
        await check.pageClosed()
        #expect(check.notice == "Couldn't check how it went. Oops" && check.status == .unverified)
    }
}
