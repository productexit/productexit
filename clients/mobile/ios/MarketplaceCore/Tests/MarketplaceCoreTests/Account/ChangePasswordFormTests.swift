import Foundation
import ProductExitKit
import Testing
@testable import MarketplaceCore

private let path = "/api/v1/me/password"

@MainActor
@Suite(.timeLimit(.minutes(1)))
struct ChangePasswordFormTests {
    private let server = FakeServer()
    private let session: SessionModel
    private let form: ChangePasswordForm

    init() async {
        session = await server.signedIn()
        server["/api/v1/auth/refresh"] = .signedIn
        server[path] = HTTPResponse(status: 204)
        form = ChangePasswordForm(session: session)
        form.current = "old password 1"
        form.new = "new password 1"
        form.repeated = "new password 1"
    }

    @Test func changesItAndForgetsWhatWasTyped() async {
        #expect(await form.submit())
        #expect(form.isSaved && !form.hasEntries && session.user != nil)
        #expect(server.bodies(to: path) as NSArray == [["currentPassword": "old password 1", "newPassword": "new password 1"]])
        form.current = "x"
        #expect(!form.isSaved)
    }

    @Test func eachProblemSitsOnItsFieldAndNothingIsSent() async {
        form.repeated = "another one 12"
        #expect(await !form.submit() && form.firstProblem == .repeated)
        form.new = "short"
        #expect(await !form.submit() && form.firstProblem == .new)
        (form.new, form.repeated) = (form.current, form.current)
        #expect(await !form.submit() && form.firstProblem == .new)
        (form.current, form.new) = ("", String(repeating: "a", count: 257))
        #expect(await !form.submit())
        #expect(form.problems.count == 2 && server.requests(to: path).isEmpty)
    }

    @Test(arguments: [
        (HTTPResponse.error(400, "VALIDATION_FAILED", "Current password is incorrect."), ChangePasswordForm.Field.current as ChangePasswordForm.Field?, "Current password is incorrect."),
        (.error(400, "PASSWORD_BREACHED", "This password has leaked."), .new, "This password has leaked."),
        (.error(409, "CONFLICT", "Your password was just changed. Try again with the new one."), nil, "Your password was just changed. Try again with the new one."),
        (.error(429, "RATE_LIMITED", "Too many tries."), nil, "Your password hasn't changed. Too many tries."),
    ])
    func refusalsSayItDidNotChange(refusal: HTTPResponse, field: ChangePasswordForm.Field?, text: String) async {
        server[path] = refusal
        #expect(await !form.submit())
        #expect(form.firstProblem == field && form.announcement == text && form.new == "new password 1" && !form.isSaved)
    }

    /// Sent, and no answer: it may be the new one. Trying again explains why the old one is refused.
    @Test func aLostAnswerSaysItMayHaveChanged() async {
        server[path] = .error(502, "BAD", "Bad gateway")
        #expect(await !form.submit())
        #expect(form.notice?.contains("may or may not") == true && form.hasEntries && session.user != nil)
        server[path] = .error(400, "VALIDATION_FAILED", "Current password is incorrect.")
        #expect(await !form.submit())
        #expect(form.problems[.current]?.contains("already in use") == true)
        (form.new, form.repeated) = ("other password", "other password")
        #expect(await !form.submit())
        #expect(form.problems[.current] == "Current password is incorrect.")
    }

    /// Offline, it never left the phone.
    @Test func offlineItDidNotChange() async {
        server.failure = URLError(.notConnectedToInternet)
        #expect(await !form.submit())
        #expect(form.notice?.hasPrefix("Your password hasn't changed.") == true)
    }
}
