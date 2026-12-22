import CryptoKit
import Foundation
import Observation
import ProductExitKit

// Signing a listing's NDA, and the buyer's own signed copies. The server decides who may sign and what the NDA hides;
// the listing says which, and is read again after signing.

/// `GET /listings/{id}/nda`: what the buyer is asked to sign.
public struct NDAAgreement: Decodable, Hashable, Sendable {
    public let kind: ListingDetail.NDA.Kind
    /// The whole built-in NDA, or for a custom one a sentence about the seller's PDF.
    public let text: String
    /// The custom PDF's file name. Empty for the built-in NDA.
    public let documentName: String
    public let sellerName: String
    /// The version shown, sent back with the signature.
    public let documentHash: String
}

/// `ExecutedDocument`: a PDF of something the user signed, with its signature certificate. Only their own copy.
public struct SignedDocument: Decodable, Hashable, Sendable, Identifiable {
    public let id: String
    public let kind: Kind
    public let title: String
    public let listingId: String
    public let role: OfferSide
    public let status: Status
    public let signedAt: Date
    public let filename: String
    public let sizeBytes: Int64
    /// False for signatures from before records were kept.
    public let auditRecorded: Bool

    public enum Kind: String, ServerEnum {
        case dealAgreement = "deal_agreement", loiAmendment = "loi_amendment", nda, sellerNote = "seller_note", earnout
        case unknown
    }

    /// The PDF is made in the background, usually within a minute.
    public enum Status: String, ServerEnum { case preparing, ready, unknown }
}

/// The NDA endpoints a buyer uses.
@MainActor
public struct NDAAPI {
    private let client: APIClient

    public init(client: APIClient) { self.client = client }

    func agreement(listingID: String) async throws -> NDAAgreement {
        let envelope: AgreementEnvelope = try await client.get("\(Self.listing(listingID))/nda")
        return envelope.agreement
    }

    /// The seller's own PDF, for a custom NDA.
    func document(listingID: String) async throws -> Data {
        try await client.data(.get, "\(Self.listing(listingID))/nda/document")
    }

    /// The answer is the listing as it now is; the page reads it again instead.
    func sign(listingID: String, _ request: SigningRequest) async throws {
        try await client.send(.post, "\(Self.listing(listingID))/nda/sign", body: request)
    }

    func signedDocuments() async throws -> [SignedDocument] {
        let envelope: DocumentsEnvelope = try await client.get("/api/v1/me/signed-documents")
        return envelope.documents
    }

    func signedDocument(id: String) async throws -> Data {
        try await client.data(.get, "/api/v1/signed-documents/\(id.lowercased())/file")
    }

    private static func listing(_ id: String) -> String { "/api/v1/listings/\(ListingRoute(id: id).ref)" }

    private struct AgreementEnvelope: Decodable { let agreement: NDAAgreement }
    private struct DocumentsEnvelope: Decodable { let documents: [SignedDocument] }
}

// MARK: What the NDA card offers

extension ListingSections.NDANotice {
    /// What the visitor can do about the NDA, from the server's state alone.
    public enum Action: Hashable, Sendable {
        /// Read and sign it.
        case sign
        /// Signed out: signing needs an account.
        case signIn
        /// The seller: the signed NDAs are reviewed in Studio, on the website for now.
        case reviewSigned
        /// Nothing: signed, decided, unlocked, their own listing, or the listing no longer takes signatures.
        case none

        public var title: String? {
            switch self {
            case .sign: "Review and sign the NDA"
            case .signIn: "Sign in to sign the NDA"
            case .reviewSigned: "Review signed NDAs"
            case .none: nil
            }
        }
    }

    static func action(_ nda: ListingDetail.NDA, viewer: ListingDetail.Viewer?, listingStatus: ListingStatus) -> Action {
        if viewer?.isSeller == true { return .reviewSigned }
        // The server refuses a signature once the listing has ended, and an unknown status may be one it refuses.
        guard listingStatus == .published || listingStatus == .underOffer else { return .none }
        guard let viewer else { return nda.unlocked ? .none : .signIn }
        guard !viewer.isSeller, !nda.unlocked, nda.status == .unsigned else { return .none }
        return .sign
    }

    /// They signed it, so their copy can be opened from the listing.
    static func showsSignedCopies(_ nda: ListingDetail.NDA, viewer: ListingDetail.Viewer?) -> Bool {
        guard let viewer, !viewer.isSeller else { return false }
        switch nda.status {
        case .pending, .approved, .declined: return true
        case .unsigned, .unknown: return false
        }
    }
}

// MARK: Signing

/// The NDA sheet: the agreement, the consent to sign electronically, and the typed name.
///
/// After `sign(name:)` succeeds, read the listing again: it says the request is with the seller.
@MainActor
@Observable
public final class NDAFlow {
    public enum State: Equatable, Sendable {
        case loading
        case loaded(NDAAgreement)
        case failed(message: String)
    }

    public static let documentChangedText = "This document changed since you opened it. Review it again before you sign."

    /// A custom NDA's PDF. Agreeing and signing wait for it to load and to be the version the agreement names.
    public enum Document: Equatable, Sendable {
        /// The built-in NDA: its text is the document.
        case notNeeded
        case loading
        case loaded(Data)
        case failed(message: String)
    }

    public let listingID: String
    public private(set) var state = State.loading
    public private(set) var document = Document.notNeeded
    public let signature: SignatureForm
    /// The document they were shown changed, so they read it and agree again.
    public private(set) var documentChanged = false
    /// What went wrong with the whole signature, in the server's words where it gave some.
    public private(set) var notice: String?
    /// Refused for what the seller asks of buyers (`BUYER_REQUIREMENTS_NOT_MET`, `IDENTITY_REQUIRED`): the server's
    /// words and what would fix it, in place of `notice`.
    public private(set) var requirements: Requirements?
    public private(set) var isWorking = false
    public private(set) var isSigned = false
    /// The version of the NDA they agreed to.
    private var agreedHash: String?

    @ObservationIgnored private let api: NDAAPI

    public init(listingID: String, client: APIClient) {
        self.listingID = listingID
        api = NDAAPI(client: client)
        signature = SignatureForm(client: client)
    }

    public var agreement: NDAAgreement? {
        if case .loaded(let agreement) = state { agreement } else { nil }
    }

    /// The whole NDA is on screen: the built-in text, or the custom PDF that matches the agreement.
    public var isShown: Bool {
        guard let agreement else { return false }
        switch agreement.kind {
        case .custom: if case .loaded = document { return true } else { return false }
        case .builtin, .unknown: return true
        }
    }

    /// "I've read this NDA and agree to its terms." Counts only for the version on screen, once it is all there.
    public var agreesToTerms: Bool {
        get { isShown && agreedHash != nil && agreedHash == agreement?.documentHash }
        set {
            agreedHash = newValue && isShown ? agreement?.documentHash : nil
            if newValue, agreedHash != nil { documentChanged = false }
        }
    }

    /// Closing would lose what they typed or ticked.
    public var hasEntries: Bool {
        !isSigned && (!signature.signedName.isEmpty || agreesToTerms || signature.agreesToConsent)
    }

    /// The agreement and the consent together.
    public func load() async {
        async let consent: Void = signature.loadIfNeeded()
        await loadAgreement()
        await loadDocument()
        await consent
    }

    /// Fetches a custom NDA's PDF and checks it is the version the agreement names (its SHA-256). If the seller
    /// replaced it in between, the agreement is read again, once, and they are told it changed.
    public func loadDocument() async {
        await loadDocument(rereadOnMismatch: true)
    }

    private func loadDocument(rereadOnMismatch: Bool) async {
        guard let agreement, agreement.kind == .custom else {
            document = .notNeeded
            return
        }
        document = .loading
        do {
            let data = try await Task { try await api.document(listingID: listingID) }.value
            let hash = SHA256.hash(data: data).map { String(format: "%02x", $0) }.joined()
            if hash.caseInsensitiveCompare(agreement.documentHash) == .orderedSame {
                document = .loaded(data)
            } else if rereadOnMismatch {
                documentChanged = true
                agreedHash = nil
                signature.agreesToConsent = false
                await loadAgreement()
                await loadDocument(rereadOnMismatch: false)
            } else {
                document = .failed(message: "The seller is changing their NDA. Try again in a moment.")
            }
        } catch is CancellationError {
        } catch {
            document = .failed(message: error.userMessage)
        }
    }

    /// - Returns: whether it was signed.
    public func sign(name: String) async -> Bool {
        guard !isWorking, !isSigned else { return isSigned }
        notice = nil
        requirements = nil
        signature.name = name
        guard let agreement else { return false }
        guard isShown else {
            notice = "The NDA hasn't loaded yet, so it can't be signed."
            return false
        }
        let request: SigningRequest
        switch signature.request(documentHash: agreement.documentHash) {
        case .success(let made): request = made
        case .failure(let problem):
            notice = problem.message
            return false
        }
        guard agreesToTerms else {
            notice = "Tick that you've read the NDA and agree to its terms."
            return false
        }
        isWorking = true
        defer { isWorking = false }
        do {
            try await api.sign(listingID: listingID, request)
            isSigned = true
        } catch is CancellationError {
        } catch {
            await refused(error)
        }
        return isSigned
    }

    private func refused(_ error: any Error) async {
        switch error.code {
        case .documentChanged, .documentHashRequired:
            // Show the NDA as it is now, and have them agree to it again.
            documentChanged = true
            agreedHash = nil
            signature.agreesToConsent = false
            await loadAgreement()
            await loadDocument(rereadOnMismatch: false)
        case .esignConsentOutdated:
            await signature.loadConsent()
            notice = SignatureForm.consentChangedText
        case .validationFailed:
            signature.refuseName(error.userMessage)
        default:
            if let requirements = Requirements(error: error) {
                self.requirements = requirements
            } else {
                // USER_BLOCKED, SANCTIONS_CHECK_FAILED, an ended listing, and the rest.
                notice = error.userMessage
            }
        }
    }

    private func loadAgreement() async {
        do {
            let latest = try await Task { try await api.agreement(listingID: listingID) }.value
            state = .loaded(latest)
        } catch is CancellationError {
        } catch {
            if agreement == nil {
                state = .failed(message: error.userMessage)
            } else {
                notice = "Couldn't load the NDA again. \(error.userMessage)"
            }
        }
    }
}

// MARK: Signed copies

/// The buyer's signed copy of a listing's NDA: a PDF with the signature certificate, made soon after signing.
@MainActor
@Observable
public final class SignedNDACopies {
    public private(set) var state = Loadable<[SignedDocument]>.loading
    /// How often to look again while a PDF is on its way.
    public static let preparingInterval = Duration.seconds(15)

    @ObservationIgnored private let api: NDAAPI
    @ObservationIgnored private let listingID: String

    public init(listingID: String, client: APIClient) {
        self.listingID = listingID.lowercased()
        api = NDAAPI(client: client)
    }

    /// A PDF is still being made.
    public var isPreparing: Bool { state.value?.contains { $0.status == .preparing } ?? false }

    public func load() async {
        do {
            let all = try await Task { try await api.signedDocuments() }.value
            state = .loaded(all.filter { $0.kind == .nda && $0.role == .buyer && $0.listingId.lowercased() == listingID })
        } catch is CancellationError {
        } catch {
            if state.value == nil { state = .failed(message: error.userMessage) }
        }
    }

    /// Their copy, as a protected temporary file. Remove it with `ProtectedFile.remove` when it closes.
    public func file(_ document: SignedDocument) async throws -> URL {
        let data = try await api.signedDocument(id: document.id)
        return try ProtectedFile.write(data, named: document.filename)
    }

    /// Such as "Signed Dec 21, 2026 · 48 KB".
    public static func detail(_ document: SignedDocument, locale: Locale = .current, timeZone: TimeZone = .current) -> String {
        var style = Date.FormatStyle(date: .abbreviated, time: .omitted, locale: locale)
        style.timeZone = timeZone
        var parts = ["Signed \(document.signedAt.formatted(style))"]
        switch document.status {
        case .ready:
            parts.append(ByteCountFormatter.string(fromByteCount: document.sizeBytes, countStyle: .file))
            if !document.auditRecorded { parts.append("no audit record (signed before records were kept)") }
        case .preparing: parts.append("Preparing the PDF…")
        case .unknown: break
        }
        return parts.joined(separator: " · ")
    }
}
