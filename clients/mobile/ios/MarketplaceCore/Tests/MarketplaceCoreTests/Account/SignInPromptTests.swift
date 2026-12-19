import Foundation
import ProductExitKit
import Testing
@testable import MarketplaceCore

@MainActor
@Suite(.timeLimit(.minutes(1)))
struct SignInPromptTests {
    private let server = FakeServer()
    private let session: SessionModel
    private let prompt: SignInPrompt

    init() {
        session = server.session()
        prompt = SignInPrompt(session: session)
        server["/api/v1/auth/login"] = .signedIn
        server["/api/v1/auth/logout"] = HTTPResponse(status: 204)
    }

    private func logIn() async {
        await session.signIn(email: "a@x.test", password: "pw")
        prompt.sessionChanged()
    }

    @Test func runsAtOnceWhenSignedIn() async {
        await logIn()
        var runs = 0
        prompt.require { runs += 1 }
        #expect(runs == 1 && !prompt.isPresented)
    }

    @Test func runsOnceAfterSigningInWhenTheSheetHasGone() async {
        await session.restore()
        var runs = 0
        prompt.require { runs += 1 }
        #expect(prompt.isPresented && runs == 0)
        await logIn()
        #expect(!prompt.isPresented && runs == 0) // it may show a screen, which needs the sheet out of the way
        prompt.dismissed()
        #expect(runs == 1)
        prompt.dismissed()
        prompt.present(.login)
        prompt.dismissed()
        #expect(runs == 1)
    }

    @Test func neverRunsAfterCancel() async {
        await session.restore()
        var runs = 0
        prompt.require { runs += 1 }
        prompt.isPresented = false
        prompt.dismissed()
        prompt.present(.signup)
        #expect(prompt.start == .signup)
        await logIn()
        prompt.dismissed()
        #expect(runs == 0)
    }

    /// The sheet can open while a saved sign-in is still being checked, or after that failed.
    @Test(arguments: [false, true])
    func neverRunsWhenTheSavedSignInTurnsUpAfterCancel(wasOffline: Bool) async {
        let session = server.session(savedToken: "r0")
        let prompt = SignInPrompt(session: session)
        server["/api/v1/auth/refresh"] = .signedIn
        if wasOffline {
            server.failure = URLError(.notConnectedToInternet)
            await session.restore()
            guard case .offline = session.phase else { Issue.record("not offline"); return }
            server.failure = nil
        }
        var runs = 0
        prompt.require { runs += 1 }
        prompt.isPresented = false // Cancel, and the sheet starts to close
        await session.restore()
        #expect(session.user != nil)
        prompt.sessionChanged()
        prompt.dismissed()
        #expect(runs == 0)
    }

    @Test func runsWhenTheSavedSignInTurnsUpBehindTheSheet() async {
        let session = server.session(savedToken: "r0")
        let prompt = SignInPrompt(session: session)
        server["/api/v1/auth/refresh"] = .signedIn
        var runs = 0
        prompt.require { runs += 1 }
        await session.restore()
        prompt.sessionChanged()
        prompt.dismissed()
        #expect(runs == 1)
    }

    @Test func neverRunsAsSomeoneOtherThanWhoSignedInThroughTheSheet() async {
        await session.restore()
        var runs = 0
        prompt.require { runs += 1 }
        await logIn()
        await session.signOut()
        server["/api/v1/auth/login"] = .signedIn("u2")
        await session.signIn(email: "b@x.test", password: "pw")
        #expect(session.user?.id == "u2")
        prompt.sessionChanged() // the sheet is already closing
        prompt.dismissed()
        #expect(runs == 0)
    }

    @Test func aSheetOpenedForSomethingElseForgetsTheAction() async {
        await session.restore()
        var runs = 0
        prompt.require { runs += 1 }
        prompt.present(.login)
        await logIn()
        prompt.dismissed()
        #expect(runs == 0)
    }

    @Test func closingForgetsTheFailedAttempt() async {
        await session.restore()
        server["/api/v1/auth/login"] = .error(401, "UNAUTHORIZED", "Invalid email or password.")
        prompt.present(.login)
        await logIn()
        #expect(prompt.isPresented && session.errorMessage != nil)
        prompt.isPresented = false
        prompt.dismissed()
        #expect(session.errorMessage == nil)
    }
}
