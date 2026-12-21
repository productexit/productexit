import Foundation
import Observation
import ProductExitKit

/// Which listing to open: a full id, a short id (its first eight hex digits), or a website path such as
/// `/listings/invoicely-a1b2c3d4`. The server finds the listing by its short id; the slug is only for people.
public struct ListingRoute: Hashable, Sendable {
    /// What goes in `/api/v1/listings/{ref}`.
    public let ref: String
    /// The first eight hex digits of the listing's id.
    public let shortID: String

    /// Nil for anything that can't name a listing.
    public init?(_ idOrPath: String) {
        var text = Substring(idOrPath.trimmingCharacters(in: .whitespacesAndNewlines).lowercased())
        if let end = text.firstIndex(where: { $0 == "?" || $0 == "#" }) { text = text[..<end] }
        if text.hasPrefix("/listings/") { text = text.dropFirst("/listings/".count) }
        if text.hasSuffix("/") { text = text.dropLast() }
        let ref = String(text)
        if let id = UUID(uuidString: ref) {
            self.ref = id.uuidString.lowercased()
            shortID = String(self.ref.prefix(8))
            return
        }
        let hex = Set("0123456789abcdef")
        let allowed = hex.union("ghijklmnopqrstuvwxyz-")
        let short = ref.suffix(8)
        let slug = ref.dropLast(8)
        guard short.count == 8, short.allSatisfy(hex.contains), ref.allSatisfy(allowed.contains),
              slug.isEmpty || slug.hasSuffix("-"), ref.count <= 200
        else { return nil }
        self.ref = ref
        shortID = String(short)
    }

    public init(_ listing: Listing) {
        self.init(id: listing.id)
    }

    /// From an id the server sent.
    public init(id: String) {
        ref = id.lowercased()
        shortID = String(ref.prefix(8))
    }

    /// Whether `detail` is the listing this names.
    public func names(_ detail: ListingDetail) -> Bool { detail.id.lowercased().hasPrefix(shortID) }
}

/// A listing's own page and what can be done on it without an offer: `GET /api/v1/listings/{id}` is public.
@MainActor
public final class ListingDetailAPI {
    private let client: APIClient
    private let currencies: SupportedCurrencies

    public init(client: APIClient) {
        self.client = client
        currencies = SupportedCurrencies(client: client)
    }

    /// - Parameters:
    ///   - currency: the visitor's own, for an approximate price beside the real one. Left out if the server doesn't
    ///     convert to it.
    ///   - counted: a visit for the seller's analytics. Only the first load of a page is one: a refresh, or reading it
    ///     again after an action, is not.
    public func load(idOrPath: String, currency: String?, counted: Bool) async throws -> ListingDetail {
        guard let route = ListingRoute(idOrPath) else {
            throw APIError.response(.init(status: 404, code: .notFound, message: "Listing not found."))
        }
        var query: [URLQueryItem] = []
        if let currency = try await currencies.supported(currency) { query.append(URLQueryItem(name: "currency", value: currency)) }
        if !counted { query.append(URLQueryItem(name: "view", value: "0")) }
        let envelope: ListingDetailEnvelope = try await client.get("/api/v1/listings/\(route.ref)", query: query)
        return envelope.listing
    }

    /// `POST /listings/{id}/report`. One report per person per listing.
    public func report(listingID: String, reason: ListingReportReason, detail: String) async throws {
        try await client.send(.post, "/api/v1/listings/\(ListingRoute(id: listingID).ref)/report", body: ReportBody(reason: reason, detail: detail))
    }

    /// Every month of the listing's figures, as CSV. For Pro buyers and the seller.
    public func metricsCSV(listingID: String) async throws -> Data {
        try await client.data(.get, "/api/v1/listings/\(ListingRoute(id: listingID).ref)/metrics.csv")
    }

    private struct ReportBody: Encodable, Sendable {
        let reason: ListingReportReason
        let detail: String
    }
}

/// What the server converts prices to. Asked once; it refuses a request naming any other currency.
@MainActor
final class SupportedCurrencies {
    private let client: APIClient
    private var list: [String]?

    init(client: APIClient) { self.client = client }

    /// `wanted`, if the server converts to it.
    func supported(_ wanted: String?) async throws -> String? {
        guard let wanted else { return nil }
        if list == nil {
            do {
                let settings: Settings = try await client.get("/api/v1/settings")
                list = settings.supportedCurrencies
            } catch let error as APIError where !error.isNetwork {
                return nil // Converted prices are a nicety. Ask again next time.
            }
            // Without a connection the request itself would fail too, after a second timeout.
        }
        return list?.contains(wanted) == true ? wanted : nil
    }

    private struct Settings: Decodable {
        let supportedCurrencies: [String]
    }
}

// MARK: The page

/// One listing's page: the first load counts as a visit, and every later one doesn't.
///
/// Start it from `.task { await page.loadIfNeeded() }`, refresh from `.refreshable`, and call `reload()` after an
/// action changes the listing, so the page shows what the server now allows.
@MainActor
@Observable
public final class ListingPageModel {
    public enum State: Equatable, Sendable {
        case loading
        case loaded(ListingDetail)
        /// It isn't there for this visitor: removed, sold, not open to them yet, or never was. The server's words.
        case missing(message: String)
        case failed(message: String)
    }

    public typealias Fetch = @MainActor (_ counted: Bool) async throws -> ListingDetail

    public private(set) var state = State.loading
    /// Why a reload failed while the page stays on screen.
    public private(set) var reloadError: String?

    public var listing: ListingDetail? {
        if case .loaded(let listing) = state { listing } else { nil }
    }

    /// Said under the server's own message when a listing can't be opened.
    public static let missingExplanation = "It may have been sold or taken down, or be open only to some buyers until its public date."

    @ObservationIgnored private let fetch: Fetch
    @ObservationIgnored private var counted = false
    @ObservationIgnored private var latest = 0

    public init(fetch: @escaping Fetch) { self.fetch = fetch }

    /// Loads unless the page is already showing.
    public func loadIfNeeded() async {
        if listing == nil { await load() }
    }

    /// For pull to refresh, "Try again", a changed currency, and after an action.
    public func reload() async { await load() }

    /// Someone else signed in, or out: what they may see and do differs, so nothing of the last person's stays up.
    public func personChanged() async {
        state = .loading
        reloadError = nil
        await load()
    }

    private func load() async {
        latest += 1
        let mine = latest
        let counts = !counted
        do {
            // Its own task: SwiftUI cancels a refresh when the view that started it goes away.
            let listing = try await Task { try await fetch(counts) }.value
            guard mine == latest else { return }
            if counts { counted = true }
            reloadError = nil
            state = .loaded(listing)
        } catch is CancellationError {
        } catch {
            guard mine == latest else { return }
            if error.code == .notFound || (error as? APIError)?.status == 404 {
                // Gone while it was open, too: nothing it showed can be done any more.
                state = .missing(message: error.userMessage)
                reloadError = nil
            } else if listing != nil {
                reloadError = error.userMessage
            } else {
                state = .failed(message: error.userMessage)
            }
        }
    }
}

// MARK: Reporting

public enum ListingReportReason: String, ServerEnum, CaseIterable {
    case misleading, scam, prohibited, ip, other, unknown

    public static var allCases: [ListingReportReason] { [.misleading, .scam, .prohibited, .ip, .other] }

    public var label: String {
        switch self {
        case .misleading: "Misleading"
        case .scam: "Scam"
        case .prohibited: "Prohibited business"
        case .ip: "IP infringement"
        case .other, .unknown: "Other"
        }
    }
}

/// "Report this listing": a flag for Product Exit's staff.
@MainActor
@Observable
public final class ListingReportForm {
    public static let maxDetail = 2000

    public var reason = ListingReportReason.misleading
    public var detail = "" { didSet { if detail != oldValue { problem = nil } } }
    /// What is wrong with the details.
    public private(set) var problem: String?
    /// What went wrong with the whole report.
    public private(set) var notice: String?
    public private(set) var isWorking = false
    public private(set) var isSent = false

    public typealias Send = @MainActor (_ reason: ListingReportReason, _ detail: String) async throws -> Void
    @ObservationIgnored private let send: Send

    public init(send: @escaping Send) { self.send = send }

    public convenience init(api: ListingDetailAPI, listingID: String) {
        self.init { try await api.report(listingID: listingID, reason: $0, detail: $1) }
    }

    /// Closing would lose what they wrote.
    public var hasEntries: Bool { !isSent && !detail.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty }

    /// - Returns: whether it was sent.
    public func submit() async -> Bool {
        guard !isWorking, !isSent else { return isSent }
        notice = nil
        let text = detail.trimmingCharacters(in: .whitespacesAndNewlines)
        // The server counts Unicode scalars.
        guard text.unicodeScalars.count <= Self.maxDetail else {
            problem = "Use at most \(Self.maxDetail.formatted()) characters."
            return false
        }
        isWorking = true
        defer { isWorking = false }
        do {
            try await send(reason, text)
            isSent = true
        } catch is CancellationError {
        } catch {
            switch error.code {
            case .conflict: notice = "You've already reported this listing."
            case .validationFailed: problem = error.userMessage
            default: notice = error.userMessage
            }
        }
        return isSent
    }
}

// MARK: Exporting figures

/// Downloads a listing's monthly figures as a CSV file, to share or save.
@MainActor
@Observable
public final class MetricsExport {
    public private(set) var isWorking = false
    public private(set) var problem: String?
    /// The file, once it is ready.
    public private(set) var file: URL?

    public typealias Fetch = @MainActor () async throws -> Data
    @ObservationIgnored private let fetch: Fetch
    @ObservationIgnored private let fileName: String

    /// - Parameter fileName: such as "briefwell-20000104-metrics.csv".
    public init(fileName: String, fetch: @escaping Fetch) {
        self.fileName = fileName
        self.fetch = fetch
    }

    public convenience init(api: ListingDetailAPI, listing: ListingDetail) {
        let name = listing.path.split(separator: "/").last.map(String.init) ?? "listing"
        self.init(fileName: "\(name)-metrics.csv") { try await api.metricsCSV(listingID: listing.id) }
    }

    public func run() async {
        guard !isWorking else { return }
        isWorking = true
        defer { isWorking = false }
        problem = nil
        do {
            let data = try await fetch()
            let folder = FileManager.default.temporaryDirectory.appending(path: UUID().uuidString, directoryHint: .isDirectory)
            try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
            let url = folder.appending(path: fileName)
            try data.write(to: url, options: [.atomic, .completeFileProtection])
            file = url
        } catch is CancellationError {
        } catch {
            problem = switch error.code {
            case .membershipRequired: "This needs a Pro membership."
            default: error is APIError ? error.userMessage : "Couldn't save the file. Try again."
            }
        }
    }

    /// They shared or closed it: the copy goes.
    public func finished() {
        if let file { try? FileManager.default.removeItem(at: file.deletingLastPathComponent()) }
        file = nil
    }
}
