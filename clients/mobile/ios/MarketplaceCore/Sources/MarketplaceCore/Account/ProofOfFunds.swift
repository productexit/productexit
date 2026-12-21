import CoreGraphics
import Foundation
import ImageIO
import Observation
import ProductExitKit
import UniformTypeIdentifiers

public enum ProofStatus: String, ServerEnum {
    case noProof = "none", pending, verified, rejected, expired, unknown
}

/// The API's `ProofState`: where the buyer's proof of funds stands. An admin reviews each statement and sets the tier.
public struct ProofState: Decodable, Hashable, Sendable {
    public let status: ProofStatus
    /// The current verified tier, even while a newer statement waits.
    public let tier: ProofTier
    public let rejectionReason: String
    public let expiresAt: Date?
    /// A statement is waiting for review.
    public let pending: Bool

    public init(status: ProofStatus, tier: ProofTier = .unset, rejectionReason: String = "", expiresAt: Date? = nil, pending: Bool = false) {
        self.status = status
        self.tier = tier
        self.rejectionReason = rejectionReason
        self.expiresAt = expiresAt
        self.pending = pending
    }

    /// On the row that opens it.
    public var label: String {
        switch status {
        case .noProof: "Not added"
        case .pending: "Being reviewed"
        case .verified: tier.label.isEmpty ? "Verified" : tier.label
        case .rejected: "Rejected"
        case .expired: "Expired"
        case .unknown: "Unknown"
        }
    }

    public struct Summary: Equatable, Sendable {
        public enum Tone: Sendable { case good, waiting, problem, plain }
        public let text: String
        public let tone: Tone
    }

    public var summary: Summary { summary() }

    /// What the website's proof panel says.
    public func summary(locale: Locale = .current, timeZone: TimeZone = .current) -> Summary {
        let tier = tier.label
        switch status {
        case .verified:
            let until = expiresAt.map {
                " until " + $0.formatted(Date.FormatStyle(date: .abbreviated, time: .omitted, locale: locale, timeZone: timeZone))
            } ?? ""
            let waiting = pending ? " A newer statement is waiting for review." : ""
            return Summary(text: "Verified at \(tier.isEmpty ? "your tier" : tier)\(until).\(waiting)", tone: .good)
        case .pending:
            return Summary(text: "Your statement is waiting for review.", tone: .waiting)
        case .rejected:
            let reason = rejectionReason.isEmpty ? "." : ": \(rejectionReason)"
            return Summary(text: "Rejected\(reason) Upload a new statement to try again.", tone: .problem)
        case .expired:
            return Summary(text: "Your \(tier.isEmpty ? "verified" : tier) proof of funds has expired. Upload a new statement.", tone: .problem)
        case .noProof:
            return Summary(text: "You haven't added proof of funds yet.", tone: .plain)
        case .unknown:
            return Summary(
                text: "This version of the app doesn't know how your proof of funds stands. Update the app, or look on the website.",
                tone: .plain
            )
        }
    }
}

/// Why a file can't be a statement.
public enum StatementProblem: Error, Equatable, Sendable {
    case tooLarge(bytes: Int)
    case empty
    case unsupported
    case unreadable

    public var message: String {
        switch self {
        case .tooLarge(let bytes): "This file is \(StatementFile.size(bytes)). A statement can be up to \(StatementFile.size(StatementFile.maxBytes))."
        case .empty: "That file is empty. Choose another one."
        case .unsupported: "Choose a PDF or a picture of your statement."
        case .unreadable: "That file couldn't be opened. If it's in iCloud, check your connection and try again."
        }
    }
}

/// A bank or brokerage statement, ready to send: a PDF or a picture the server takes, 10 MB at most.
public struct StatementFile: Equatable, Sendable {
    /// The server's limit.
    public static let maxBytes = 10 * 1024 * 1024
    /// A picture is made smaller, so a larger one may still be read.
    static let maxPictureBytes = 60 * 1024 * 1024

    public let name: String
    public let contentType: String
    public let data: Data

    /// "2.4 MB".
    public var size: String { Self.size(data.count) }

    /// In words, rounded up so that a file over a limit never reads as at it.
    public static func size(_ bytes: Int) -> String {
        let mebibyte = 1024 * 1024
        guard bytes >= mebibyte else { return "\(max(1, (bytes + 1023) / 1024)) KB" }
        let tenths = (bytes * 10 + mebibyte - 1) / mebibyte
        return tenths % 10 == 0 ? "\(tenths / 10) MB" : "\(tenths / 10).\(tenths % 10) MB"
    }

    /// PDFs, PNGs, GIFs and WebP pictures go as they are. Any other picture (a JPEG or HEIC photo, say) becomes a JPEG
    /// with nothing in it but the picture: where it was taken stays on the phone.
    public static func prepare(_ data: Data, name: String) -> Result<StatementFile, StatementProblem> {
        guard !data.isEmpty else { return .failure(.empty) }
        let name = cleaned(name)
        if let type = keptAsIs(data) {
            guard data.count <= maxBytes else { return .failure(.tooLarge(bytes: data.count)) }
            let ext = UTType(mimeType: type)?.preferredFilenameExtension ?? ""
            let named = (name as NSString).pathExtension.isEmpty && !ext.isEmpty ? "\(name).\(ext)" : name
            return .success(StatementFile(name: named, contentType: type, data: data))
        }
        guard let source = CGImageSourceCreateWithData(data as CFData, nil), CGImageSourceGetCount(source) > 0 else {
            return .failure(.unsupported)
        }
        guard let jpeg = jpeg(source) else { return .failure(.tooLarge(bytes: data.count)) }
        let stem = (name as NSString).deletingPathExtension
        return .success(StatementFile(name: (stem.isEmpty ? "statement" : stem) + ".jpg", contentType: "image/jpeg", data: jpeg))
    }

    /// The types the server sniffs for, other than JPEG.
    private static func keptAsIs(_ data: Data) -> String? {
        let bytes = [UInt8](data.prefix(12))
        func starts(_ prefix: [UInt8]) -> Bool { bytes.starts(with: prefix) }
        if starts(Array("%PDF-".utf8)) { return "application/pdf" }
        if starts([0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A]) { return "image/png" }
        if starts(Array("GIF87a".utf8)) || starts(Array("GIF89a".utf8)) { return "image/gif" }
        if bytes.count == 12, starts(Array("RIFF".utf8)), Array(bytes[8..<12]) == Array("WEBP".utf8) { return "image/webp" }
        return nil
    }

    /// Big enough to read a statement, small enough to send.
    private static func jpeg(_ source: CGImageSource) -> Data? {
        let options = [
            kCGImageSourceCreateThumbnailFromImageAlways: true, kCGImageSourceCreateThumbnailWithTransform: true,
            kCGImageSourceThumbnailMaxPixelSize: 4096,
        ] as CFDictionary
        guard let image = CGImageSourceCreateThumbnailAtIndex(source, 0, options) else { return nil }
        for quality in [0.85, 0.7, 0.5, 0.35] {
            let data = NSMutableData()
            guard let destination = CGImageDestinationCreateWithData(data, UTType.jpeg.identifier as CFString, 1, nil) else { return nil }
            CGImageDestinationAddImage(destination, image, [kCGImageDestinationLossyCompressionQuality: quality] as CFDictionary)
            guard CGImageDestinationFinalize(destination) else { return nil }
            if data.length <= maxBytes { return data as Data }
        }
        return nil
    }

    /// The file's own name, short enough for the form around it.
    private static func cleaned(_ name: String) -> String {
        let base = String((name as NSString).lastPathComponent.unicodeScalars.filter { $0.properties.generalCategory != .control })
        guard base.count > 100 else { return base.isEmpty ? "statement" : base }
        let ext = (base as NSString).pathExtension
        return String(base.prefix(90)) + (ext.isEmpty ? "" : "." + ext.prefix(8))
    }
}

/// Sends a statement for an admin to review. Sellers then see the tier, never the amount.
@MainActor
@Observable
public final class ProofOfFundsForm {
    /// Nil until read.
    public private(set) var proof: ProofState?
    /// Why reading where it stands failed.
    public private(set) var loadError: String?
    /// The statement to send.
    public private(set) var file: StatementFile?
    public private(set) var isOpening = false
    public private(set) var isWorking = false
    public private(set) var notice: String?
    /// The last statement chosen has been sent.
    public private(set) var isUploaded = false

    @ObservationIgnored private let session: SessionModel
    @ObservationIgnored private let api: BuyerAPI
    @ObservationIgnored private let userID: String?

    public init(session: SessionModel, proof: ProofState? = nil) {
        self.session = session
        self.proof = proof
        api = BuyerAPI(client: session.client)
        userID = session.user?.id
    }

    public func load() async {
        do {
            let latest = try await api.profile()
            guard session.user?.id == userID else { return }
            proof = latest.proof
            loadError = nil
        } catch is CancellationError {
        } catch {
            loadError = error.userMessage
        }
    }

    /// From the photo library or the camera.
    public func choose(data: Data, name: String) async {
        await open { StatementFile.prepare(data, name: name) }
    }

    /// From Files. Measured before it is read, so a large file isn't loaded only to be refused.
    public func choose(file url: URL) async {
        await open {
            let isScoped = url.startAccessingSecurityScopedResource()
            defer { if isScoped { url.stopAccessingSecurityScopedResource() } }
            guard let size = try? url.resourceValues(forKeys: [.fileSizeKey]).fileSize else { return .failure(.unreadable) }
            let isPicture = UTType(filenameExtension: url.pathExtension)?.conforms(to: .image) ?? false
            guard size <= (isPicture ? StatementFile.maxPictureBytes : StatementFile.maxBytes) else {
                return .failure(.tooLarge(bytes: size))
            }
            guard let data = try? Data(contentsOf: url) else { return .failure(.unreadable) }
            return StatementFile.prepare(data, name: url.lastPathComponent)
        }
    }

    /// When the picker itself couldn't hand the file over.
    public func couldNotOpen() {
        file = nil
        notice = StatementProblem.unreadable.message
    }

    public func upload() async -> Bool {
        guard !isWorking, let file else { return false }
        isWorking = true
        defer { isWorking = false }
        notice = nil
        let wasWaiting = proof?.pending
        do {
            guard let userID, session.user?.id == userID else { throw APIError.sessionChanged }
            let profile: BuyerProfile
            do {
                profile = try await api.upload(file)
            } catch where error.mayHaveWorked {
                // Only a statement that is waiting now, and wasn't before, can be this one.
                guard wasWaiting == false, let latest = try? await api.profile(), session.user?.id == userID, latest.proof.pending else {
                    throw error
                }
                profile = latest
            }
            proof = profile.proof
            self.file = nil
            isUploaded = true
            return true
        } catch is CancellationError {
        } catch {
            notice = error.userMessage
        }
        return false
    }

    /// Reads it away from the main thread: a photo can be large.
    private func open(_ read: @escaping @Sendable () -> Result<StatementFile, StatementProblem>) async {
        guard !isWorking else { return }
        isOpening = true
        defer { isOpening = false }
        notice = nil
        isUploaded = false
        switch await Task.detached(operation: read).value {
        case .success(let chosen): file = chosen
        case .failure(let problem):
            file = nil
            notice = problem.message
        }
    }
}
