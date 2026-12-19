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

    func requests(to path: String) -> [URLRequest] { state.withLock { $0.requests.filter { $0.url?.path == path } } }
    func bodies(to path: String) -> [[String: Any]] {
        requests(to: path).map { (try? JSONSerialization.jsonObject(with: $0.httpBody ?? Data())) as? [String: Any] ?? [:] }
    }

    func send(_ request: URLRequest) async throws -> HTTPResponse {
        try state.withLock {
            $0.requests.append(request)
            if let failure = $0.failure { throw failure }
            return $0.replies[request.url!.path] ?? .error(404, "NOT_FOUND", "Not found.")
        }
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

    static let signedIn = HTTPResponse(
        status: 201,
        headers: ["Set-Cookie": "bts_refresh=r1; Path=/api/v1/auth; Expires=Thu, 10 Dec 2099 00:00:00 GMT; HttpOnly"],
        body: Data(#"{"user":{"id":"u1","email":"a@x.test","displayName":"A","platformRole":"user"},"accessToken":"a1","accessTokenExpiresAt":"2099-01-01T00:00:00Z"}"#.utf8)
    )
}

/// The top of this repository, for checking against the web's and the server's own files.
let repository = URL(filePath: #filePath).deletingLastPathComponent().appending(path: "../../../../../../..").standardized
