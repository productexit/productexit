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
        case .reports: "Listing reports and reminders"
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
        case .reports: "On Mondays, how each published listing did: views, watchers, inquiries and offers, and a tip. Also one reminder if you leave a draft unfinished."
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

    /// Why they couldn't be read again, while older ones stay on screen.
    public private(set) var reloadError: String?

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
    /// What the server has, as far as this knows.
    @ObservationIgnored private var saved: AccountSettings?
    /// What they changed and the server doesn't have yet.
    @ObservationIgnored private var changes: [PartialKeyPath<AccountSettings>: Change] = [:]
    /// Goes up with every load and every save.
    @ObservationIgnored private var latest = 0
    /// The newest load or save that is on screen. An answer to an older one is dropped; one to a newer one that was then
    /// cancelled is not missed.
    @ObservationIgnored private var settled = 0

    private struct Change {
        /// So that changing the same one again isn't taken for saved.
        let id = UUID()
        let apply: (inout AccountSettings) -> Void
    }

    /// Make one, for the life of the app.
    public init(session: SessionModel) {
        self.session = session
        api = AccountAPI(client: session.client)
    }

    /// Call when the person signed in changes.
    public func sessionChanged() async {
        guard session.user?.id != userID else { return }
        userID = session.user?.id
        settle()
        state = .loading
        saved = nil
        changes = [:]
        reloadError = nil
        clearMessages()
        if userID != nil { await load() }
    }

    /// For a new visit: the last one's "Saved" and what went wrong are old news.
    public func clearMessages() { (notice, isSaved) = (nil, false) }

    /// Reads them again. Also call it when the app comes back to the front: an email's unsubscribe link changes them too.
    public func load() async {
        guard let id = userID, !isSaving else { return }
        latest += 1
        let mine = latest
        if case .failed = state { state = .loading }
        do {
            let settings = try await api.settings()
            guard mine > settled else { return }
            settled = mine
            saved = settings
            reloadError = nil
            show() // with what they are changing just now
        } catch is CancellationError {
            return
        } catch {
            guard mine > settled else { return }
            if state.value == nil { state = .failed(message: error.userMessage) } else { reloadError = error.userMessage }
            return
        }
        if let currencies = try? await api.currencies(), id == userID { self.currencies = currencies }
    }

    /// Changes one of them and saves it.
    public func set<Value: Equatable>(_ setting: WritableKeyPath<AccountSettings, Value>, to value: Value) async {
        guard let shown = state.value, shown[keyPath: setting] != value else { return }
        changes[setting] = Change { $0[keyPath: setting] = value }
        show()
        clearMessages()
        guard !isSaving, let id = userID else { return } // the save in progress goes on to this one
        savingID = id
        defer { if savingID == id { savingID = nil } }
        while id == userID, !changes.isEmpty { await save(changes, of: id) }
    }

    // MARK: Plumbing

    /// Drops the answers of every load on its way.
    private func settle() {
        latest += 1
        settled = latest
    }

    /// Saving replaces all ten, so it starts from what the server has at that moment: they may have changed another one on
    /// the website or in an email since.
    private func save(_ sent: [PartialKeyPath<AccountSettings>: Change], of id: String) async {
        var answer: AccountSettings?
        var failure: (any Error)?
        do {
            let now = try await api.settings()
            guard id == userID else { return }
            guard id == session.user?.id else { return changes = [:] } // someone else's account by now
            let wanted = applying(sent, to: now)
            answer = now
            if wanted != now { answer = try await api.save(wanted) }
        } catch {
            failure = error
            // It may have been saved, and only the answer lost.
            if error.mayHaveWorked, let now = try? await api.settings() { answer = now }
        }
        guard id == userID else { return }
        settle() // a load on its way may tell of before this
        if let answer {
            saved = answer
            reloadError = nil
        }
        changes = changes.filter { sent[$0.key]?.id != $0.value.id }
        show()
        if let failure, answer.map({ applying(sent, to: $0) != $0 }) ?? true {
            isSaved = false
            if !(failure is CancellationError) {
                notice = "\(sent.count == 1 ? "That change wasn't" : "Your last changes weren't") saved. \(failure.userMessage)"
            }
        } else {
            isSaved = changes.isEmpty && notice == nil
        }
    }

    private func applying(_ changes: [PartialKeyPath<AccountSettings>: Change], to settings: AccountSettings) -> AccountSettings {
        var settings = settings
        for change in changes.values { change.apply(&settings) }
        return settings
    }

    private func show() {
        if let saved { state = .loaded(applying(changes, to: saved)) }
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
