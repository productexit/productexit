import Foundation

/// A stable error code from the server. Codes this app doesn't know still work; compare them by value.
public struct APIErrorCode: RawRepresentable, Hashable, Sendable, ExpressibleByStringLiteral, CustomStringConvertible {
    public let rawValue: String
    public init(rawValue: String) { self.rawValue = rawValue }
    public init(stringLiteral value: String) { rawValue = value }
    public var description: String { rawValue }

    public static let unauthorized: Self = "UNAUTHORIZED"
    public static let forbidden: Self = "FORBIDDEN"
    public static let notFound: Self = "NOT_FOUND"
    public static let validationFailed: Self = "VALIDATION_FAILED"
    public static let badRequest: Self = "BAD_REQUEST"
    public static let conflict: Self = "CONFLICT"
    public static let unavailable: Self = "UNAVAILABLE"
    public static let internalError: Self = "INTERNAL"
    public static let rateLimited: Self = "RATE_LIMITED"
    public static let accountSuspended: Self = "ACCOUNT_SUSPENDED"
    /// A staff account must turn on two-factor before it can use admin routes.
    public static let mfaRequired: Self = "MFA_REQUIRED"
    /// The action needs a fresh code. Thrown only when nobody gave one: see `APIClient.stepUp`.
    public static let mfaStepUpRequired: Self = "MFA_STEP_UP_REQUIRED"
    public static let mfaInvalidCode: Self = "MFA_INVALID_CODE"
    public static let mfaChallengeExpired: Self = "MFA_CHALLENGE_EXPIRED"
    public static let emailNotVerified: Self = "EMAIL_NOT_VERIFIED"
    public static let termsReacceptanceRequired: Self = "TERMS_REACCEPTANCE_REQUIRED"
    public static let membershipRequired: Self = "MEMBERSHIP_REQUIRED"
    public static let turnstileFailed: Self = "TURNSTILE_FAILED"
    /// The response had no error envelope.
    public static let unknown: Self = "UNKNOWN"
}

/// Why a request failed. A cancelled request throws `CancellationError` instead.
public enum APIError: Error, Equatable, Sendable {
    /// The server answered with an error status.
    public struct Response: Equatable, Sendable {
        public let status: Int
        public let code: APIErrorCode
        public let message: String
        /// What is still needed, for codes such as `BUYER_REQUIREMENTS_NOT_MET`.
        public let missing: [String]
        /// Seconds to wait before trying again.
        public let retryAfter: Int?

        public init(status: Int, code: APIErrorCode, message: String, missing: [String] = [], retryAfter: Int? = nil) {
            self.status = status
            self.code = code
            self.message = message
            self.missing = missing
            self.retryAfter = retryAfter
        }
    }

    case response(Response)
    /// No answer: offline, timed out, or the connection failed.
    case network(URLError)
    /// The server answered with something this app can't read.
    case decoding(String)
    /// The app built a bad request.
    case invalidRequest(String)
    /// The Keychain could not be read or written.
    case storage(String)
    /// Someone signed out, or signed in as somebody else, while this was in progress.
    case sessionChanged

    public var response: Response? {
        if case .response(let response) = self { response } else { nil }
    }
    public var status: Int? { response?.status }
    public var code: APIErrorCode? { response?.code }
    public var missing: [String] { response?.missing ?? [] }
    public var retryAfter: Int? { response?.retryAfter }

    public var isNetwork: Bool {
        if case .network = self { true } else { false }
    }

    /// Text to show a person.
    public var message: String {
        switch self {
        case .response(let response): response.message
        case .network: "Couldn't reach Product Exit. Check your connection and try again."
        case .decoding: "Product Exit sent something this version of the app can't read. Try again, or update the app."
        case .invalidRequest: "Something went wrong."
        case .storage: "Couldn't use this device's secure storage. Unlock the device and try again."
        case .sessionChanged: "Your sign-in changed. Try again."
        }
    }
}

extension APIError: LocalizedError {
    public var errorDescription: String? { message }
}

/// The new password was sent, and nothing says whether the server took it. The person is still signed in.
///
/// Any other error from a password change means the password didn't change.
public struct PasswordChangeUnconfirmed: Error, Equatable, Sendable {
    /// What came back instead of an answer: `.network`, `.decoding`, or a `.response` that isn't a refusal, such as a 500.
    public let cause: APIError

    /// Text to show a person.
    public var message: String {
        "We couldn't confirm the change, so your password may or may not be the new one. "
            + "Try again. If your current password is refused, the new one is already in use."
    }
}

extension PasswordChangeUnconfirmed: LocalizedError {
    public var errorDescription: String? { message }
}

extension Error {
    /// Text to show a person, whatever the error.
    public var userMessage: String {
        switch self {
        case let error as APIError: error.message
        case let error as PasswordChangeUnconfirmed: error.message
        default: "Something went wrong. Try again."
        }
    }
}

extension APIError {
    private struct Envelope: Decodable {
        struct Body: Decodable {
            let code: String
            let message: String
            let missing: [String]?
        }
        let error: Body
    }

    init(_ response: HTTPResponse) {
        guard let body = try? JSONDecoder().decode(Envelope.self, from: response.body).error else {
            self = .response(.init(
                status: response.status, code: .unknown,
                message: "Request failed with status \(response.status).",
                retryAfter: response.retryAfter
            ))
            return
        }
        self = .response(.init(
            status: response.status, code: .init(rawValue: body.code), message: body.message,
            missing: body.missing ?? [], retryAfter: response.retryAfter
        ))
    }
}
