import Foundation
import ProductExitKit
import Testing
@testable import MarketplaceCore

private let mePath = "/api/v1/me"

@MainActor
@Suite(.timeLimit(.minutes(1)))
struct EmailChangeFormTests {
    private let server = FakeServer()
    private let session: SessionModel
    private let form: EmailChangeForm

    init() async {
        session = server.session()
        server["/api/v1/auth/login"] = .signedIn
        server[mePath] = .me()
        await session.signIn(email: "a@x.test", password: "pw")
        form = EmailChangeForm(session: session)
    }

    private var sent: [[String: Any]] { server.bodies(to: mePath).filter { !$0.isEmpty } }

    /// The server saves the whole profile at once, so what they wrote on the website must go back to it.
    @Test func sendsTheLatestProfileWithTheNewAddress() async {
        server[mePath] = .me(profile: #","firstName":"Ada","lastName":"Byron","about":"Maths","expertise":["SQL"]"#)
        await form.load()
        #expect(!form.needsName)
        form.email = " new@x.test "
        form.password = " pw "
        let changed = await form.submit()
        #expect(changed && form.password.isEmpty)
        #expect(sent as NSArray == [[
            "firstName": "Ada", "lastName": "Byron", "about": "Maths", "expertise": ["SQL"], "email": "new@x.test", "currentPassword": " pw ",
        ]])
    }

    /// A new account has only a display name, and the server refuses a profile without both names.
    @Test func aNewAccountGivesItsNameToo() async {
        await form.load()
        #expect(form.needsName)
        form.email = "new@x.test"
        form.password = "pw"
        #expect(await !form.submit())
        #expect(form.firstProblem == .firstName && form.problems[.lastName] != nil && sent.isEmpty)
        form.firstName = " Ada "
        form.lastName = "Byron"
        #expect(form.problems.isEmpty)
        #expect(await form.submit())
        #expect(sent.first?["firstName"] as? String == "Ada" && sent.first?["lastName"] as? String == "Byron")
    }

    @Test func eachMissingPartIsAProblemAndNothingIsSent() async {
        form.firstName = String(repeating: "a", count: 40)
        form.lastName = String(repeating: "b", count: 40)
        form.email = "A@x.test "
        #expect(await !form.submit())
        #expect(form.problems[.lastName] != nil && form.problems[.email] != nil && form.problems[.password] != nil && sent.isEmpty)
    }

    @Test(arguments: [
        (HTTPResponse.error(409, "EMAIL_TAKEN", "Taken."), EmailChangeForm.Field.email as EmailChangeForm.Field?),
        (.error(400, "OBJECTIONABLE_CONTENT", "Remove it."), .firstName),
        (.error(400, "VALIDATION_FAILED", "Current password is incorrect."), nil),
        (.error(409, "EMAIL_LOCKED_BY_DEAL", "You can't change your email while a deal is in escrow."), nil),
    ])
    func refusalsKeepWhatTheyTyped(refusal: HTTPResponse, field: EmailChangeForm.Field?) async {
        await fillIn()
        server.patchReply = refusal
        #expect(await !form.submit())
        #expect(form.email == "new@x.test" && form.firstProblem == field && (form.notice == nil) == (field != nil))
        #expect(form.announcement != nil && !form.isWorking)
    }

    /// The server changes the address before it answers.
    @Test func aLostAnswerThatChangedItCountsAsChanged() async {
        await fillIn()
        server.patchReply = .error(502, "BAD", "Bad gateway")
        server.afterPatch = .me(email: "new@x.test")
        #expect(await form.submit())
        #expect(session.user?.email == "new@x.test")
    }

    /// The answer was lost, and so was the check after it. The sheet behind the form then finds out.
    @Test func tryingAgainAfterTheAddressChangedIsSuccess() async {
        await fillIn()
        server.failure = URLError(.timedOut)
        #expect(await !form.submit())
        server.failure = nil
        server[mePath] = .me(email: "new@x.test")
        await session.refreshUser()
        let count = sent.count
        #expect(await form.submit())
        #expect(form.problems.isEmpty && sent.count == count)
    }

    /// Someone else's address must never count as this form's success, nor their profile take these names.
    @Test func itIsNoGoodOnceSomeoneElseHasSignedIn() async {
        await fillIn()
        await session.signOut()
        await server.signIn("u2", to: session)
        server[mePath] = .me("u2", email: "new@x.test")
        await session.refreshUser()
        #expect(await !form.submit())
        #expect(form.notice != nil && sent.isEmpty)
    }

    private func fillIn() async {
        await form.load()
        form.email = "new@x.test"
        form.password = "pw"
        form.firstName = "Ada"
        form.lastName = "Byron"
    }
}
