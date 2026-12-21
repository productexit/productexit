import Foundation
import Testing
@testable import ProductExitKit

@MainActor
@Suite(.timeLimit(.minutes(1))) struct TurnstileTests {
    private func settings(_ body: String) -> Rig {
        Rig { _ in HTTPResponse(status: 200, body: Data(body.utf8)) }
    }

    @Test func theTokenGoesWithThePassword() async throws {
        let rig = Rig { _ in Reply.session() }
        let model = SessionModel(session: rig.session, client: rig.client)
        await model.signIn(email: "a", password: "p", turnstileToken: "tok")
        #expect(rig.transport.requests(to: AuthSession.loginPath).map(\.json)
            == [["email": "a", "password": "p", "turnstileToken": "tok"]])
    }

    @Test func noTokenSendsNoField() async throws {
        let rig = Rig { _ in Reply.session() }
        try await rig.signIn()
        #expect(rig.transport.requests[0].json["turnstileToken"] == nil)
    }

    @Test func siteKeyComesFromTheServer() async throws {
        #expect(try await Turnstile.siteKey(from: settings(#"{"turnstileSiteKey":"0x4AAA_b-c"}"#).client) == "0x4AAA_b-c")
    }

    @Test(arguments: [#"{"turnstileSiteKey":""}"#, "{}"])
    func noSiteKeyMeansNoBotCheck(_ body: String) async throws {
        #expect(try await Turnstile.siteKey(from: settings(body).client) == nil)
    }

    /// The key is written into a script.
    @Test func aKeyThatCouldBreakOutOfTheScriptIsRefused() async {
        await #expect(throws: APIError.self) {
            try await Turnstile.siteKey(from: settings(#"{"turnstileSiteKey":"a',alert(1),'"}"#).client)
        }
    }

    /// The server checks the action.
    @Test(arguments: [
        (BotCheckAction.login, "action: 'login'"), (.signup, "action: 'signup'"), (.valuation, "action: 'valuation'"),
        (.valuationReport, "action: 'valuation_report'"), (.newsletter, "action: 'newsletter'"),
    ])
    func thePageNamesTheKeyAndTheAction(action: BotCheckAction, text: String) {
        let html = Turnstile.html(siteKey: "0x4AAA", action: action)
        #expect(html.contains("sitekey: '0x4AAA'"))
        #expect(html.contains(text))
    }

    @Test func events() {
        #expect(Turnstile.Event(message: ["type": "token", "value": "t"]) == .token("t"))
        #expect(Turnstile.Event(message: ["type": "token", "value": ""]) == nil)
        #expect(Turnstile.Event(message: ["type": "expired", "value": ""]) == .expired)
        #expect(Turnstile.Event(message: ["type": "failed", "value": ""]) == .failed)
        #expect(Turnstile.Event(message: "nonsense") == nil)
    }
}

@MainActor
@Suite struct BotCheckTests {
    private func check(_ body: String) async -> BotCheck {
        let rig = Rig { _ in HTTPResponse(status: 200, body: Data(body.utf8)) }
        let check = BotCheck()
        await check.load(from: rig.client)
        return check
    }

    @Test func offNeedsNoToken() async {
        let check = await check("{}")
        #expect(check.allowsSubmit())
        #expect(check.token == nil)
    }

    @Test func onNeedsAFreshTokenEachTime() async {
        let check = await check(#"{"turnstileSiteKey":"k"}"#)
        #expect(!check.allowsSubmit())
        #expect(check.problem != nil)
        check.handle(.token("t"))
        #expect(check.problem == nil)
        #expect(check.allowsSubmit())
        check.handle(.expired)
        #expect(!check.allowsSubmit())
        check.handle(.token("u"))
        check.reset()
        #expect(check.token == nil)
        #expect(check.round == 1)
        check.handle(.failed)
        #expect(check.hasFailed)
        #expect(!check.allowsSubmit())
    }

    @Test func unreachableSettingsCanBeRetried() async {
        let calls = Counter()
        let rig = Rig { _ in calls.next() == 1 ? Reply.error(404, "NOT_FOUND") : HTTPResponse(status: 200, body: Data("{}".utf8)) }
        let check = BotCheck()
        await check.load(from: rig.client)
        #expect(check.state == .unavailable)
        #expect(!check.allowsSubmit())
        await check.load(from: rig.client)
        #expect(check.state == .off)
    }
}
