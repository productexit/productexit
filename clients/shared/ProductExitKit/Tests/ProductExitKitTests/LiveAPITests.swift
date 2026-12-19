import Foundation
import Synchronization
import Testing
@testable import ProductExitKit

private let liveAPI = ProcessInfo.processInfo.environment["PE_LIVE_API"]

/// Against a real API with the demo data: `PE_LIVE_API=http://localhost:18080 swift test --filter LiveAPITests`.
/// Changes the demo buyer's password and puts it back, unless a test fails half way: then start the API afresh.
/// The server allows ten logins per email in 15 minutes, which is two runs. Never point it at production.
@Suite(.serialized, .enabled(if: liveAPI != nil, "Set PE_LIVE_API to run"), .timeLimit(.minutes(2)))
struct LiveAPITests {
    private static let email = "marcus@productexit.invalid"
    private static let password = "productexit-demo"
    private static let newPassword = "a-different-demo-passphrase-71"

    /// The real network, except that answers can be lost after the server has acted.
    private final class LossyTransport: HTTPTransport {
        private let real = URLSessionTransport()
        private let losing = Mutex<String?>(nil)

        func lose(_ path: String?) { losing.withLock { $0 = path } }

        func send(_ request: URLRequest) async throws -> HTTPResponse {
            let response = try await real.send(request)
            if losing.withLock({ $0 }) == request.path { throw URLError(.networkConnectionLost) }
            return response
        }
    }

    private struct App {
        let transport = LossyTransport()
        let store: FakeStore
        let session: AuthSession
        let client: APIClient

        init(store: FakeStore = FakeStore()) throws {
            let configuration = try APIConfiguration(baseURL: liveAPI ?? "", allowsLocalHTTP: true)
            self.store = store
            session = AuthSession(configuration: configuration, store: store, transport: transport)
            client = APIClient(configuration: configuration, session: session, transport: transport)
        }

        func signIn(_ password: String) async throws {
            guard case .signedIn = try await session.signIn(email: email, password: password) else {
                Issue.record("the demo account has two-factor on"); return
            }
        }

        /// What the app does at its next launch: only the stored token can bring the session back.
        func relaunch() async throws -> App {
            let next = try App(store: store)
            let restored = await next.session.restore()
            guard case .signedIn = restored else { throw RelaunchFailed(result: "\(restored)") }
            return next
        }
    }

    private struct RelaunchFailed: Error { let result: String }

    @Test func theSessionSurvivesAPasswordChangeAndOthersEnd() async throws {
        let other = try App(), app = try App()
        try await other.signIn(Self.password)
        try await app.signIn(Self.password)

        let wrong = await expectAPIError { try await app.session.changePassword(current: "not it at all", new: Self.newPassword) }
        #expect(wrong?.status == 400)

        try await app.session.changePassword(current: Self.password, new: Self.newPassword)
        guard case .signedOut = await (try App(store: other.store)).session.restore() else {
            Issue.record("the other session is still alive"); return
        }
        let relaunched = try await app.relaunch()
        try await relaunched.session.changePassword(current: Self.newPassword, new: Self.password)
        _ = try await relaunched.relaunch()
    }

    /// The saved token was rotated by a refresh whose answer never arrived.
    @Test func theSessionSurvivesWhenTheTokenHadJustBeenRotated() async throws {
        let app = try App()
        try await app.signIn(Self.password)
        let saved = app.store.token
        let credential = try #require(try await app.session.credential())
        app.transport.lose(AuthSession.refreshPath)
        _ = await expectAPIError { _ = try await app.session.credential(replacing: credential) }
        #expect(app.store.token == saved)
        app.transport.lose(nil)

        try await app.session.changePassword(current: Self.password, new: Self.newPassword)
        let relaunched = try await app.relaunch()
        try await relaunched.session.changePassword(current: Self.newPassword, new: Self.password)
        _ = try await relaunched.relaunch()
    }

    @Test func theSessionSurvivesWhenTheAnswerIsLost() async throws {
        let app = try App()
        try await app.signIn(Self.password)
        app.transport.lose(AuthSession.passwordPath)
        let lost = await expectAPIError { try await app.session.changePassword(current: Self.password, new: Self.newPassword) }
        #expect(lost?.isNetwork == true)
        app.transport.lose(nil)

        // It did change, so the old password is refused now, and the session is still good.
        let retry = await expectAPIError { try await app.session.changePassword(current: Self.password, new: Self.newPassword) }
        #expect(retry?.status == 400)
        let relaunched = try await app.relaunch()
        try await relaunched.session.changePassword(current: Self.newPassword, new: Self.password)
        _ = try await relaunched.relaunch()
    }

    @Test @MainActor func signingUpWorks() async throws {
        struct Documents: Decodable, Sendable {
            struct Document: Decodable, Sendable { let kind: String; let version: Int }
            let documents: [Document]
        }
        let app = try App()
        let model = SessionModel(session: app.session, client: app.client)
        await model.restore()
        let legal: Documents = try await app.client.get("/api/v1/legal")
        let versions = Dictionary(uniqueKeysWithValues: legal.documents.map { ($0.kind, $0.version) })
        let email = "kit-\(UUID().uuidString.prefix(8).lowercased())@productexit.invalid"
        try await model.signUp(Signup(
            displayName: "Kit Test", email: email, password: Self.newPassword,
            acceptedTermsVersion: #require(versions["terms"]), acceptedPrivacyVersion: #require(versions["privacy"]),
            country: "US", eligibilityAttested: true
        ))
        #expect(model.user?.email == email)
        await model.refreshUser()
        #expect(model.user?.email == email)
        _ = try await app.relaunch()
    }
}
