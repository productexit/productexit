import Foundation
import ProductExitKit
import Testing
@testable import MarketplaceCore

private let root = "/api/v1/me/mfa"
private let key = HTTPResponse.json(#"{"secret":"ABCDEFGH","otpauthUrl":"otpauth://totp/x?secret=ABCDEFGH","qrPngBase64":"","issuer":"P","accountName":"a"}"#)
private let codes = HTTPResponse.json(#"{"recoveryCodes":["AAAA-BBBB","CCCC-DDDD"]}"#)

@MainActor
@Suite(.timeLimit(.minutes(1)))
struct TwoFactorTests {
    private let server = FakeServer()
    private let client: APIClient
    private let setup: TwoFactorSetup

    init() async {
        client = await server.signedIn().client
        setup = TwoFactorSetup(client: client)
        setup.password = "my password"
        server["\(root)/setup"] = key
        server["\(root)/confirm"] = codes
        server[root] = Self.status(false)
    }

    private static func status(_ isOn: Bool) -> HTTPResponse {
        .json(#"{"enabled":\#(isOn),"recoveryCodesLeft":\#(isOn ? 10 : 0),"stepUpFresh":false,"adminMustEnableMfa":false}"#)
    }

    @Test func aKeyThenACodeThenTheRecoveryCodes() async {
        await setup.start()
        guard case .key(let shown) = setup.step else { Issue.record("no key"); return }
        #expect(shown.spacedSecret == "ABCD EFGH")
        setup.code = "123 456"
        await setup.confirm()
        guard case .codes(let shown) = setup.step else { Issue.record("no codes"); return }
        #expect(shown.codes == ["AAAA-BBBB", "CCCC-DDDD"] && setup.code.isEmpty)
        #expect(server.bodies(to: "\(root)/confirm") as NSArray == [["code": "123456"]])
        #expect(server.bodies(to: "\(root)/setup") as NSArray == [["password": "my password"]] && setup.password.isEmpty)
    }

    @Test func startingNeedsThePassword() async {
        setup.password = ""
        await setup.start()
        #expect(setup.step == .start && setup.notice != nil && server.requests(to: "\(root)/setup").isEmpty)
    }

    @Test func aWrongCodeSitsOnItsField() async {
        await setup.start()
        setup.code = "12345"
        await setup.confirm()
        #expect(setup.problem != nil && server.requests(to: "\(root)/confirm").isEmpty)
        server["\(root)/confirm"] = .error(400, "MFA_INVALID_CODE", "That code didn't match.")
        setup.code = "123456"
        #expect(setup.problem == nil)
        await setup.confirm()
        #expect(setup.problem == "That code didn't match." && setup.code == "123456")
        guard case .key = setup.step else { Issue.record("lost the key"); return }
    }

    @Test func aFailedStartSaysWhy() async {
        server["\(root)/setup"] = .error(403, "EMAIL_NOT_VERIFIED", "Confirm your email first.")
        await setup.start()
        #expect(setup.step == .start && setup.notice == "Confirm your email first.")
    }

    /// Two-factor is on and nobody has seen the codes: they must hear it.
    @Test func recoveryCodesThatNeverArrivedAreNotHidden() async {
        await setup.start()
        setup.code = "123456"
        server["\(root)/confirm"] = .error(502, "BAD", "Bad gateway")
        await setup.confirm()
        guard case .key = setup.step else { Issue.record("it isn't on"); return }
        #expect(setup.notice != nil)
        server["\(root)/confirm"] = .error(400, "MFA_INVALID_CODE", "That code didn't match.")
        await setup.confirm()
        #expect(setup.notice == nil && setup.problem != nil)
        server["\(root)/confirm"] = .error(502, "BAD", "Bad gateway")
        server[root] = Self.status(true)
        await setup.confirm()
        #expect(setup.step == .codesLost)
    }

    /// No answer, and no way to find out: they must not walk away thinking nothing happened.
    @Test func aLostAnswerThatCannotBeCheckedSaysItMayBeOn() async {
        await setup.start()
        setup.code = "123456"
        server["\(root)/confirm"] = .error(502, "BAD", "Bad gateway")
        server[root] = .error(502, "BAD", "Bad gateway")
        await setup.confirm()
        #expect(setup.notice?.contains("may be on") == true)
    }

    @Test func theRowSaysWhenItCouldNotLoad() {
        #expect(TwoFactorStatus.label(.loading) == nil && TwoFactorStatus.label(.failed(message: "x")) == "Couldn't load")
        #expect(TwoFactorStatus.label(.loaded(TwoFactorStatus(enabled: true, enabledAt: nil, recoveryCodesLeft: 1))) == "On")
    }

    @Test func tryingAgainAfterItIsOnFindsOut() async {
        await setup.start()
        setup.code = "123456"
        server["\(root)/confirm"] = .error(409, "MFA_ALREADY_ENABLED", "Already on.")
        await setup.confirm()
        #expect(setup.step == .codesLost)
    }

    @Test func replacingTheCodes() async {
        server["\(root)/recovery-codes"] = .error(502, "BAD", "Bad gateway")
        let change = TwoFactorChange(.replaceCodes, client: client)
        await change.submit(.code("123456"))
        #expect(change.notice?.contains("may have changed") == true && change.notice?.contains("Make new ones") == true && !change.isDone)
        server["\(root)/recovery-codes"] = codes
        await change.submit(.recoveryCode("AAAA-BBBB"))
        #expect(change.codes?.codes.count == 2 && change.isDone && change.notice == nil)
    }

    @Test func turningItOff() async {
        server["\(root)/disable"] = .error(400, "MFA_INVALID_CODE", "That code didn't match.")
        let change = TwoFactorChange(.turnOff, client: client)
        await change.submit(.code("123456"))
        #expect(change.notice == "That code didn't match." && !change.isDone)
        server["\(root)/disable"] = .error(502, "BAD", "Bad gateway") // it worked, as the status says
        await change.submit(.code("123457"))
        #expect(change.isDone && change.notice == nil)
    }
}
