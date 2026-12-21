import Foundation
import Observation
import ProductExitKit

// The consent to electronic records and signatures that every signature carries, and the typed name that is the
// signature. Shared by every screen that signs: an NDA now, deal documents later.

/// `GET /api/v1/esign-consent`: the wording, and the version a signature names. The server keeps the only copy; a
/// signature against an older version is refused with `ESIGN_CONSENT_OUTDATED`.
public struct ESignConsent: Decodable, Hashable, Sendable {
    public let version: String
    /// Several paragraphs, separated by a blank line.
    public let text: String
}

/// What a signer sends with every signature. The server adds where it came from.
public struct SigningRequest: Encodable, Hashable, Sendable {
    public let signedName: String
    public let electronicRecordsConsent: Bool
    public let consentVersion: String
    /// The `documentHash` that came with the text on screen. Nil only for terms nobody else can change.
    public let documentHash: String?
}

extension APIErrorCode {
    public static let esignConsentRequired: Self = "ESIGN_CONSENT_REQUIRED"
    public static let esignConsentOutdated: Self = "ESIGN_CONSENT_OUTDATED"
    public static let documentChanged: Self = "DOCUMENT_CHANGED"
    public static let documentHashRequired: Self = "DOCUMENT_HASH_REQUIRED"
}

/// The consent and the typed name of one signing form. Agreeing counts only for the version that was shown: when the
/// wording is read again and has changed, they agree again.
@MainActor
@Observable
public final class SignatureForm {
    /// After `ESIGN_CONSENT_OUTDATED`, once the new wording is on screen.
    public static let consentChangedText =
        "The consent to electronic records and signatures has changed. The new wording is shown below: read it and agree again before you sign."

    /// The server's limits on a typed name, counted in characters after runs of spaces become one.
    public static let nameLength = 2...120

    public private(set) var consent = Loadable<ESignConsent>.loading
    public var name = "" { didSet { if name != oldValue { nameProblem = nil } } }
    /// What is wrong with the name.
    public private(set) var nameProblem: String?
    /// The version they agreed to.
    private var agreedVersion: String?

    public typealias Fetch = @MainActor () async throws -> ESignConsent
    @ObservationIgnored private let fetch: Fetch

    public init(fetch: @escaping Fetch) { self.fetch = fetch }

    public convenience init(client: APIClient) {
        self.init { try await client.get("/api/v1/esign-consent") }
    }

    /// Ticked only for the wording on screen.
    public var agreesToConsent: Bool {
        get { agreedVersion != nil && agreedVersion == consent.value?.version }
        set { agreedVersion = newValue ? consent.value?.version : nil }
    }

    /// The name as it is sent: trimmed, with runs of spaces made one, as the server records it.
    public var signedName: String { name.split(whereSeparator: \.isWhitespace).joined(separator: " ") }

    public func loadIfNeeded() async {
        if consent.value == nil { await loadConsent() }
    }

    /// Reads the wording again, as after `ESIGN_CONSENT_OUTDATED`. A different version must be agreed to again.
    public func loadConsent() async {
        if consent.value == nil { consent = .loading }
        do {
            let latest = try await Task { try await fetch() }.value
            if latest.version != consent.value?.version { agreesToConsent = false }
            consent = .loaded(latest)
        } catch is CancellationError {
        } catch {
            if consent.value == nil { consent = .failed(message: error.userMessage) }
        }
    }

    /// The signature to send, or nil with the reason on the name or in `problem`.
    /// - Parameter documentHash: the version of the document on screen.
    public func request(documentHash: String?) -> Result<SigningRequest, SigningProblem> {
        let name = signedName
        guard Self.nameLength.contains(name.unicodeScalars.count) else {
            nameProblem = name.unicodeScalars.count < Self.nameLength.lowerBound
                ? "Type your full legal name to sign." : "Use at most \(Self.nameLength.upperBound) characters."
            return .failure(.name)
        }
        guard let version = consent.value?.version else { return .failure(.consentMissing) }
        guard agreesToConsent else { return .failure(.consentNotGiven) }
        return .success(SigningRequest(
            signedName: name, electronicRecordsConsent: true, consentVersion: version, documentHash: documentHash
        ))
    }

    /// The server refused the name.
    public func refuseName(_ message: String) { nameProblem = message }

    public enum SigningProblem: Error, Equatable, Sendable {
        case name
        /// The wording hasn't loaded.
        case consentMissing
        case consentNotGiven

        public var message: String? {
            switch self {
            case .name: nil // on the field
            case .consentMissing: "The electronic signature consent hasn't loaded, so you can't sign yet."
            case .consentNotGiven: "Agree to sign electronically before you sign."
            }
        }
    }
}
