import Foundation
import ProductExitKit
import Synchronization
import Testing

/// Answers by "METHOD /path" (without `/api/v1`), and remembers what was asked.
final class FakeAPI: HTTPTransport {
    struct Sent: Sendable {
        let method: String
        let path: String
        let query: String?
        let body: Data?
        /// "POST /admin/x", for comparing.
        var line: String { "\(method) \(path)" }
        /// The JSON body with its keys sorted.
        var json: String {
            guard let body, let value = try? JSONSerialization.jsonObject(with: body),
                  let data = try? JSONSerialization.data(withJSONObject: value, options: [.sortedKeys, .withoutEscapingSlashes])
            else { return "" }
            return String(decoding: data, as: UTF8.self)
        }
    }

    struct Answer: Sendable {
        let status: Int
        let body: String
        static func ok(_ body: String) -> Self { Self(status: 200, body: body) }
        static func error(_ status: Int, _ code: String, _ message: String = "No.") -> Self {
            Self(status: status, body: #"{"error":{"code":"\#(code)","message":"\#(message)"}}"#)
        }
        static let noContent = Self(status: 204, body: "")
    }

    private let log = Mutex<[Sent]>([])
    private let answer: @Sendable (Sent) throws -> Answer

    init(_ answer: @escaping @Sendable (Sent) throws -> Answer) { self.answer = answer }
    /// One answer for everything.
    convenience init(always body: String) { self.init { _ in .ok(body) } }
    convenience init() { self.init { _ in .noContent } }

    func send(_ request: URLRequest) async throws -> HTTPResponse {
        let url = request.url!
        let sent = Sent(
            method: request.httpMethod ?? "", path: String(url.path.trimmingPrefix("/api/v1")),
            query: url.query(percentEncoded: false), body: request.httpBody
        )
        log.withLock { $0.append(sent) }
        let answer = try answer(sent)
        return HTTPResponse(status: answer.status, body: Data(answer.body.utf8))
    }

    var sent: [Sent] { log.withLock { $0 } }

    var client: APIClient {
        let config = try! APIConfiguration(baseURL: "https://api.test")
        return APIClient(
            configuration: config, session: AuthSession(configuration: config, store: NoTokens(), transport: self),
            transport: self
        )
    }
}

private struct NoTokens: RefreshTokenStore {
    func load() throws -> String? { nil }
    func save(_ token: String) throws {}
    func delete() throws {}
}

func decode<T: Decodable>(_ json: String, as type: T.Type = T.self) throws -> T {
    try APIJSON.decoder().decode(T.self, from: Data(json.utf8))
}

func response(_ status: Int, _ code: APIErrorCode, _ message: String = "No.") -> APIError {
    .response(.init(status: status, code: code, message: message))
}
