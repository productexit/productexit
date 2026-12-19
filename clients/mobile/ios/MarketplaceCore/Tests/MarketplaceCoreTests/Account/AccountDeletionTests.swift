import Foundation
import ProductExitKit
import Testing
@testable import MarketplaceCore

private let path = "/api/v1/me/delete"

@MainActor
@Suite(.timeLimit(.minutes(1)))
struct AccountDeletionTests {
    private let server = FakeServer()
    private let session: SessionModel
    private let deletion: AccountDeletion

    init() async {
        session = await server.signedIn()
        deletion = AccountDeletion(session: session)
    }

    @Test func schedulesItSignsOutAndSaysHowToStopIt() async {
        server[path] = .json(#"{"scheduledFor":"2027-01-02T10:00:00Z"}"#, status: 202)
        (deletion.password, deletion.confirmation) = ("pw", " DELETE ")
        #expect(await deletion.submit())
        #expect(server.bodies(to: path) as NSArray == [["password": "pw", "confirm": "DELETE"]])
        guard case .signedOut(let message?) = session.phase else { Issue.record("still signed in"); return }
        #expect(message.contains("2027") && message.contains("Log in before then to keep it") && deletion.password.isEmpty)
    }

    /// The same word the website asks for.
    @Test func theWordIsTheWebsites() throws {
        let page = try String(contentsOf: repository.appending(path: "clients/web/src/pages/account-data-page.tsx"), encoding: .utf8)
        #expect(page.contains("Type \(AccountDeletion.confirmationWord) to confirm"))
    }

    @Test func nothingIsSentWithoutThePasswordAndTheWord() async {
        deletion.confirmation = "delete"
        #expect(await !deletion.submit())
        #expect(deletion.firstProblem == .password && deletion.problems.count == 2 && server.requests(to: path).isEmpty)
    }

    @Test func blockersShowInFull() async {
        let blockers = "Finish or cancel your open deals before you delete the account. Withdraw your pending offers before you delete the account."
        server[path] = .error(409, "ACCOUNT_DELETE_BLOCKED", blockers)
        (deletion.password, deletion.confirmation) = ("pw", "DELETE")
        #expect(await !deletion.submit())
        #expect(deletion.blockers == blockers && deletion.announcement == blockers && deletion.notice == nil && session.user != nil)
    }

    @Test func aWrongPasswordSitsOnItsField() async {
        server[path] = .error(400, "VALIDATION_FAILED", "Password is incorrect.")
        (deletion.password, deletion.confirmation) = ("pw", "DELETE")
        #expect(await !deletion.submit())
        #expect(deletion.problems == [.password: "Password is incorrect."])
    }

    /// Logging in is what cancels it, so nobody should do that to find out.
    @Test func aLostAnswerWarnsThatLoggingInCancelsIt() async {
        server[path] = .error(502, "BAD", "Bad gateway")
        (deletion.password, deletion.confirmation) = ("pw", "DELETE")
        #expect(await !deletion.submit())
        #expect(deletion.notice?.contains("may already be set") == true && deletion.notice?.contains("logging in cancels") == true)
        #expect(session.user != nil)
        // The session turns out to have ended, so it was: the warning must outlive this screen.
        server[path] = .error(401, "UNAUTHORIZED", "Expired.")
        server["/api/v1/auth/refresh"] = .error(401, "UNAUTHORIZED", "Log in again.")
        #expect(await !deletion.submit())
        guard case .signedOut(let message?) = session.phase else { Issue.record("no message"); return }
        #expect(message.contains("logging in cancels"))
    }
}
