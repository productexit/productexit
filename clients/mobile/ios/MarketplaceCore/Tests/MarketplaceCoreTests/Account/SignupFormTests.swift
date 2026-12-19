import Foundation
import ProductExitKit
import Testing
@testable import MarketplaceCore

private let signupPath = "/api/v1/auth/signup"

@MainActor
@Suite(.timeLimit(.minutes(1)))
struct SignupFormTests {
    private let server = FakeServer()
    private let session: SessionModel
    private let form: SignupForm

    init() {
        session = server.session()
        form = SignupForm(session: session)
    }

    /// A form with nothing wrong in it.
    private func fillIn() async {
        await form.load()
        form.displayName = " Ada "
        form.email = " ada@x.test "
        form.password = "correct horse battery"
        form.country = Countries.named("US")
        form.isEligible = true
        form.hasAgreed = true
    }

    private func expectFieldsKept() {
        #expect(form.displayName == " Ada " && form.email == " ada@x.test " && form.password == "correct horse battery")
        #expect(form.country?.code == "US" && form.isEligible)
    }

    @Test func createsTheAccountWithOnlyDocumentedFields() async throws {
        await fillIn()
        server[signupPath] = .signedIn
        await form.submit()
        #expect(session.user?.id == "u1")
        #expect(form.problems.isEmpty && form.notice == nil)
        let body = try #require(server.bodies(to: signupPath).first) as NSDictionary
        #expect(body == [
            "displayName": "Ada", "email": "ada@x.test", "password": "correct horse battery", "country": "US",
            "eligibilityAttested": true, "acceptedTermsVersion": 3, "acceptedPrivacyVersion": 2,
        ])
    }

    @Test func eachMissingPartIsAProblemOnItsOwnField() async {
        let breaks: [(SignupForm.Field, @MainActor (SignupForm) -> Void)] = [
            (.displayName, { $0.displayName = "  " }),
            (.displayName, { $0.displayName = String(repeating: "a", count: 81) }),
            (.email, { $0.email = "" }),
            (.email, { $0.email = "ada" }),
            (.email, { $0.email = "ada@" }),
            (.email, { $0.email = "ada b@x.test" }),
            (.email, { $0.email = "ada,b@x.test" }),
            (.email, { $0.email = ".ada@x.test" }),
            (.email, { $0.email = "ada.@x.test" }),
            (.email, { $0.email = "ada..b@x.test" }),
            (.email, { $0.email = "ada@x..test" }),
            (.email, { $0.email = "ada@x.test." }),
            (.email, { $0.email = "ada@x,test" }),
            (.email, { $0.email = "ada@b@x.test" }),
            (.password, { $0.password = "elevenchars" }),
            (.password, { $0.password = String(repeating: "a", count: 257) }),
            (.country, { $0.country = nil }),
            (.eligibility, { $0.isEligible = false }),
            (.agreement, { $0.hasAgreed = false }),
        ]
        for (field, change) in breaks {
            await fillIn()
            change(form)
            await form.submit()
            #expect(Array(form.problems.keys) == [field])
            #expect(form.firstProblem == field)
        }
        #expect(server.requests(to: signupPath).isEmpty)
    }

    @Test func showsEveryProblemOnlyAfterSubmittingAndDropsEachAsItIsFixed() async {
        let form = SignupForm(session: session)
        await form.load()
        #expect(form.problems.isEmpty)
        await form.submit()
        #expect(Set(form.problems.keys) == Set(SignupForm.Field.allCases))
        #expect(form.firstProblem == .displayName)
        #expect(form.announcement == "6 things to fix. Enter the name other people will see.")
        form.displayName = "Ada"
        form.country = Countries.named("FR")
        #expect(form.problems[.displayName] == nil && form.problems[.country] == nil)
        #expect(form.firstProblem == .email)
    }

    @Test func theServerCountsCharactersTheWayTheFormDoes() async {
        await fillIn()
        form.password = String(repeating: "👩‍👩‍👧", count: 3) // 3 on screen, 15 to the server
        server[signupPath] = .signedIn
        await form.submit()
        #expect(session.user != nil)
    }

    @Test func newTermsAskForAgreementAgainAndKeepWhatWasTyped() async {
        await fillIn()
        server[signupPath] = .error(400, "TERMS_NOT_ACCEPTED", "Accept the current Terms.")
        server["/api/v1/legal"] = .legal(terms: 4, privacy: 2)
        await form.submit()
        expectFieldsKept()
        #expect(!form.hasAgreed)
        #expect(Array(form.problems.keys) == [.agreement])
        #expect(form.documents.value?.terms?.version == 4)
        #expect(form.problems[.agreement]?.contains("Read the new version") == true)

        form.hasAgreed = true
        server[signupPath] = .signedIn
        await form.submit()
        #expect(server.bodies(to: signupPath).last?["acceptedTermsVersion"] as? Int == 4)
        #expect(session.user != nil)
    }

    @Test func newTermsThatCannotLoadNeverLeaveTheOldOnesToAgreeTo() async {
        await fillIn()
        server[signupPath] = .error(400, "TERMS_NOT_ACCEPTED", "Accept the current Terms.")
        server["/api/v1/legal"] = .error(500, "INTERNAL", "Oops.")
        await form.submit()
        #expect(!form.hasAgreed && form.documents.value == nil)
        #expect(form.problems[.agreement]?.contains("couldn't load") == true && form.problems[.agreement]?.contains("Oops.") == true)
        #expect(form.problems[.agreement]?.contains("Read") == false)
        await form.submit()
        #expect(server.requests(to: signupPath).count == 1)
        #expect(form.problems[.agreement] != nil)
        expectFieldsKept()
    }

    @Test(arguments: [(nil, 2), (3, nil), (nil, nil)] as [(Int?, Int?)])
    func withoutTermsInForceSignupIsClosed(terms: Int?, privacy: Int?) async {
        #expect(!form.isClosed) // not before the server has said so
        server["/api/v1/legal"] = .legal(terms: terms, privacy: privacy)
        await fillIn()
        #expect(form.isClosed)
        await form.submit()
        #expect(server.requests(to: signupPath).isEmpty)

        server["/api/v1/legal"] = .legal(terms: 1, privacy: 1)
        await form.reload()
        #expect(!form.isClosed)
    }

    @Test func aTakenEmailOffersLoggingIn() async {
        await fillIn()
        server[signupPath] = .error(409, "CONFLICT", "An account with that email already exists.")
        await form.submit()
        #expect(form.problems == [.email: "An account with that email already exists."])
        #expect(form.suggestsLogin)
        expectFieldsKept()
        form.email = "ada2@x.test"
        #expect(form.problems.isEmpty && !form.suggestsLogin)
    }

    @Test func aBreachedPasswordIsAProblemWithThePassword() async {
        await fillIn()
        server[signupPath] = .error(400, "PASSWORD_BREACHED", "Choose another password.")
        await form.submit()
        #expect(form.problems == [.password: "Choose another password."])
    }

    @Test func otherRefusalsAreShownAsTheyAre() async {
        await fillIn()
        server[signupPath] = .error(429, "RATE_LIMITED", "Too many requests.")
        await form.submit()
        #expect(form.notice == "Too many requests." && form.announcement == form.notice && form.problems.isEmpty && !form.suggestsLogin)
    }

    @Test(arguments: [URLError.Code.timedOut, .networkConnectionLost, nil])
    func afterALostAnswerATakenEmailSaysToLogIn(code: URLError.Code?) async {
        await fillIn()
        if let code {
            server.failure = URLError(code)
        } else {
            server[signupPath] = .error(502, "INTERNAL", "Bad gateway.")
        }
        await form.submit()
        #expect(form.notice?.contains("may have been created") == true)
        #expect(form.suggestsLogin)
        expectFieldsKept()
        #expect(form.hasAgreed)

        server.failure = nil
        server[signupPath] = .error(409, "CONFLICT", "An account with that email already exists.")
        await form.submit()
        #expect(form.problems[.email]?.hasPrefix("An account with that email already exists.") == true)
        #expect(form.problems[.email]?.contains("log in with the password you chose") == true)
        #expect(form.notice == nil && form.suggestsLogin)

        // Somebody else's address was never sent.
        form.email = "taken@x.test"
        await form.submit()
        #expect(form.problems[.email] == "An account with that email already exists.")
    }

    @Test func offlineNothingWasSentSoNothingIsSaidAboutAnAccount() async {
        await fillIn()
        server.failure = URLError(.notConnectedToInternet)
        await form.submit()
        #expect(form.notice == APIError.network(URLError(.notConnectedToInternet)).message)
        #expect(!form.suggestsLogin)
    }

    @Test func comingBackFromAnotherScreenLoadsNothingAgain() async {
        #expect(!form.hasEntries)
        await fillIn()
        await form.load()
        #expect(server.requests(to: "/api/v1/settings").count == 1 && server.requests(to: "/api/v1/legal").count == 1)
        #expect(form.hasAgreed && form.hasEntries)
    }

    @Test func leavingWhileItLoadsStillFinishesLoading() async {
        let visit = Task { await form.load() }
        await Task.yield()
        visit.cancel()
        await visit.value
        await fillIn()
        server[signupPath] = .signedIn
        await form.submit()
        #expect(form.botCheck.problem == nil && session.user != nil)
    }

    @Test func nothingIsSentUntilTheBotCheckIsPassed() async {
        server["/api/v1/settings"] = .json(#"{"turnstileSiteKey":"0xKEY"}"#)
        await fillIn()
        await form.submit()
        #expect(form.botCheck.problem != nil)
        #expect(server.requests(to: signupPath).isEmpty)
    }

    @Test func theCountryIsTheirsToChoose() { #expect(form.country == nil) }

    /// What Go's mail.ParseAddress takes, which is the server's check.
    @Test(arguments: [
        "a@b", "o'brien+x@x.test", "é@exämple.test", "a/b=c@x_y.test", "\"a..b\"@x.test", "\"a b\"@x.test", "a@[127.0.0.1]",
        "Ada <a@x.test>", "a@x.test (work)",
    ])
    func anAddressTheServerTakesIsSent(_ email: String) async {
        await fillIn()
        form.email = email
        server[signupPath] = .signedIn
        await form.submit()
        #expect(server.bodies(to: signupPath).first?["email"] as? String == email)
    }

    @Test func spacesAroundTheAtAreDropped() async {
        await fillIn()
        form.email = "ada @ x.test"
        server[signupPath] = .signedIn
        await form.submit()
        #expect(server.bodies(to: signupPath).first?["email"] as? String == "ada@x.test")
    }

    @Test func offensiveTextIsAProblemWithTheName() async {
        await fillIn()
        let message = "Remove the offensive language and try again."
        server[signupPath] = .error(400, "OBJECTIONABLE_CONTENT", message)
        await form.submit()
        #expect(form.problems == [.displayName: message] && form.firstProblem == .displayName && form.notice == nil)
    }

    @Test(arguments: [(502, "BAD_GATEWAY"), (503, "UNAVAILABLE")])
    func aBotCheckTheServerCouldNotDoCreatesNothing(status: Int, code: String) async {
        await fillIn()
        server[signupPath] = .error(status, code, "The bot check could not be completed.")
        await form.submit()
        #expect(form.notice == "The bot check could not be completed." && !form.suggestsLogin)

        server[signupPath] = .error(409, "CONFLICT", "Taken.")
        await form.submit()
        #expect(form.problems == [.email: "Taken."])
    }

    @Test func aGatewaysOwnErrorPageIsUnclear() async {
        await fillIn()
        server[signupPath] = HTTPResponse(status: 502, body: Data("<html>".utf8))
        await form.submit()
        #expect(form.notice?.contains("may have been created") == true && form.suggestsLogin)
    }

    @Test func tryingAgainWhileClosedSaysWhatHappened() async {
        server["/api/v1/legal"] = .legal(terms: nil, privacy: nil)
        await form.load()
        #expect(form.reloadNotice == nil)
        await form.reload()
        #expect(form.isClosed && !form.isReloading && form.reloadNotice != nil)
        server["/api/v1/legal"] = .error(500, "INTERNAL", "Oops.")
        await form.reload()
        #expect(form.isClosed && form.reloadNotice == "Oops.")
        server["/api/v1/legal"] = .legal(terms: 1, privacy: 1)
        await form.reload()
        #expect(!form.isClosed && form.reloadNotice == nil)
    }

    @Test func aProblemWithLoadingGoesOnceLoaded() async {
        server["/api/v1/legal"] = .error(500, "INTERNAL", "Oops.")
        await fillIn()
        await form.submit()
        #expect(form.problems[.agreement] != nil)
        server["/api/v1/legal"] = .legal(terms: 1, privacy: 1)
        await form.reload()
        #expect(form.problems[.agreement] == nil)
    }

    @Test func everyTryWithoutTheBotCheckIsAnnounced() async {
        server["/api/v1/settings"] = .json(#"{"turnstileSiteKey":"0xKEY"}"#)
        await fillIn()
        for _ in 0..<2 {
            await form.submit()
            #expect(form.announcement != nil && form.announcement == form.botCheck.problem)
        }
    }
}
