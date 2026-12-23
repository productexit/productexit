import Foundation
import Observation
import ProductExitKit

/// How often a saved search emails new matches.
public enum AlertFrequency: String, ServerEnum {
    case instant, daily, weekly, off, unknown

    /// What can be chosen, in the website's order.
    public static let choices: [AlertFrequency] = [.instant, .daily, .weekly, .off]

    /// The website's words. Nil for a value this app doesn't know.
    public var label: String? {
        switch self {
        case .instant: "Instantly (Pro)"
        case .daily: "Daily digest"
        case .weekly: "Weekly digest"
        case .off: "No alerts"
        case .unknown: nil
        }
    }
}

/// The API's `SavedSearch`.
public struct SavedSearch: Decodable, Hashable, Sendable, Identifiable {
    public let id: String
    public let name: String
    public let query: SavedSearchQuery
    public let alertFrequency: AlertFrequency
    public let lastAlertedAt: Date?
    public let createdAt: Date
    /// Over the free limit: kept, but sending no alerts.
    public let paused: Bool

    /// The marketplace filter it stands for, to run in Browse.
    public var filter: ListingFilter { ListingFilter(saved: query) }

    /// Why it sends nothing, when it is paused.
    /// - Parameter limit: how many saved searches the free plan alerts on, from `FreeLimits`.
    public func pausedReason(limit: Int?) -> String? {
        guard paused else { return nil }
        let over = limit.map { "The free plan sends alerts for \($0) saved \($0 == 1 ? "search" : "searches"), and this one is over that" }
            ?? "This search is over the free plan's limit"
        return "Paused. \(over), so it sends no alerts. Delete an older one to start it again."
    }

    /// "Last alert 3 days ago", or that none has gone yet.
    public func lastAlert(locale: Locale = .current) -> String {
        guard let lastAlertedAt else { return "No alerts sent yet" }
        return "Last alert " + lastAlertedAt.formatted(.relative(presentation: .named).locale(locale))
    }
}

extension ListingFilter {
    /// The filter a saved search stands for: the inverse of `savedSearchQuery`, as the website's `fromSavedQuery`.
    /// What this app doesn't know is left out, but for categories and types, which it can still search by.
    public init(saved query: SavedSearchQuery) {
        self.init()
        text = query.q ?? ""
        categories = query.category ?? []
        assetTypes = query.assetType ?? []
        billingModels = (query.billingModel ?? []).compactMap(BillingModel.init(rawValue:)).filter { $0 != .unknown }
        stage = query.stage.flatMap(ListingStage.init(rawValue:)).flatMap { $0 == .unknown ? nil : $0 }
        format = query.listingType.flatMap(ListingFormat.init(rawValue:))
        minPrice = Self.whole(query.minPriceCents)
        maxPrice = Self.whole(query.maxPriceCents)
        currency = hasPriceBounds ? query.currency : nil
        revenueVerified = query.revenueVerified ?? false
        codeScanPassed = query.codeScanPassed ?? false
        maxChurn = query.maxChurnBps.map { Double($0) / 100 }
        minNrr = query.minNrrBps.map { Double($0) / 100 }
        minGrowth = query.minGrowthBps.map { Double($0) / 100 }
        minMargin = query.minMarginBps.map { Double($0) / 100 }
        techStack = query.techStack ?? []
    }

    /// Whole units, rounded as the website's `Math.round(cents / 100)`. Nil for none.
    private static func whole(_ cents: Int64?) -> Int64? {
        guard let cents, cents > 0 else { return nil }
        let whole = (cents + 50) / 100
        return whole > 0 ? whole : nil
    }

    /// A name for it as a saved search: "“crm” · Developer tools · Under $50,000 · Verified revenue", at most 100
    /// characters. "All listings" when nothing narrows it.
    public func searchName(categoryName: (String) -> String = CategoryName.label, locale: Locale = .current) -> String {
        var parts: [String] = []
        let trimmed = text.trimmingCharacters(in: .whitespacesAndNewlines)
        if !trimmed.isEmpty { parts.append("“\(trimmed)”") }
        parts += chips.filter { $0 != .sort }.map { label(for: $0, categoryName: categoryName, locale: locale) }
        let name = parts.joined(separator: " · ")
        guard !name.isEmpty else { return "All listings" }
        return String(String.UnicodeScalarView(name.unicodeScalars.prefix(SavedSearches.maxNameLength)))
    }
}

/// The saved searches' requests.
struct SavedSearchesAPI: Sendable {
    let client: APIClient

    private struct One: Decodable { let search: SavedSearch }

    func list() async throws -> [SavedSearch] {
        struct Answer: Decodable { let searches: [SavedSearch] }
        let answer: Answer = try await client.get("/api/v1/me/saved-searches")
        return answer.searches
    }

    struct New: Encodable, Sendable {
        let name: String
        let query: SavedSearchQuery
        let alertFrequency: AlertFrequency
    }

    func save(_ new: New) async throws -> SavedSearch {
        let answer: One = try await client.post("/api/v1/me/saved-searches", body: new)
        return answer.search
    }

    /// Nil fields stay as they are.
    struct Change: Encodable, Sendable {
        var name: String?
        var alertFrequency: AlertFrequency?
    }

    func update(_ id: String, _ change: Change) async throws -> SavedSearch {
        let answer: One = try await client.patch("/api/v1/me/saved-searches/\(id)", body: change)
        return answer.search
    }

    func delete(_ id: String) async throws { try await client.send(.delete, "/api/v1/me/saved-searches/\(id)") }
}

/// The person's saved searches. One for the whole app, so a search saved in Browse is in Saved; it starts afresh
/// whenever someone else signs in.
@MainActor
@Observable
public final class SavedSearches {
    /// The server's limit on a name.
    public nonisolated static let maxNameLength = 100

    public private(set) var state = Loadable<[SavedSearch]>.loading
    public private(set) var reloadError: String?
    /// Searches being deleted.
    public private(set) var working: Set<String> = []
    /// Why deleting each one failed. Clear it once they have seen it.
    public private(set) var problems: [String: String] = [:]
    public let limits: FreeLimits

    private var owner: String?
    @ObservationIgnored private var isStale = true
    @ObservationIgnored private var latest = 0
    @ObservationIgnored let session: SessionModel

    public init(session: SessionModel, limits: FreeLimits) {
        self.session = session
        self.limits = limits
        owner = session.user?.id
    }

    var api: SavedSearchesAPI { SavedSearchesAPI(client: session.client) }

    public func load() async {
        personChanged()
        guard let asked = owner else { return }
        latest += 1
        let mine = latest
        if state.value == nil { state = .loading }
        async let reading: Void = limits.load() // for the paused searches' reason
        do {
            let api = api
            let list = try await Task { try await api.list() }.value
            guard mine == latest, owner == asked else { return }
            state = .loaded(list)
            reloadError = nil
            isStale = false
        } catch is CancellationError {
        } catch {
            if mine == latest, owner == asked {
                if state.value == nil { state = .failed(message: error.userMessage) } else { reloadError = error.userMessage }
            }
        }
        await reading
    }

    /// Loads when one was saved or changed since, or nothing is shown yet.
    public func loadIfStale() async {
        personChanged()
        if isStale || state.value == nil { await load() }
    }

    /// - Returns: whether the server deleted it, for the person who asked.
    @discardableResult
    public func delete(_ search: SavedSearch) async -> Bool {
        personChanged()
        guard let asked = owner, !working.contains(search.id) else { return false }
        working.insert(search.id)
        problems[search.id] = nil
        defer { if owner == asked { working.remove(search.id) } }
        do {
            try await api.delete(search.id)
            guard owner == asked else { return false }
            if case .loaded(let list) = state { state = .loaded(list.filter { $0.id != search.id }) }
            isStale = true // the next one may have been paused
            return true
        } catch is CancellationError {
            return false
        } catch {
            guard owner == asked else { return false }
            if error.code == .notFound {
                // Already gone, from another device.
                if case .loaded(let list) = state { state = .loaded(list.filter { $0.id != search.id }) }
                return true
            }
            problems[search.id] = error.userMessage
            return false
        }
    }

    public func clearProblem(_ id: String) { problems[id] = nil }

    /// Forgets everything when someone else is signed in. Safe to call at any time.
    public func personChanged() {
        let now = session.user?.id
        guard now != owner else { return }
        owner = now
        state = .loading
        reloadError = nil
        working = []
        problems = [:]
        isStale = true
        latest += 1
    }

    /// Whose they are now, for a form that started for someone.
    var person: String? {
        personChanged()
        return owner
    }

    /// The form saved or changed one.
    func stored(_ search: SavedSearch, for person: String) {
        guard owner == person else { return }
        if case .loaded(var list) = state {
            if let index = list.firstIndex(where: { $0.id == search.id }) { list[index] = search } else { list.insert(search, at: 0) }
            state = .loaded(list)
        }
        isStale = true
    }
}

/// Saving a search, or renaming one and changing its alerts.
@MainActor
@Observable
public final class SavedSearchForm {
    public enum Field: Hashable, Sendable { case name, frequency }

    public var name: String
    public var frequency: AlertFrequency
    /// What is wrong, on its field.
    public private(set) var problems: [Field: String] = [:]
    /// A refusal that isn't about one field.
    public private(set) var notice: String?
    public private(set) var isWorking = false
    /// The search as the server stored it, once it has.
    public private(set) var saved: SavedSearch?

    /// Saving a new one, rather than changing one.
    public let isNew: Bool
    private let filter: ListingFilter?
    private let editing: SavedSearch?
    private let initialName: String
    private let initialFrequency: AlertFrequency
    @ObservationIgnored private let searches: SavedSearches
    @ObservationIgnored private let person: String?

    /// Saves what Browse is showing. Daily alerts to start with, as on the website.
    public init(new filter: ListingFilter, searches: SavedSearches, categoryName: (String) -> String = CategoryName.label) {
        var filter = filter
        filter.text = filter.text.trimmingCharacters(in: .whitespacesAndNewlines)
        self.filter = filter
        editing = nil
        isNew = true
        let name = filter.searchName(categoryName: categoryName)
        self.name = name
        frequency = .daily
        initialName = name
        initialFrequency = .daily
        self.searches = searches
        person = searches.person
    }

    public init(editing search: SavedSearch, searches: SavedSearches) {
        filter = nil
        editing = search
        isNew = false
        name = search.name
        frequency = search.alertFrequency
        initialName = search.name
        initialFrequency = search.alertFrequency
        self.searches = searches
        person = searches.person
    }

    /// Something typed or chosen would be lost by leaving.
    public var hasChanges: Bool { saved == nil && (name != initialName || frequency != initialFrequency) }

    private var trimmedName: String { name.trimmingCharacters(in: .whitespacesAndNewlines) }

    /// - Returns: whether the server stored it.
    public func save() async -> Bool {
        guard !isWorking, saved == nil else { return false }
        problems = [:]
        notice = nil
        let name = trimmedName
        if name.isEmpty {
            problems[.name] = "Enter a name."
        } else if name.unicodeScalars.count > SavedSearches.maxNameLength {
            problems[.name] = "Use at most \(SavedSearches.maxNameLength) characters."
        }
        if frequency == .unknown { problems[.frequency] = "Choose how often to be emailed." }
        guard problems.isEmpty else { return false }
        guard let person, searches.person == person else {
            notice = "Your sign-in changed. Close this and try again."
            return false
        }
        isWorking = true
        defer { isWorking = false }
        do {
            let api = searches.api
            let result: SavedSearch
            if let filter {
                result = try await api.save(.init(name: name, query: filter.savedSearchQuery, alertFrequency: frequency))
            } else if let editing {
                // Only what changed: the query stays exactly as the server has it.
                let change = SavedSearchesAPI.Change(
                    name: name == editing.name ? nil : name, alertFrequency: frequency == editing.alertFrequency ? nil : frequency
                )
                result = change.name == nil && change.alertFrequency == nil ? editing : try await api.update(editing.id, change)
            } else {
                return false
            }
            guard searches.person == person else { return false }
            saved = result
            searches.stored(result, for: person)
            return true
        } catch is CancellationError {
            return false
        } catch {
            await refused(error)
            return false
        }
    }

    /// The first field with a problem, for focus.
    public var firstProblem: Field? { [Field.name, .frequency].first { problems[$0] != nil } }

    private func refused(_ error: any Error) async {
        let message = error.userMessage
        if error.code == .membershipRequired {
            if frequency == .instant {
                problems[.frequency] = "\(ProMembership.required) Choose daily or weekly alerts."
            } else {
                await searches.limits.load()
                let limit = searches.limits.savedSearches.map { " The free plan keeps \($0) saved \($0 == 1 ? "search" : "searches")." } ?? ""
                notice = ProMembership.required + limit + " Delete one to save another."
            }
        } else if error.code == .validationFailed, message.hasPrefix("Name") {
            problems[.name] = message
        } else if error.code == .validationFailed, message.hasPrefix("Alerts") {
            problems[.frequency] = message
        } else if error.code == .notFound, !isNew {
            notice = "This search was deleted, perhaps on another device."
        } else if session.user == nil || error.code == .unauthorized {
            notice = "You've been signed out. Log in, then try again."
        } else {
            notice = message
        }
    }

    private var session: SessionModel { searches.session }
}

/// Where Browse and category pages offer to save a search, and what the button says, as on the website.
public enum SaveSearchOffer {
    /// "Your saved searches", once one is saved: Saved, at Searches.
    public static let savedSearches = AppLink.savedSearches

    /// Browse's button: "Save this search" once something narrows the results, "Get listing alerts" while nothing at
    /// all is for sale, and nil otherwise.
    /// - Parameter nothingListed: the unfiltered results came back empty.
    public static func browse(_ filter: ListingFilter, nothingListed: Bool) -> String? {
        if filter.isFiltered { return "Save this search" }
        return nothingListed ? "Get listing alerts" : nil
    }

    /// A category page's button, always there: "Alert me about Developer tools" while nothing in it is for sale.
    /// - Parameters:
    ///   - slug: the category, such as `developer_tools`.
    ///   - label: its name, such as "Developer tools".
    public static func category(slug: String, label: String, isEmpty: Bool) -> String {
        isEmpty ? "Alert me about \(categoryName(slug: slug, label: label))" : "Save this search"
    }

    /// "this category" for Other, whose name reads badly in a sentence, as on the website.
    public static func categoryName(slug: String, label: String) -> String {
        slug == "other" || label.isEmpty ? "this category" : label
    }
}
