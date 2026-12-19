import Foundation
import ProductExitKit
import Testing
@testable import MarketplaceCore

private let verifyPath = "/api/v1/auth/verify-email"
private let resendPath = "/api/v1/me/verify-email/resend"
private let mePath = "/api/v1/me"

@MainActor
@Suite(.timeLimit(.minutes(1)))
struct EmailConfirmationTests {
    private let server = FakeServer()
    private let session: SessionModel
    private let notices: AccountNotices
    private let prompt: SignInPrompt
    private var confirmation: EmailConfirmation { notices.confirmation }

    init() {
        session = server.session()
        notices = AccountNotices(session: session)
        prompt = SignInPrompt(session: session)
        server["/api/v1/auth/logout"] = HTTPResponse(status: 204)
        server["/api/v1/me/legal/pending"] = .json(#"{"pending":[]}"#)
        server[mePath] = .me()
        server[verifyPath] = .json(#"{"status":"verified"}"#)
    }

    private func logIn(_ id: String = "u1") async {
        server["/api/v1/auth/login"] = .signedIn(id)
        server[mePath] = .me(id)
        server.after(verifyPath, mePath, answers: .me(id, verified: true))
        await session.signIn(email: "a@x.test", password: "pw")
        prompt.sessionChanged()
        await notices.sessionChanged()
    }

    private func signOut() async {
        await session.signOut()
        await notices.sessionChanged()
    }

    private func open(_ token: String = "t1") async { await notices.open(.verifyEmail(token: token), signingInWith: prompt) }
    private var sentTokens: [String] { server.bodies(to: verifyPath).compactMap { $0["token"] as? String } }

    private static let mismatch = HTTPResponse.error(403, "VERIFY_ACCOUNT_MISMATCH", "Sign in to the account this link was sent to.")
    private static let invalid = HTTPResponse.error(400, "VERIFY_TOKEN_INVALID", "This link has expired.")

    // MARK: The link

    @Test func theLinkConfirmsTheSignedInAccount() async {
        await logIn()
        #expect(confirmation.isNeeded)
        server[mePath] = .me(verified: true)
        await open()
        #expect(notices.current == .confirmEmail && confirmation.step == .confirmed("a@x.test"))
        #expect(session.user?.emailVerified == true && !confirmation.isNeeded)
        #expect(server.bodies(to: verifyPath).first as NSDictionary? == ["token": "t1"])
        await notices.sessionChanged()
        #expect(sentTokens == ["t1"]) // used, so forgotten
    }

    @Test func signedOutItAsksForSignInThenConfirms() async {
        await session.restore()
        await notices.sessionChanged()
        await open()
        #expect(prompt.isPresented && prompt.reason != nil && sentTokens == [] && notices.current == nil)
        await logIn()
        #expect(!prompt.isPresented && sentTokens == ["t1"] && confirmation.step == .confirmed("a@x.test"))
    }

    /// The link starts the app, before it knows whether they are signed in.
    @Test(arguments: [true, false])
    func atLaunchItWaitsForTheSavedSignIn(isSaved: Bool) async {
        let session = server.session(savedToken: isSaved ? "r0" : nil)
        let notices = AccountNotices(session: session), prompt = SignInPrompt(session: session)
        server["/api/v1/auth/refresh"] = .signedIn
        await notices.open(.verifyEmail(token: "t1"), signingInWith: prompt)
        #expect(!prompt.isPresented && sentTokens == [])
        await session.restore()
        await notices.sessionChanged()
        #expect(prompt.isPresented == !isSaved && sentTokens == (isSaved ? ["t1"] : []))
    }

    @Test func theLinkCanArriveBeforeTheAppHeardOfTheSignIn() async {
        server["/api/v1/auth/login"] = .signedIn
        await session.signIn(email: "a@x.test", password: "pw")
        server[mePath] = .me(verified: true)
        await open()
        await notices.sessionChanged()
        #expect(confirmation.isPresented && confirmation.step == .confirmed("a@x.test"))
    }

    @Test func cancellingTheSignInDoesNotAskAgainButKeepsTheLink() async {
        await session.restore()
        await notices.sessionChanged()
        await open()
        prompt.isPresented = false
        prompt.dismissed()
        await notices.sessionChanged()
        #expect(!prompt.isPresented)
        await logIn()
        #expect(sentTokens == ["t1"])
    }

    @Test(arguments: [SignInPrompt.Form.login, .signup], [false, true])
    func aSignInAlreadyOpenTurnsToTheLoginFormAndSaysWhy(form: SignInPrompt.Form, isResetting: Bool) async {
        await session.restore()
        var runs = 0
        prompt.require { runs += 1 }
        prompt.show(form)
        prompt.isResettingPassword = isResetting
        await open()
        #expect(prompt.isPresented && prompt.form == .login && !prompt.isResettingPassword)
        #expect(prompt.reason == EmailConfirmation.signInReason && prompt.timesAsked == 1)
        await logIn()
        prompt.dismissed()
        #expect(runs == 1) // what they came to do still happens
        prompt.present(.login)
        #expect(prompt.reason == nil)
    }

    @Test func anotherLinkTurnsToTheLoginFormAgain() async {
        await session.restore()
        await open()
        prompt.show(.signup)
        await open("t2")
        #expect(prompt.form == .login && prompt.timesAsked == 2)
    }

    @Test func itWaitsForASignupInFlightThatFails() async throws {
        await session.restore()
        prompt.present(.signup)
        let signup = try await signUpInFlight()
        await open()
        #expect(prompt.form == .signup && prompt.reason == nil)
        server["/api/v1/auth/signup"] = .error(409, "CONFLICT", "Taken.")
        server.release("/api/v1/auth/signup")
        _ = await signup.result
        prompt.workEnded()
        #expect(prompt.form == .login && prompt.reason != nil && sentTokens == [])
        prompt.show(.signup)
        prompt.workEnded()
        #expect(prompt.form == .signup) // once
    }

    @Test func aSignupInFlightThatWorksIsLeftAlone() async throws {
        await session.restore()
        prompt.present(.signup)
        let signup = try await signUpInFlight()
        await open()
        server["/api/v1/auth/signup"] = .signedIn
        server.release("/api/v1/auth/signup")
        _ = await signup.result
        prompt.workEnded()
        #expect(prompt.form == .signup && prompt.reason == nil)
        await notices.sessionChanged()
        #expect(sentTokens == ["t1"])
    }

    @Test func aTwoFactorCodeBeingAskedForStaysAndSaysWhy() async {
        await session.restore()
        server["/api/v1/auth/login"] = .json(#"{"mfaRequired":true,"mfaToken":"c","mfaExpiresAt":"2099-01-01T00:00:00Z"}"#)
        prompt.present(.login)
        await session.signIn(email: "a@x.test", password: "pw")
        await open()
        #expect(session.phase == .mfaRequired && prompt.reason != nil)
    }

    private func signUpInFlight() async throws -> Task<Void, any Error> {
        let path = "/api/v1/auth/signup"
        server.hold(path)
        let task = Task {
            try await session.signUp(Signup(
                displayName: "A", email: "a@x.test", password: "correct horse battery", acceptedTermsVersion: 1,
                acceptedPrivacyVersion: 1, country: "US", eligibilityAttested: true, turnstileToken: nil
            ))
        }
        await server.waitForRequest(to: path)
        return task
    }

    @Test func anotherAccountsLinkIsKeptForSwitching() async {
        await logIn("u2")
        server[verifyPath] = Self.mismatch
        await open()
        #expect(confirmation.step == .wrongAccount("Sign in to the account this link was sent to."))
        await notices.sessionChanged()
        #expect(sentTokens == ["t1"]) // not tried again as the same person
        await confirmation.switchAccount()
        await notices.sessionChanged()
        #expect(session.user == nil && prompt.isPresented && prompt.reason != nil && !confirmation.isPresented)
        server[verifyPath] = .json("{}")
        await logIn("u1")
        #expect(sentTokens == ["t1", "t1"] && confirmation.step == .confirmed("a@x.test") && notices.current == .confirmEmail)
    }

    @Test func signingOutByChoiceForgetsTheLink() async {
        await logIn("u2")
        server[verifyPath] = Self.mismatch
        await open()
        await signOut()
        #expect(notices.current == nil)
        await logIn("u1")
        #expect(sentTokens == ["t1"])
    }

    @Test func aSessionTheServerEndedKeepsTheLink() async {
        await logIn()
        server[verifyPath] = .error(401, "UNAUTHORIZED", "Expired.")
        server["/api/v1/auth/refresh"] = .error(401, "UNAUTHORIZED", "Log in again.")
        await open()
        await notices.sessionChanged()
        #expect(session.user == nil)
        server[verifyPath] = .json("{}")
        await logIn()
        #expect(sentTokens == ["t1", "t1"] && confirmation.step == .confirmed("a@x.test"))
    }

    @Test func aBadLinkIsForgottenAndOffersAnother() async {
        await logIn()
        server[verifyPath] = Self.invalid
        server[resendPath] = .json("{}", status: 202)
        await open()
        #expect(confirmation.step == .expired("This link has expired."))
        await confirmation.confirm()
        #expect(sentTokens == ["t1"])
        await confirmation.resend()
        #expect(confirmation.hasSent && confirmation.step == .waiting)
    }

    /// They changed it on the website since the app last read the account.
    @Test func itNamesTheAddressThatWasConfirmed() async {
        await logIn()
        server.after(verifyPath, mePath, answers: .me(email: "new@x.test", verified: true))
        await open()
        #expect(confirmation.step == .confirmed("new@x.test"))
    }

    @Test func itNamesNoAddressRatherThanAWrongOne() async {
        await logIn()
        server.after(verifyPath, mePath, answers: .error(500, "INTERNAL", "Oops"))
        await open()
        #expect(confirmation.step == .confirmed(nil))
    }

    /// The link confirmed an address, and the account has since got another one that isn't confirmed.
    @Test func itNamesNoAddressThatIsNotConfirmed() async {
        await logIn()
        server.after(verifyPath, mePath, answers: .me(email: "new@x.test"))
        await open()
        #expect(confirmation.step == .confirmed(nil) && confirmation.isNeeded)
    }

    /// The banner goes even when the account couldn't be read just after the link worked.
    @Test(arguments: [true, false])
    func itReadsTheAccountAgainUntilItSaysConfirmed(staysOpen: Bool) async {
        await logIn()
        server.after(verifyPath, mePath, answers: .error(500, "INTERNAL", "Oops"))
        await open()
        #expect(confirmation.isNeeded && confirmation.step == .confirmed(nil))
        server[mePath] = .me(verified: true)
        if staysOpen {
            await confirmation.watch { _ in }
            #expect(confirmation.step == .confirmed("a@x.test"))
        } else {
            confirmation.close()
            while confirmation.isNeeded { await Task.yield() }
        }
        #expect(!confirmation.isNeeded)
    }

    /// Tapped twice, or the answer to the first try was lost.
    @Test func aSpentLinkIsFineOnceTheAddressIsConfirmed() async {
        await logIn()
        server[verifyPath] = Self.invalid
        server[mePath] = .me(verified: true)
        await open()
        #expect(confirmation.step == .confirmed("a@x.test"))
    }

    @Test func aFailureKeepsTheLinkForAnotherTry() async {
        await logIn()
        server.failure = URLError(.notConnectedToInternet)
        await open()
        guard case .failed = confirmation.step else { Issue.record("not failed"); return }
        server.failure = nil
        confirmation.close()
        confirmation.present()
        guard case .failed = confirmation.step else { Issue.record("forgot the link"); return }
        await confirmation.confirm()
        #expect(confirmation.step == .confirmed("a@x.test") && sentTokens == ["t1", "t1"])
    }

    @Test func signingOutWhileConfirmingNeverShowsItToTheNextPerson() async {
        await logIn()
        server.hold(verifyPath)
        let opening = Task { await open() }
        await server.waitForRequest(to: verifyPath)
        await signOut()
        server[verifyPath] = Self.mismatch
        server.release(verifyPath)
        await opening.value
        #expect(notices.current == nil && confirmation.step == .waiting)
        await logIn("u2")
        #expect(notices.current == nil && sentTokens == ["t1"])
    }

    @Test func aNewerLinkIsUsedAfterTheOneInFlight() async {
        await logIn()
        server[verifyPath] = Self.invalid
        server.hold(verifyPath)
        let opening = Task { await open("old") }
        await server.waitForRequest(to: verifyPath)
        await open("new")
        server.release(verifyPath)
        await opening.value
        #expect(sentTokens == ["old", "new"])
    }

    // MARK: A refused request

    @Test func aRefusalOpensTheSheetAndIsNotResent() async {
        await logIn()
        server["/offers"] = .error(403, "EMAIL_NOT_VERIFIED", "Confirm your email address to do this.")
        await #expect(throws: APIError.self) { try await session.client.send(.post, "/offers") }
        while notices.current == nil { await Task.yield() }
        #expect(notices.current == .confirmEmail && confirmation.step == .waiting && confirmation.wasRefused)
        server[mePath] = .me(verified: true)
        await notices.becameActive()
        #expect(confirmation.step == .confirmed("a@x.test"))
        #expect(server.requests(to: "/offers").count == 1)
        confirmation.close()
        #expect(notices.current == nil)
    }

    @Test func aLateRefusalOfSomeoneElseIsIgnored() async {
        await logIn("u2")
        await notices.refused(.emailNotVerified, userID: "u1")
        await notices.refused(.termsReacceptanceRequired, userID: "u1")
        await notices.refused(.forbidden, userID: "u2")
        #expect(notices.current == nil)
    }

    /// The app thought it was confirmed. It must not answer the refusal with "your email is confirmed".
    @Test func aRefusalBeatsWhatTheAppRemembers() async {
        await logIn()
        server[mePath] = .me(verified: true)
        await notices.becameActive()
        #expect(session.user?.emailVerified == true)
        server.failure = URLError(.timedOut)
        await notices.refused(.emailNotVerified, userID: "u1")
        #expect(confirmation.step == .waiting)
        server.failure = nil
        server[mePath] = .me(email: "new@x.test")
        await confirmation.check()
        #expect(confirmation.step == .waiting && session.user?.email == "new@x.test" && confirmation.isNeeded)
    }

    // MARK: Waiting

    @Test func whileOpenItNoticesAnotherDeviceConfirming() async {
        await logIn()
        confirmation.present()
        var waits = 0
        await confirmation.watch { _ in
            waits += 1
            if waits == 3 { server[mePath] = .me(verified: true) }
        }
        #expect(waits == 3 && confirmation.step == .confirmed("a@x.test") && session.user?.emailVerified == true)
    }

    @Test func returningToTheAppReadsTheAccountOnlyWhenNeeded() async {
        await logIn()
        server[mePath] = .me(verified: true)
        await notices.becameActive()
        #expect(!confirmation.isNeeded && notices.current == nil)
        let reads = server.requests(to: mePath).count
        await notices.becameActive()
        #expect(server.requests(to: mePath).count == reads)
    }

    @Test func resendSaysWhatTheServerSays() async {
        await logIn()
        server[resendPath] = .error(429, "RATE_LIMITED", "Wait a minute before asking for another email.")
        await confirmation.resend()
        #expect(confirmation.sendProblem == "Wait a minute before asking for another email." && !confirmation.hasSent)
        server[resendPath] = .json("{}", status: 202)
        await confirmation.resend()
        #expect(confirmation.sendProblem == nil && confirmation.hasSent && !confirmation.isSending)
        await signOut()
        #expect(!confirmation.hasSent && !confirmation.isNeeded)
    }
}
