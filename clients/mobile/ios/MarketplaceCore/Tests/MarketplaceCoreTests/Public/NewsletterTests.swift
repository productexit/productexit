import Foundation
@testable import ProductExitKit
import Testing
@testable import MarketplaceCore

private let path = "/api/v1/newsletter"

@MainActor
@Suite(.timeLimit(.minutes(1)))
struct NewsletterTests {
    private let server = FakeServer()
    private let newsletter: Newsletter

    init() {
        server[path] = .json(#"{"status":"accepted"}"#, status: 202)
        newsletter = Newsletter(client: server.session().client)
    }

    @Test func sendsOnlyTheDocumentedFields() async throws {
        await newsletter.load()
        #expect(await newsletter.subscribe(email: " a@x.test "))
        let body = try #require(server.bodies(to: path).first)
        #expect(body as NSDictionary == ["email": "a@x.test", "source": Newsletter.source])
        #expect(newsletter.subscribedEmail == "a@x.test")
        #expect(Newsletter.source.wholeMatch(of: /[a-z0-9_-]{0,40}/) != nil) // the server's pattern
    }

    @Test func eachTryCarriesTheBotCheckAndStartsItAgain() async {
        server["/api/v1/settings"] = .json(#"{"turnstileSiteKey":"0xKEY"}"#)
        await newsletter.load()
        #expect(await !newsletter.subscribe(email: "a@x.test"))
        #expect(server.requests(to: path).isEmpty && newsletter.announcement == newsletter.botCheck.problem)

        newsletter.botCheck.handle(.token("t1"))
        server[path] = .error(400, "TURNSTILE_FAILED", "The bot check failed. Try again.")
        #expect(await !newsletter.subscribe(email: "a@x.test"))
        #expect(newsletter.notice == "The bot check failed. Try again." && newsletter.botCheck.token == nil)

        newsletter.botCheck.handle(.token("t2"))
        server[path] = .json(#"{"status":"accepted"}"#, status: 202)
        #expect(await newsletter.subscribe(email: "a@x.test"))
        #expect(server.bodies(to: path).map { $0["turnstileToken"] as? String } == ["t1", "t2"])
        #expect(newsletter.botCheck.token == nil && newsletter.notice == nil)
    }

    @Test func aBadAddressIsOnTheField() async {
        await newsletter.load()
        #expect(await !newsletter.subscribe(email: "nope"))
        #expect(newsletter.problem == "Enter a valid email address." && server.requests(to: path).isEmpty)
        newsletter.edited()
        #expect(newsletter.problem == nil)
        server[path] = .error(400, "VALIDATION_FAILED", "Enter a valid email address.")
        #expect(await !newsletter.subscribe(email: "a@b"))
        #expect(newsletter.problem == "Enter a valid email address." && newsletter.notice == nil)
    }
}
