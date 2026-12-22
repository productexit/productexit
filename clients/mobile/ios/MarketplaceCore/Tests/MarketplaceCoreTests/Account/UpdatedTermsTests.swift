import Foundation
import ProductExitKit
import Testing
@testable import MarketplaceCore

private let pendingPath = "/api/v1/me/legal/pending"
private let acceptPath = "/api/v1/me/legal/accept"

@MainActor
@Suite(.timeLimit(.minutes(1)))
struct UpdatedTermsTests {
    private let server = FakeServer()
    private let session: SessionModel
    private let notices: AccountNotices
    private var terms: UpdatedTerms { notices.terms }

    init() {
        session = server.session()
        notices = AccountNotices(session: session)
        server["/api/v1/auth/login"] = .signedIn
        server["/api/v1/auth/logout"] = HTTPResponse(status: 204)
        server["/api/v1/me"] = .me()
        server[acceptPath] = HTTPResponse(status: 204)
    }

    private func logIn() async {
        await session.signIn(email: "a@x.test", password: "pw")
        await notices.sessionChanged()
    }

    private static func pending(_ id: String, version: Int) -> HTTPResponse {
        .json(#"{"pending":[{"id":"\#(id)","kind":"terms","title":"Terms of Service","version":\#(version),"effectiveAt":"2026-12-19T00:00:00Z"}]}"#)
    }
    private static let none = HTTPResponse.json(#"{"pending":[]}"#)

    @Test func pendingDocumentsShowAtSignInUntilAccepted() async {
        server[pendingPath] = Self.pending("d4", version: 4)
        await logIn()
        #expect(notices.current == .updatedTerms && terms.documents.map(\.version) == [4] && terms.documents[0].kind == .terms)
        notices.dismiss()
        #expect(notices.current == .updatedTerms)
        server[pendingPath] = Self.none
        await terms.accept()
        #expect(notices.current == nil && !terms.isWorking)
        #expect(server.bodies(to: acceptPath) as NSArray == [["documentIds": ["d4"]]])
    }

    @Test func nothingPendingShowsNothing() async {
        server[pendingPath] = Self.none
        await logIn()
        #expect(notices.current == nil)
    }

    @Test func aFailedCheckAtSignInIsSilent() async {
        await logIn() // 404
        #expect(notices.current == nil)
    }

    @Test func aRefusalShowsThem() async {
        server[pendingPath] = Self.none
        await logIn()
        server[pendingPath] = Self.pending("d4", version: 4)
        server["/offers"] = .error(403, "TERMS_REACCEPTANCE_REQUIRED", "Accept the updated terms.")
        await #expect(throws: APIError.self) { try await session.client.send(.post, "/offers") }
        while notices.current == nil { await Task.yield() }
        #expect(notices.current == .updatedTerms && terms.documents.count == 1)
        #expect(server.requests(to: "/offers").count == 1)
    }

    @Test func aRefusalWhoseDocumentsDoNotLoadCanBeRetried() async {
        await logIn()
        await notices.refused(.termsReacceptanceRequired, userID: "u1")
        #expect(notices.current == .updatedTerms && terms.documents.isEmpty && terms.notice != nil)
        server[pendingPath] = Self.pending("d4", version: 4)
        await terms.load()
        #expect(terms.documents.count == 1 && terms.notice == nil)
    }

    @Test func aFailedAcceptanceCanBeRetried() async {
        server[pendingPath] = Self.pending("d4", version: 4)
        await logIn()
        server.failure = URLError(.notConnectedToInternet)
        await terms.accept()
        #expect(notices.current == .updatedTerms && terms.notice != nil && !terms.isWorking && terms.documents.count == 1)
        server.failure = nil
        server[pendingPath] = Self.none
        await terms.accept()
        #expect(notices.current == nil)
    }

    /// A still newer version started while they read: they haven't seen it, so they must be asked.
    @Test func aNewerVersionIsAskedForSeparately() async {
        server[pendingPath] = Self.pending("d4", version: 4)
        await logIn()
        server[pendingPath] = Self.pending("d5", version: 5)
        await terms.accept()
        #expect(notices.current == .updatedTerms && terms.documents.map(\.version) == [5])
        #expect(server.bodies(to: acceptPath) as NSArray == [["documentIds": ["d4"]]])
    }

    @Test func theyComeBeforeConfirmingAnEmail() async {
        server[pendingPath] = Self.pending("d4", version: 4)
        await logIn()
        notices.confirmation.present()
        #expect(notices.current == .updatedTerms)
        server[pendingPath] = Self.none
        await terms.accept()
        #expect(notices.current == .confirmEmail)
        notices.dismiss()
        #expect(notices.current == nil)
    }

    @Test func signingOutClosesThem() async {
        server[pendingPath] = Self.pending("d4", version: 4)
        await logIn()
        server.failure = URLError(.notConnectedToInternet)
        await session.signOut()
        await notices.sessionChanged()
        #expect(notices.current == nil && terms.documents.isEmpty)
    }

    @Test func aLateAnswerIsNotShownToSomeoneElse() async {
        server[pendingPath] = Self.pending("d4", version: 4)
        server.hold(pendingPath)
        let signingIn = Task { await logIn() }
        await server.waitForRequest(to: pendingPath)
        await session.signOut()
        await notices.sessionChanged()
        server.release(pendingPath)
        await signingIn.value
        #expect(notices.current == nil && terms.documents.isEmpty)
    }
}
