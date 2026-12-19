import Foundation
import ProductExitKit
import Synchronization
@testable import MarketplaceCore

/// A server that answers each path from a table, and remembers what it was sent.
final class FakeServer: HTTPTransport {
    private struct State {
        var replies: [String: HTTPResponse] = [:]
        var requests: [URLRequest] = []
        var failure: URLError?
        var held: Set<String> = []
        var patchReply: HTTPResponse?
        var afterPatch: HTTPResponse?
        var results: [String: (path: String, reply: HTTPResponse)] = [:]
        var methods: [String: HTTPResponse] = [:]
        var stored: Set<String> = []
        var slow: Set<String> = []
        var late: Set<String> = []
    }
    private let state = Mutex(State())

    init() {
        self["/api/v1/settings"] = .json(#"{"turnstileSiteKey":""}"#)
        self["/api/v1/legal"] = .legal(terms: 3, privacy: 2)
    }

    /// What a path always answers.
    subscript(path: String) -> HTTPResponse? {
        get { state.withLock { $0.replies[path] } }
        set { state.withLock { $0.replies[path] = newValue } }
    }

    /// Nothing gets through, until it is nil again.
    var failure: URLError? {
        get { state.withLock { $0.failure } }
        set { state.withLock { $0.failure = newValue } }
    }

    /// What PATCH answers, when not the same as GET.
    var patchReply: HTTPResponse? {
        get { state.withLock { $0.patchReply } }
        set { state.withLock { $0.patchReply = newValue } }
    }

    /// What GET answers once a PATCH has come.
    var afterPatch: HTTPResponse? {
        get { state.withLock { $0.afterPatch } }
        set { state.withLock { $0.afterPatch = newValue } }
    }

    /// What one method answers, when not the same as the others. As in "PUT /api/v1/me/settings".
    func answer(_ request: String, with reply: HTTPResponse?) { state.withLock { $0.methods[request] = reply } }

    /// What is PUT at `path` is what it answers from then on, also when the answer to the PUT is lost.
    func storesPuts(at path: String) { state.withLock { _ = $0.stored.insert(path) } }

    /// Once `path` has been answered with success, `other` answers `reply`.
    func after(_ path: String, _ other: String, answers reply: HTTPResponse) { state.withLock { $0.results[path] = (other, reply) } }

    /// Requests to a path wait, after they are counted, until `release`.
    func hold(_ path: String) { state.withLock { _ = $0.held.insert(path) } }
    func release(_ path: String) { state.withLock { _ = $0.held.remove(path) } }
    /// The next reply from a path is made at once, and arrives only after `releaseReply`.
    func holdNextReply(to path: String) { state.withLock { _ = $0.slow.insert(path) } }
    func releaseReply(to path: String) { state.withLock { _ = $0.late.remove(path) } }
    func waitForRequest(to path: String) async { while requests(to: path).isEmpty { await Task.yield() } }

    func requests(to path: String) -> [URLRequest] { state.withLock { $0.requests.filter { $0.url?.path == path } } }
    func bodies(to path: String) -> [[String: Any]] {
        requests(to: path).map { (try? JSONSerialization.jsonObject(with: $0.httpBody ?? Data())) as? [String: Any] ?? [:] }
    }

    func send(_ request: URLRequest) async throws -> HTTPResponse {
        let path = request.url!.path
        state.withLock { $0.requests.append(request) }
        while state.withLock({ $0.held.contains(path) }) { try await Task.sleep(for: .milliseconds(1)) }
        let reply = try state.withLock {
            if let failure = $0.failure { throw failure }
            if request.httpMethod == "PATCH" {
                if let after = $0.afterPatch { $0.replies[path] = after }
                if let reply = $0.patchReply { return reply }
            }
            let refusal = $0.methods["\(request.httpMethod ?? "") \(path)"].map { (400..<500).contains($0.status) } ?? false
            if request.httpMethod == "PUT", $0.stored.contains(path), !refusal, let body = request.httpBody {
                $0.replies[path] = HTTPResponse(status: 200, body: body)
            }
            let reply = $0.methods["\(request.httpMethod ?? "") \(path)"] ?? $0.replies[path] ?? .error(404, "NOT_FOUND", "Not found.")
            if reply.status < 300, let result = $0.results[path] { $0.replies[result.path] = result.reply }
            return reply
        }
        if state.withLock({ state in
            guard state.slow.remove(path) != nil else { return false }
            state.late.insert(path)
            return true
        }) {
            while state.withLock({ $0.late.contains(path) }) { try await Task.sleep(for: .milliseconds(1)) }
        }
        return reply
    }

    @MainActor func session(savedToken: String? = nil) -> SessionModel {
        let configuration = try! APIConfiguration(baseURL: "https://api.test")
        let session = AuthSession(configuration: configuration, store: InMemoryRefreshTokenStore(token: savedToken), transport: self)
        return SessionModel(session: session, client: APIClient(configuration: configuration, session: session, transport: self))
    }
}

extension HTTPResponse {
    static func json(_ text: String, status: Int = 200) -> HTTPResponse { HTTPResponse(status: status, body: Data(text.utf8)) }

    static func error(_ status: Int, _ code: String, _ message: String) -> HTTPResponse {
        .json(#"{"error":{"code":"\#(code)","message":"\#(message)"}}"#, status: status)
    }

    static func legal(terms: Int?, privacy: Int?) -> HTTPResponse {
        let documents = [("fees", "Fees", 1 as Int?), ("terms", "Terms of Service", terms), ("privacy", "Privacy Policy", privacy)]
            .compactMap { kind, title, version in
                version.map { #"{"kind":"\#(kind)","title":"\#(title)","version":\#($0),"effectiveAt":"2026-12-19T11:24:48.938114-07:00"}"# }
            }
        return .json(#"{"documents":[\#(documents.joined(separator: ","))]}"#)
    }

    static let signedIn = signedIn("u1")

    static func signedIn(_ id: String) -> HTTPResponse {
        HTTPResponse(
            status: 201,
            headers: ["Set-Cookie": "bts_refresh=r1; Path=/api/v1/auth; Expires=Thu, 10 Dec 2099 00:00:00 GMT; HttpOnly"],
            body: Data(#"{"user":\#(user(id)),"accessToken":"a-\#(id)","accessTokenExpiresAt":"2099-01-01T00:00:00Z"}"#.utf8)
        )
    }

    /// `GET /api/v1/me`. `profile` is more JSON fields.
    static func me(_ id: String = "u1", email: String = "a@x.test", verified: Bool = false, profile: String = "") -> HTTPResponse {
        .json(#"{"user":\#(user(id, email: email, verified: verified, profile: profile))}"#)
    }

    private static func user(_ id: String, email: String = "a@x.test", verified: Bool = false, profile: String = "") -> String {
        #"{"id":"\#(id)","email":"\#(email)","displayName":"A","platformRole":"user","emailVerified":\#(verified)\#(profile)}"#
    }
}

extension FakeServer {
    /// Someone signed in, and the session they are signed in to. `profile` is more JSON fields of their account.
    @MainActor func signedIn(_ id: String = "u1", profile: String = "") async -> SessionModel {
        let session = session()
        await signIn(id, to: session, profile: profile)
        return session
    }

    @MainActor func signIn(_ id: String, to session: SessionModel, profile: String = "") async {
        self["/api/v1/auth/login"] = .signedIn(id)
        self["/api/v1/auth/logout"] = HTTPResponse(status: 204)
        self["/api/v1/me"] = .me(id, profile: profile)
        await session.signIn(email: "a@x.test", password: "pw")
        await session.refreshUser()
    }
}

/// The top of this repository, for checking against the web's and the server's own files.
let repository = URL(filePath: #filePath).deletingLastPathComponent().appending(path: "../../../../../../..").standardized
