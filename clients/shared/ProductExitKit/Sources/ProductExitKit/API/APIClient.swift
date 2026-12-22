import Foundation
import Synchronization

/// Makes API requests as whoever is signed in, or anonymously when nobody is.
///
/// A 401 refreshes the session once and sends the request once more, never as a different person.
/// When the server wants a fresh second factor, `stepUp` asks for one and the request is sent once more.
/// Everything throws `APIError`, or `CancellationError` when the calling task was cancelled.
public final class APIClient: Sendable {
    private let builder: RequestBuilder
    private let transport: any HTTPTransport
    private let session: AuthSession
    /// Set its prompt, or use `.stepUpPrompt(client:)`.
    public let stepUp = StepUpGate()
    private let refusalHandler = Mutex<(@Sendable (APIErrorCode, String) -> Void)?>(nil)

    /// Pass the same transport and configuration the session uses.
    public init(configuration: APIConfiguration, session: AuthSession, transport: any HTTPTransport = URLSessionTransport()) {
        builder = RequestBuilder(configuration: configuration)
        self.session = session
        self.transport = transport
    }

    /// The server's origin.
    var baseURL: URL { builder.configuration.baseURL }

    /// Reports every error the server answers a signed-in person's request with, and that person's id, before the request
    /// throws it. For refusals that need the same thing from them whatever the screen, such as `.emailNotVerified`.
    ///
    /// One handler at a time; nil removes it. Check that they are still signed in: the answer may be late.
    public func onRefusal(_ handler: (@Sendable (_ code: APIErrorCode, _ userID: String) -> Void)?) {
        refusalHandler.withLock { $0 = handler }
    }

    // MARK: Typed requests

    public func get<T: Decodable>(
        _ path: String, query: [URLQueryItem] = [], as type: T.Type = T.self
    ) async throws -> T {
        try await request(.get, path, query: query)
    }

    public func post<T: Decodable>(
        _ path: String, body: (any Encodable & Sendable)? = nil, as type: T.Type = T.self
    ) async throws -> T {
        try await request(.post, path, body: body)
    }

    public func put<T: Decodable>(
        _ path: String, body: (any Encodable & Sendable)? = nil, as type: T.Type = T.self
    ) async throws -> T {
        try await request(.put, path, body: body)
    }

    public func patch<T: Decodable>(
        _ path: String, body: (any Encodable & Sendable)? = nil, as type: T.Type = T.self
    ) async throws -> T {
        try await request(.patch, path, body: body)
    }

    public func delete<T: Decodable>(_ path: String, as type: T.Type = T.self) async throws -> T {
        try await request(.delete, path)
    }

    public func request<T: Decodable>(
        _ method: HTTPMethod, _ path: String, query: [URLQueryItem] = [],
        body: (any Encodable & Sendable)? = nil, as type: T.Type = T.self
    ) async throws -> T {
        try Self.decode(T.self, from: await data(method, path, query: query, body: body))
    }

    /// For endpoints whose answer has no content (204), or whose content doesn't matter.
    public func send(
        _ method: HTTPMethod, _ path: String, query: [URLQueryItem] = [], body: (any Encodable & Sendable)? = nil
    ) async throws {
        _ = try await data(method, path, query: query, body: body)
    }

    /// The raw body, for files.
    public func data(
        _ method: HTTPMethod = .get, _ path: String, query: [URLQueryItem] = [], body: (any Encodable & Sendable)? = nil
    ) async throws -> Data {
        return try await answer(to: builder.request(method, path, query: query, body: body), path: path)
    }

    /// Sends one file as a form.
    public func upload(_ path: String, field: String, file: UploadFile) async throws {
        _ = try await upload(path, form: MultipartForm(field: field, files: [file]))
    }

    /// Sends text fields and files as a form, and reads the answer.
    public func upload<T: Decodable>(
        _ path: String, fields: [String: String] = [:], field: String, files: [UploadFile], as type: T.Type = T.self
    ) async throws -> T {
        try Self.decode(T.self, from: await upload(path, form: MultipartForm(fields: fields, field: field, files: files)))
    }

    private func upload(_ path: String, form: MultipartForm) async throws -> Data {
        var request = try builder.request(.post, path)
        request.setValue(form.contentType, forHTTPHeaderField: "Content-Type")
        request.httpBody = form.body
        return try await answer(to: request, path: path)
    }

    private func answer(to request: URLRequest, path: String) async throws -> Data {
        guard !AuthSession.cookiePaths.contains(path) else {
            throw APIError.invalidRequest("\(path) carries or writes the refresh token: use SessionModel or AuthSession.")
        }
        let credential = try await session.credential()
        do {
            return try await attempt(request, as: credential)
        } catch let refusal as APIError where refusal.code == .mfaStepUpRequired && path != Self.stepUpPath {
            guard let credential else { throw refusal }
            try await confirm(credential.userID, after: refusal)
            guard let now = try await session.credential(), now.userID == credential.userID else { throw APIError.sessionChanged }
            return try await attempt(request, as: now)
        }
    }

    /// Changes the password, with one step-up when the server wants it. Outside the session's gate, or the code's own
    /// request could wait for this one for ever.
    /// - Parameter userID: whose password. Never sent as anybody else.
    func changePassword(current: String, new: String, as userID: String) async throws {
        do {
            try await session.changePassword(current: current, new: new, as: userID)
        } catch let refusal as APIError where refusal.code == .mfaStepUpRequired {
            try await confirm(userID, after: refusal)
            try await session.changePassword(current: current, new: new, as: userID)
        }
    }

    /// Asks for a fresh second factor. Throws unless the server accepted one.
    private func confirm(_ userID: String, after refusal: APIError) async throws {
        let confirmed = try await stepUp.confirm(userID, in: session)
        try Task.checkCancellation()
        // Anything may have happened while the prompt was open.
        guard confirmed else {
            throw await session.user?.id == userID ? refusal : APIError.sessionChanged
        }
    }

    private func attempt(_ request: URLRequest, as first: AuthSession.Credential?) async throws -> Data {
        var credential = first
        var response = try await transport.answer(request.authorized(by: credential))

        if response.status == 401, let rejected = credential,
           let fresh = try await session.credential(replacing: rejected) {
            try Task.checkCancellation()
            credential = fresh
            response = try await transport.answer(request.authorized(by: fresh))
        }

        guard response.isSuccess else {
            let error = APIError(response)
            if let credential, let code = error.code {
                if code == .accountSuspended { await session.accountSuspended(credential, message: error.message) }
                refusalHandler.withLock { $0 }?(code, credential.userID)
            }
            throw error
        }
        return response.body
    }

    static func decode<T: Decodable>(_ type: T.Type, from data: Data) throws -> T {
        do {
            return try APIJSON.decoder().decode(type, from: data)
        } catch let DecodingError.keyNotFound(key, context) {
            throw APIError.decoding("\(type): missing \(Self.path(context.codingPath + [key]))")
        } catch let DecodingError.typeMismatch(_, context), let DecodingError.valueNotFound(_, context),
                let DecodingError.dataCorrupted(context) {
            // The path only, never the value: it could be private.
            throw APIError.decoding("\(type): unexpected value at \(Self.path(context.codingPath))")
        } catch {
            throw APIError.decoding("\(type)")
        }
    }

    private static func path(_ keys: [any CodingKey]) -> String {
        keys.isEmpty ? "the top level" : keys.map { $0.intValue.map(String.init) ?? $0.stringValue }.joined(separator: ".")
    }
}

extension URLRequest {
    func authorized(by credential: AuthSession.Credential?) -> URLRequest {
        guard let credential else { return self }
        var copy = self
        copy.setValue("Bearer \(credential.accessToken)", forHTTPHeaderField: "Authorization")
        return copy
    }
}
