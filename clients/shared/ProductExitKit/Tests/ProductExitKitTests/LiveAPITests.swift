import Foundation
import Synchronization
import Testing
@testable import ProductExitKit

/// `PE_LIVE_API`, or nil when it is unset or empty.
private let liveAPI = ProcessInfo.processInfo.environment["PE_LIVE_API"].flatMap { $0.isEmpty ? nil : $0 }

private struct NotLocal: Error {}

/// These tests change a password, so only a server on this machine or the local network will do.
private func localAPI(_ address: String) throws -> APIConfiguration {
    let configuration = try APIConfiguration(baseURL: address, allowsLocalHTTP: true)
    guard let host = configuration.baseURL.host(), APIConfiguration.isLocal(host) else { throw NotLocal() }
    return configuration
}

@Suite struct LiveAPIAddressTests {
    @Test(arguments: ["https://productexit.com", "https://api.example.com:8080", "https://8.8.8.8", "https://localhost.example.com"])
    func otherHostsAreRefused(_ address: String) {
        #expect(throws: NotLocal.self) { try localAPI(address) }
    }

    @Test(arguments: ["http://localhost:18080", "http://127.0.0.1:18080", "https://my-mac.local"])
    func localHostsAreAccepted(_ address: String) throws {
        _ = try localAPI(address)
    }
}

/// Against a real API with the demo data: `PE_LIVE_API=http://localhost:18080 swift test --filter LiveAPITests`.
/// Changes the demo buyer's password and always puts it back. Refuses a server that isn't local.
/// The server allows ten logins per email in 15 minutes, which is one run: start the API afresh to run it again sooner.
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
            let configuration = try localAPI(liveAPI ?? "")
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

    /// Runs a test, then puts the demo password back however the test ended.
    private func restoringThePassword(_ test: () async throws -> Void) async throws {
        let result: Result<Void, any Error>
        do { result = .success(try await test()) } catch { result = .failure(error) }
        do { try await restorePassword() } catch { Issue.record(error, "The demo password may still be changed. Start the API afresh.") }
        try result.get()
    }

    private func restorePassword() async throws {
        let app = try App()
        do {
            try await app.signIn(Self.password)
        } catch let error as APIError where error.status == 401 {
            try await app.signIn(Self.newPassword)
            try await app.session.changePassword(current: Self.newPassword, new: Self.password)
        }
    }

    private struct RelaunchFailed: Error { let result: String }

    @Test func theSessionSurvivesAPasswordChangeAndOthersEnd() async throws {
        try await restoringThePassword {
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
    }

    /// The saved token was rotated by a refresh whose answer never arrived.
    @Test func theSessionSurvivesWhenTheTokenHadJustBeenRotated() async throws {
        try await restoringThePassword {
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
    }

    @Test func theSessionSurvivesWhenTheAnswerIsLost() async throws {
        try await restoringThePassword {
            let app = try App()
            try await app.signIn(Self.password)
            app.transport.lose(AuthSession.passwordPath)
            await #expect(throws: PasswordChangeUnconfirmed.self) {
                try await app.session.changePassword(current: Self.password, new: Self.newPassword)
            }
            app.transport.lose(nil)

            // It did change, so the old password is refused now, and the session is still good.
            let retry = await expectAPIError { try await app.session.changePassword(current: Self.password, new: Self.newPassword) }
            #expect(retry?.status == 400)
            let relaunched = try await app.relaunch()
            try await relaunched.session.changePassword(current: Self.newPassword, new: Self.password)
            _ = try await relaunched.relaunch()
        }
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
