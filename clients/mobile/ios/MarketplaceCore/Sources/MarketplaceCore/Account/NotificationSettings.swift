import Foundation
import Observation
import ProductExitKit

/// `/api/v1/me/settings`. Saving replaces them all, so every field is here, shown or not.
public struct AccountSettings: Codable, Equatable, Sendable {
    public var notifyOffers, notifyBids, notifyDeals, notifyMessages, notifyMarketing, notifyWatchlist, notifyReports, notifyDigest: Bool
    /// For the daily and weekly emails about saved searches.
    public var timezone: String
    /// A currency code. Empty for whatever suits the device.
    public var displayCurrency: String
}

/// The emails someone can turn off, as the website words them.
public enum EmailKind: CaseIterable, Identifiable, Sendable {
    case offers, bids, deals, messages, watchlist, reports, digest, marketing

    public var id: Self { self }

    public var setting: WritableKeyPath<AccountSettings, Bool> & Sendable {
        switch self {
        case .offers: \.notifyOffers
        case .bids: \.notifyBids
        case .deals: \.notifyDeals
        case .messages: \.notifyMessages
        case .watchlist: \.notifyWatchlist
        case .reports: \.notifyReports
        case .digest: \.notifyDigest
        case .marketing: \.notifyMarketing
        }
    }

    public var title: String {
        switch self {
        case .offers: "Offers"
        case .bids: "Bids"
        case .deals: "Deal progress"
        case .messages: "Messages"
        case .watchlist: "Watchlist and saved searches"
        case .reports: "Weekly listing report"
        case .digest: "Weekly digest"
        case .marketing: "Product updates"
        }
    }

    public var detail: String {
        switch self {
        case .offers: "When a buyer makes an offer on one of your listings."
        case .bids: "When someone bids on one of your auctions."
        case .deals: "Agreements to sign, funding, handover steps, inspection and completion."
        case .messages: "One email when you have unread messages, about 10 minutes after the first. Skipped if you read them first."
        case .watchlist: "Changes to listings you watch (at most one email an hour) and new listings that match your saved searches."
        case .reports: "On Mondays, how each published listing did: views, watchers, inquiries and offers, and a tip."
        case .digest: "On Mondays, the best new listings, recent sales and one guide."
        case .marketing: "News about new Product Exit features. Off unless you turn it on."
        }
    }
}

/// The settings of whoever is signed in, for the whole app. Each change saves at once, as in iOS Settings; one that
/// can't be saved goes back, so what is on screen is always what the server has.
@MainActor
@Observable
public final class NotificationSettings {
    public private(set) var state = Loadable<AccountSettings>.loading
    /// What prices can be shown in. Empty when that couldn't load.
    public private(set) var currencies: [String] = []
    public var isSaving: Bool { savingID != nil && savingID == userID }
    public private(set) var isSaved = false
    /// Why the last change went back.
    public private(set) var notice: String?

    /// What they chose to see prices in. Nil for whatever suits the device.
    public var displayCurrency: String? { state.value.flatMap { $0.displayCurrency.isEmpty ? nil : $0.displayCurrency } }
    /// Such as "7 of 8 on".
    public var summary: String? {
        state.value.map { settings in "\(EmailKind.allCases.count { settings[keyPath: $0.setting] }) of \(EmailKind.allCases.count) on" }
    }

    @ObservationIgnored private let session: SessionModel
    @ObservationIgnored private let api: AccountAPI
    private var userID: String?
    /// Whose change is on its way. The answer may come after they have gone.
    private var savingID: String?
    /// What the server has.
    @ObservationIgnored private var saved: AccountSettings?

    /// Make one, for the life of the app.
    public init(session: SessionModel) {
        self.session = session
        api = AccountAPI(client: session.client)
    }

    /// Call when the person signed in changes.
    public func sessionChanged() async {
        guard session.user?.id != userID else { return }
        userID = session.user?.id
        state = .loading
        saved = nil
        (notice, isSaved) = (nil, false)
        if userID != nil { await load() }
    }

    /// Reads them again. A failure shows only when there is nothing on screen yet.
    public func load() async {
        guard let id = userID, !isSaving else { return }
        if case .failed = state { state = .loading }
        do {
            async let supported = api.currencies()
            let settings = try await api.settings()
            let currencies = try? await supported
            guard id == userID else { return }
            if let currencies { self.currencies = currencies }
            guard !isSaving else { return }
            saved = settings
            state = .loaded(settings)
        } catch is CancellationError {
        } catch {
            if id == userID, state.value == nil { state = .failed(message: error.userMessage) }
        }
    }

    /// Changes one of them and saves it.
    public func set<Value: Equatable>(_ setting: WritableKeyPath<AccountSettings, Value>, to value: Value) async {
        guard var wanted = state.value, wanted[keyPath: setting] != value else { return }
        wanted[keyPath: setting] = value
        state = .loaded(wanted)
        (notice, isSaved) = (nil, false)
        guard !isSaving, let id = userID else { return } // the save in progress takes this one along
        savingID = id
        defer { if savingID == id { savingID = nil } }
        while id == userID, let wanted = state.value, wanted != saved {
            var answer: AccountSettings?
            var failure: (any Error)?
            do {
                answer = try await api.save(wanted)
            } catch {
                failure = error
                // It may have been saved, and only the answer lost.
                if error.mayHaveWorked { answer = try? await api.settings() }
            }
            guard id == userID else { return }
            if let answer { saved = answer }
            if let failure, answer != wanted {
                if !(failure is CancellationError) { notice = "That change wasn't saved. \(failure.userMessage)" }
                if let saved { state = .loaded(saved) }
                return
            }
            if state.value == wanted { // or they changed something else meanwhile
                if let saved { state = .loaded(saved) }
                isSaved = true
                return
            }
        }
    }
}

/// A time zone as the server knows it, such as "America/Denver".
public struct TimeZoneChoice: Hashable, Identifiable, Sendable {
    public let id: String
    public var name: String { id.replacing("_", with: " ").replacing("/", with: ", ") }

    public init(id: String) { self.id = id }

    public static let all = (["UTC"] + TimeZone.knownTimeZoneIdentifiers.filter { $0 != "GMT" }).map(Self.init)

    /// Those with a word that starts with each word of `text`.
    public static func matching(_ text: String) -> [Self] {
        let wanted = text.folding(options: [.caseInsensitive, .diacriticInsensitive], locale: nil).split(whereSeparator: \.isWhitespace)
        return all.filter { zone in
            let words = zone.name.lowercased().split { $0 == " " || $0 == "," }
            return wanted.allSatisfy { word in words.contains { $0.hasPrefix(word) } }
        }
    }
}
