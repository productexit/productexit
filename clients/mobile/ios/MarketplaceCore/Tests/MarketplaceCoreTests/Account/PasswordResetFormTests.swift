import Foundation
import ProductExitKit
import Testing
@testable import MarketplaceCore

private let path = "/api/v1/auth/password-reset"

@MainActor
@Suite(.timeLimit(.minutes(1)))
struct PasswordResetFormTests {
    private let server = FakeServer()
    private let form: PasswordResetForm

    init() { form = PasswordResetForm(client: server.session().client) }

    @Test func sendsTheAddressAndSaysTheSameWhoeverAsks() async {
        server[path] = .json(#"{"status":"accepted"}"#, status: 202)
        await form.send(to: " ada@x.test ")
        #expect(form.sentTo == "ada@x.test")
        #expect(server.bodies(to: path).first as NSDictionary? == ["email": "ada@x.test"])
        form.startAgain()
        #expect(form.sentTo == nil)
    }

    @Test func aBadAddressIsNotSent() async {
        await form.send(to: "ada")
        #expect(form.problem != nil && form.sentTo == nil)
        #expect(server.requests(to: path).isEmpty)
    }

    @Test func aFailureIsNotCalledSent() async {
        server[path] = .error(429, "RATE_LIMITED", "Too many requests.")
        await form.send(to: "ada@x.test")
        #expect(form.notice == "Too many requests." && form.sentTo == nil && !form.isWorking)
        server[path] = .json(#"{"status":"accepted"}"#, status: 202)
        await form.send(to: "ada@x.test")
        #expect(form.notice == nil && form.sentTo != nil)
    }
}
