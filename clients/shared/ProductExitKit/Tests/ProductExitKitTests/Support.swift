import Foundation
import Synchronization
import Testing
@testable import ProductExitKit

let testConfig = try! APIConfiguration(baseURL: "https://api.test")

/// Answers requests from a closure and remembers them.
final class FakeTransport: HTTPTransport {
    typealias Handler = @Sendable (URLRequest) async throws -> HTTPResponse
    private let log = Mutex<[URLRequest]>([])
    private let overlap = Mutex<(now: Int, max: Int)>((0, 0))
    private let handler: Handler

    init(_ handler: @escaping Handler) { self.handler = handler }

    func send(_ request: URLRequest) async throws -> HTTPResponse {
        log.withLock { $0.append(request) }
        let writesCookie = AuthSession.cookiePaths.contains(request.path)
        if writesCookie { overlap.withLock { $0.now += 1; $0.max = max($0.max, $0.now) } }
        defer { if writesCookie { overlap.withLock { $0.now -= 1 } } }
        return try await handler(request)
    }

    var requests: [URLRequest] { log.withLock { $0 } }
    func requests(to path: String) -> [URLRequest] { requests.filter { $0.path == path } }
    /// The most cookie-writing requests ever in flight at once.
    var maxCookieOverlap: Int { overlap.withLock { $0.max } }
}

extension URLRequest {
    var path: String { url!.path }
    var bearer: String? { value(forHTTPHeaderField: "Authorization") }
    var cookie: String? { value(forHTTPHeaderField: "Cookie") }
    var json: [String: String] { (try? JSONDecoder().decode([String: String].self, from: httpBody ?? Data())) ?? [:] }
}

/// Holds whoever waits until it opens.
actor Gate {
    private var isOpen = false
    private var waiting: [CheckedContinuation<Void, Never>] = []
    func wait() async {
        if isOpen { return }
        await withCheckedContinuation { waiting.append($0) }
    }
    func open() {
        isOpen = true
        for w in waiting { w.resume() }
        waiting = []
    }
}

/// Waits for something another task will do.
func eventually(_ what: Comment, isolation: isolated (any Actor)? = #isolation, _ test: () async -> Bool) async {
    for _ in 0..<2000 {
        if await test() { return }
        try? await Task.sleep(for: .milliseconds(1))
    }
    Issue.record(what)
}

/// Lets already started tasks run as far as they can.
func settle() async { try? await Task.sleep(for: .milliseconds(30)) }

struct StoreFailure: Error {}

/// A token store that can fail, and reports each save as it happens.
final class FakeStore: RefreshTokenStore {
    struct State { var token: String?; var failLoad = false, failSave = false, failDelete = false; var saves: [String] = [] }
    let state: Mutex<State>
    init(_ token: String? = nil) { state = Mutex(State(token: token)) }
    var token: String? { state.withLock { $0.token } }
    var saves: [String] { state.withLock { $0.saves } }
    func load() throws -> String? { try state.withLock { if $0.failLoad { throw StoreFailure() }; return $0.token } }
    func save(_ t: String) throws { try state.withLock { if $0.failSave { throw StoreFailure() }; $0.token = t; $0.saves.append(t) } }
    func delete() throws { try state.withLock { if $0.failDelete { throw StoreFailure() }; $0.token = nil } }
}

enum Reply {
    static func session(
        user: String = "alice", access: String = "access-1", refresh: String? = "refresh-1",
        role: String = "user", expires: String = "2099-01-01T00:00:00Z"
    ) -> HTTPResponse {
        let body = """
        {"user":{"id":"\(user)","email":"\(user)@x.test","displayName":"\(user)","platformRole":"\(role)"},
         "accessToken":"\(access)","accessTokenExpiresAt":"\(expires)"}
        """
        var headers: [String: String] = [:]
        if let refresh {
            headers["Set-Cookie"] = "bts_refresh=\(refresh); Path=/api/v1/auth; Expires=Thu, 10 Dec 2099 00:00:00 GMT; HttpOnly; SameSite=Lax"
        }
        return HTTPResponse(status: 200, headers: headers, body: Data(body.utf8))
    }

    static func error(_ status: Int, _ code: String = "INTERNAL", _ message: String = "msg", headers: [String: String] = [:]) -> HTTPResponse {
        HTTPResponse(status: status, headers: headers, body: Data(#"{"error":{"code":"\#(code)","message":"\#(message)"}}"#.utf8))
    }

    static let unauthorized = error(401, "UNAUTHORIZED", "Your session has expired. Please log in again.")
    static let noContent = HTTPResponse(status: 204)
    static let ok = HTTPResponse(status: 200, body: Data(#"{"ok":true}"#.utf8))
    static let mfa = HTTPResponse(status: 200, body: Data(#"{"mfaRequired":true,"mfaToken":"challenge","mfaExpiresAt":"2099-01-01T00:00:00.123456789Z"}"#.utf8))
}

struct OK: Decodable, Equatable { let ok: Bool }

struct Rig {
    let transport: FakeTransport
    let store: FakeStore
    let session: AuthSession
    let client: APIClient
    let sleeps = Sleeps()

    final class Sleeps: Sendable {
        let log = Mutex<[Duration]>([])
        var all: [Duration] { log.withLock { $0 } }
    }

    init(token: String? = nil, now: @escaping @Sendable () -> Date = { Date() }, _ handler: @escaping FakeTransport.Handler) {
        transport = FakeTransport(handler)
        store = FakeStore(token)
        let sleeps = self.sleeps
        session = AuthSession(
            configuration: testConfig, store: store, transport: transport,
            sleep: { d in sleeps.log.withLock { $0.append(d) } }, now: now
        )
        client = APIClient(configuration: testConfig, session: session, transport: transport)
    }

    func signIn(_ email: String = "alice") async throws { _ = try await session.signIn(email: email, password: "pw") }
}

/// A counter for handlers that answer differently each time.
final class Counter: Sendable {
    private let n = Mutex(0)
    func next() -> Int { n.withLock { $0 += 1; return $0 } }
}

func expectAPIError(_ code: APIErrorCode? = nil, isolation: isolated (any Actor)? = #isolation, _ work: () async throws -> Void) async -> APIError? {
    do { try await work(); Issue.record("expected an error"); return nil } catch let e as APIError {
        if let code { #expect(e.code == code) }
        return e
    } catch { Issue.record("unexpected \(error)"); return nil }
}
