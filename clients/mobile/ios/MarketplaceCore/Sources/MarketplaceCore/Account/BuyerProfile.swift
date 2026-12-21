import Foundation
import Observation
import ProductExitKit

/// How someone buys.
public enum BuyerType: String, ServerEnum {
    /// Not chosen yet.
    case unset = ""
    case individual, company, fund, searchFund = "search_fund"
    case unknown

    /// What can be chosen, in the website's order.
    public static let choices: [BuyerType] = [.individual, .company, .fund, .searchFund]

    public var label: String {
        switch self {
        case .individual: "Individual"
        case .company: "Company"
        case .fund: "Fund"
        case .searchFund: "Search fund"
        case .unset: "Choose one"
        case .unknown: "Set on the website"
        }
    }
}

/// The categories and business models a buyer can say they buy, from the contract.
public enum BuyerChoices {
    public static let categories = [
        "agriculture", "construction", "developer_tools", "ecommerce", "education", "energy", "finance", "food_and_beverage",
        "government", "healthcare", "hospitality", "human_resources", "insurance", "legal", "logistics", "manufacturing",
        "marketing", "media", "nonprofit", "productivity", "professional_services", "real_estate", "retail", "security", "other",
    ]
    public static let businessModels = ["subscription", "usage_based", "seat_based"]

    /// "food_and_beverage" is "Food & beverage", as on the website.
    public static func label(category: String) -> String {
        let words = category.replacing("_and_", with: " & ").replacing("_", with: " ")
        return words.prefix(1).uppercased() + words.dropFirst()
    }

    public static func label(model: String) -> String {
        switch model {
        case "subscription": "Subscription"
        case "usage_based": "Usage-based"
        case "seat_based": "Seat-based"
        default: label(category: model)
        }
    }
}

/// The API's `BuyerProfile`, the owner's view. Budgets and MRR are always in US dollars.
public struct BuyerProfile: Decodable, Equatable, Sendable {
    /// False until they first save one.
    public let saved: Bool
    /// As the server sent it, so a type this version doesn't know goes back unchanged.
    public let buyerType: String
    public let companyName: String
    public let about: String
    public let budgetMinCents: Int64?
    public let budgetMaxCents: Int64?
    /// Kept as strings, so ones this version doesn't know go back unchanged.
    public let categories: [String]
    public let businessModels: [String]
    public let minMrrCents: Int64?
    public let maxMrrCents: Int64?
    public let acquisitionsCount: Int?
    public let linkedinUrl: String
    public let websiteUrl: String
    /// 0 to 100.
    public let completeness: Int
    /// Offers this buyer has proposed: the first-offer nudge goes once there is one.
    public let offerCount: Int
    public let proof: ProofState
    public let openToInvitations: Bool
}

/// The body of `PUT /api/v1/me/buyer-profile`: every documented field, since the server replaces the whole profile.
struct BuyerProfileUpdate: Encodable, Equatable, Sendable {
    var buyerType: String
    var companyName: String
    var about: String
    var budgetMinCents: Int64?
    var budgetMaxCents: Int64?
    let currency = "USD"
    var categories: [String]
    var businessModels: [String]
    var minMrrCents: Int64?
    var maxMrrCents: Int64?
    var acquisitionsCount: Int?
    var linkedinUrl: String
    var websiteUrl: String
    var openToInvitations: Bool

    init(_ profile: BuyerProfile) {
        buyerType = profile.buyerType
        companyName = profile.companyName
        about = profile.about
        budgetMinCents = profile.budgetMinCents
        budgetMaxCents = profile.budgetMaxCents
        categories = profile.categories
        businessModels = profile.businessModels
        minMrrCents = profile.minMrrCents
        maxMrrCents = profile.maxMrrCents
        acquisitionsCount = profile.acquisitionsCount
        linkedinUrl = profile.linkedinUrl
        websiteUrl = profile.websiteUrl
        openToInvitations = profile.openToInvitations
    }

    private enum CodingKeys: String, CodingKey {
        case buyerType, companyName, about, budgetMinCents, budgetMaxCents, currency, categories, businessModels
        case minMrrCents, maxMrrCents, acquisitionsCount, linkedinUrl, websiteUrl, openToInvitations
    }

    /// An empty amount is sent as null, not left out.
    func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: CodingKeys.self)
        try container.encode(buyerType, forKey: .buyerType)
        try container.encode(companyName, forKey: .companyName)
        try container.encode(about, forKey: .about)
        try container.encode(budgetMinCents, forKey: .budgetMinCents)
        try container.encode(budgetMaxCents, forKey: .budgetMaxCents)
        try container.encode(currency, forKey: .currency)
        try container.encode(categories, forKey: .categories)
        try container.encode(businessModels, forKey: .businessModels)
        try container.encode(minMrrCents, forKey: .minMrrCents)
        try container.encode(maxMrrCents, forKey: .maxMrrCents)
        try container.encode(acquisitionsCount, forKey: .acquisitionsCount)
        try container.encode(linkedinUrl, forKey: .linkedinUrl)
        try container.encode(websiteUrl, forKey: .websiteUrl)
        try container.encode(openToInvitations, forKey: .openToInvitations)
    }
}

/// `/api/v1/me/buyer-profile` and the proof of funds under it.
public struct BuyerAPI: Sendable {
    private let client: APIClient

    public init(client: APIClient) { self.client = client }

    private struct Answer: Decodable { let profile: BuyerProfile }

    /// Always a profile: before the first save it is empty.
    public func profile() async throws -> BuyerProfile {
        let answer: Answer = try await client.get("/api/v1/me/buyer-profile")
        return answer.profile
    }

    func save(_ update: BuyerProfileUpdate) async throws -> BuyerProfile {
        let answer: Answer = try await client.put("/api/v1/me/buyer-profile", body: update)
        return answer.profile
    }

    func upload(_ statement: StatementFile) async throws -> BuyerProfile {
        let file = UploadFile(name: statement.name, contentType: statement.contentType, data: statement.data)
        let answer: Answer = try await client.upload("/api/v1/me/proof-of-funds", field: "statement", files: [file])
        return answer.profile
    }
}

/// US dollars as typed, to and from cents, with no floating point on the way.
public enum DollarAmount {
    public enum Parsed: Equatable, Sendable {
        case empty
        case cents(Int64)
        case invalid
    }

    /// "$1,250,000", "250 000" or "10000.50". Grouping commas and spaces and a leading $ are ignored; at most two digits
    /// after the point.
    public static func parse(_ text: String) -> Parsed {
        var text = text.filter { $0 != "," && !$0.isWhitespace }
        guard !text.isEmpty else { return .empty }
        if text.hasPrefix("$") { text.removeFirst() }
        let parts = text.split(separator: ".", omittingEmptySubsequences: false)
        guard parts.count <= 2, let whole = parts.first, !whole.isEmpty, whole.allSatisfy(\.isASCIIDigit) else { return .invalid }
        let fraction = parts.count == 2 ? parts[1] : ""
        guard fraction.count <= 2, fraction.allSatisfy(\.isASCIIDigit), !(parts.count == 2 && fraction.isEmpty) else { return .invalid }
        guard let dollars = Int64(whole), let cents = Int64(fraction.padding(toLength: 2, withPad: "0", startingAt: 0)) else {
            return .invalid
        }
        let (scaled, overflow) = dollars.multipliedReportingOverflow(by: 100)
        let (total, overflowAgain) = scaled.addingReportingOverflow(cents)
        return overflow || overflowAgain ? .invalid : .cents(total)
    }

    /// "250,000", or "10,000.50" when there are cents. Empty for nil.
    public static func text(_ cents: Int64?) -> String {
        guard let cents else { return "" }
        let dollars = String(cents.magnitude / 100)
        var grouped = ""
        for (index, digit) in dollars.enumerated() {
            if index > 0, (dollars.count - index) % 3 == 0 { grouped.append(",") }
            grouped.append(digit)
        }
        let rest = cents.magnitude % 100
        return (cents < 0 ? "-" : "") + grouped + (rest == 0 ? "" : "." + (rest < 10 ? "0" : "") + String(rest))
    }

    static func cents(_ text: String) -> Int64? {
        if case .cents(let cents) = parse(text) { cents } else { nil }
    }
}

private extension Character {
    var isASCIIDigit: Bool { isASCII && isNumber }
}

/// What a buyer says about how they buy, which sellers see when they offer, bid or sign an NDA. Saved with one PUT of
/// the whole profile, so what they didn't change goes back as the server has it now.
@MainActor
@Observable
public final class BuyerProfileDraft {
    /// In the order they appear.
    public enum Field: CaseIterable, Sendable {
        case buyerType, companyName, about, budgetMin, budgetMax, minMrr, maxMrr, categories, businessModels, acquisitions
        case linkedin, website, openToInvitations
    }

    /// The server's own US-dollar ceiling for each amount.
    static let maxDollars: Int64 = 100_000_000

    public var buyerType: BuyerType {
        get { BuyerType(rawValue: buyerTypeValue) ?? .unknown }
        set { if newValue != .unknown { buyerTypeValue = newValue.rawValue } }
    }
    private var buyerTypeValue = "" { didSet { if buyerTypeValue != oldValue { changed(.buyerType) } } }
    public var companyName = "" { didSet { if companyName != oldValue { changed(.companyName) } } }
    public var about = "" { didSet { if about != oldValue { changed(.about) } } }
    public var budgetMin = "" { didSet { if budgetMin != oldValue { changed(.budgetMin) } } }
    public var budgetMax = "" { didSet { if budgetMax != oldValue { changed(.budgetMax) } } }
    public var minMrr = "" { didSet { if minMrr != oldValue { changed(.minMrr) } } }
    public var maxMrr = "" { didSet { if maxMrr != oldValue { changed(.maxMrr) } } }
    public private(set) var categories: [String] = [] { didSet { if categories != oldValue { changed(.categories) } } }
    public private(set) var businessModels: [String] = [] { didSet { if businessModels != oldValue { changed(.businessModels) } } }
    /// Whole number, as typed.
    public var acquisitions = "" { didSet { if acquisitions != oldValue { changed(.acquisitions) } } }
    public var linkedin = "" { didSet { if linkedin != oldValue { changed(.linkedin) } } }
    public var website = "" { didSet { if website != oldValue { changed(.website) } } }
    public var openToInvitations = true { didSet { if openToInvitations != oldValue { changed(.openToInvitations) } } }

    public private(set) var problems: [Field: String] = [:]
    public private(set) var notice: String?
    public private(set) var isWorking = false
    /// What is on screen is what the server has, since the last save.
    public private(set) var isSaved = false
    /// As the server last said.
    public private(set) var completeness: Int
    public private(set) var proof: ProofState

    @ObservationIgnored private let session: SessionModel
    @ObservationIgnored private let api: BuyerAPI
    @ObservationIgnored private let userID: String?
    /// What the server has, as far as this knows.
    private var original: BuyerProfileUpdate

    public init(session: SessionModel, profile: BuyerProfile) {
        self.session = session
        api = BuyerAPI(client: session.client)
        userID = session.user?.id
        original = BuyerProfileUpdate(profile)
        completeness = profile.completeness
        proof = profile.proof
        show(original, except: [])
        isSaved = false
    }

    /// On the row in Account.
    public static func label(_ profile: BuyerProfile) -> String {
        profile.saved ? "\(profile.completeness)% complete" : "Not set up"
    }

    public var hasChanges: Bool { !edited.isEmpty }
    /// The saved maximum budget, as the website says it. Nil when none is saved.
    public var budgetSellersSee: String? {
        original.budgetMaxCents.map {
            "Budget up to \(Money(cents: $0, currency: "USD").formatted(trimZeroFraction: true, locale: Locale(identifier: "en_US"))) is what sellers see."
        }
    }
    public var firstProblem: Field? { Field.allCases.first { problems[$0] != nil } }
    /// What VoiceOver says when a save fails.
    public var announcement: String? {
        guard let first = firstProblem, let problem = problems[first] else { return notice }
        return problems.count == 1 ? problem : "\(problems.count) things to fix. \(problem)"
    }

    public func toggle(category: String) {
        if categories.contains(category) { categories.removeAll { $0 == category } } else { categories.append(category) }
    }

    public func toggle(model: String) {
        if businessModels.contains(model) { businessModels.removeAll { $0 == model } } else { businessModels.append(model) }
    }

    /// Picks up what changed on the website, such as a reviewed statement. What they have begun to change here stays.
    public func load() async {
        guard !isWorking, let latest = try? await api.profile(), session.user?.id == userID else { return }
        rebase(onto: latest, keeping: edited)
    }

    /// - Returns: whether it was saved. If not, `problems` or `notice` says why.
    public func save() async -> Bool {
        guard !isWorking else { return false }
        isWorking = true
        defer { isWorking = false }
        notice = nil
        isSaved = false
        problems = check()
        guard problems.isEmpty else { return false }
        let edited = edited
        let typed = current
        do {
            // What they didn't change goes back as the server has it, which may be newer than here.
            guard let userID, session.user?.id == userID else { throw APIError.sessionChanged }
            var update = BuyerProfileUpdate(try await api.profile())
            for field in edited { take(field, from: typed, into: &update) }
            let saved: BuyerProfile
            do {
                saved = try await api.save(update)
            } catch where error.mayHaveWorked {
                guard let latest = try? await api.profile(), session.user?.id == userID, Self.same(BuyerProfileUpdate(latest), update) else {
                    throw error
                }
                saved = latest
            }
            // What they typed while it was saving stays.
            let typedSince = Set(Field.allCases.filter { differs($0, current, typed) })
            rebase(onto: saved, keeping: typedSince)
            isSaved = !hasChanges
            return true
        } catch is CancellationError {
            return false
        } catch {
            let message = error.userMessage
            if error.code == .validationFailed, let field = Self.field(forServerMessage: message) {
                problems[field] = message
            } else if error.code == "OBJECTIONABLE_CONTENT", let field = edited.filter({ $0 == .companyName || $0 == .about }).only {
                problems[field] = message // the server doesn't say which words it means
            } else {
                notice = message
            }
            return false
        }
    }

    // MARK: Checks

    /// The start of each message the server gives for one field (`service/buyer.go`), and that field.
    static let serverMessageFields: [(prefix: String, field: Field)] = [
        ("Choose whether you buy", .buyerType), ("Company name", .companyName), ("About", .about),
        ("Budget", .budgetMin), ("MRR", .minMrr), ("Acquisitions", .acquisitions),
        ("Use a LinkedIn link", .linkedin), ("Website", .website),
    ]

    static func field(forServerMessage message: String) -> Field? {
        serverMessageFields.first { message.hasPrefix($0.prefix) }?.field
    }

    private func check() -> [Field: String] {
        var problems: [Field: String] = [:]
        if buyerType == .unset { problems[.buyerType] = "Choose the kind of buyer you are." }
        if companyName.trimmed.unicodeScalars.count > 120 { problems[.companyName] = "Use at most 120 characters." }
        if about.trimmed.unicodeScalars.count > 2000 { problems[.about] = "Use at most 2,000 characters." }
        func amount(_ field: Field, _ text: String) -> Int64? {
            switch DollarAmount.parse(text) {
            case .empty: return nil
            case .invalid: problems[field] = "Enter an amount in US dollars, like 250,000."
            case .cents(let cents):
                guard cents <= Self.maxDollars * 100 else {
                    problems[field] = "The most is $\(DollarAmount.text(Self.maxDollars * 100))."
                    return nil
                }
                return cents
            }
            return nil
        }
        let budget = (amount(.budgetMin, budgetMin), amount(.budgetMax, budgetMax))
        if let low = budget.0, let high = budget.1, low > high {
            problems[.budgetMin] = "The minimum budget can't be higher than the maximum."
        }
        let mrr = (amount(.minMrr, minMrr), amount(.maxMrr, maxMrr))
        if let low = mrr.0, let high = mrr.1, low > high { problems[.minMrr] = "The minimum MRR can't be higher than the maximum." }
        let count = acquisitions.trimmed
        if !count.isEmpty, Int(count).map({ !(0...1000).contains($0) }) ?? true {
            problems[.acquisitions] = "Enter a whole number from 0 to 1,000."
        }
        return problems
    }

    // MARK: Plumbing

    /// What is on screen, as it would be sent. Only call once `check` has passed.
    private var current: BuyerProfileUpdate {
        var update = original
        update.buyerType = buyerTypeValue
        update.companyName = companyName.trimmed
        update.about = about.trimmed
        update.budgetMinCents = DollarAmount.cents(budgetMin)
        update.budgetMaxCents = DollarAmount.cents(budgetMax)
        update.minMrrCents = DollarAmount.cents(minMrr)
        update.maxMrrCents = DollarAmount.cents(maxMrr)
        update.categories = categories
        update.businessModels = businessModels
        update.acquisitionsCount = Int(acquisitions.trimmed)
        update.linkedinUrl = linkedin.trimmed
        update.websiteUrl = website.trimmed
        update.openToInvitations = openToInvitations
        return update
    }

    private var edited: Set<Field> {
        let current = current
        var edited = Set(Field.allCases.filter { differs($0, current, original) })
        // Typed but not an amount yet is a change too.
        for (field, text) in [(Field.budgetMin, budgetMin), (.budgetMax, budgetMax), (.minMrr, minMrr), (.maxMrr, maxMrr)]
        where DollarAmount.parse(text) == .invalid { edited.insert(field) }
        if !acquisitions.trimmed.isEmpty, Int(acquisitions.trimmed) == nil { edited.insert(.acquisitions) }
        return edited
    }

    private func differs(_ field: Field, _ one: BuyerProfileUpdate, _ other: BuyerProfileUpdate) -> Bool {
        switch field {
        case .buyerType: one.buyerType != other.buyerType
        case .companyName: one.companyName != other.companyName
        case .about: one.about != other.about
        case .budgetMin: one.budgetMinCents != other.budgetMinCents
        case .budgetMax: one.budgetMaxCents != other.budgetMaxCents
        case .minMrr: one.minMrrCents != other.minMrrCents
        case .maxMrr: one.maxMrrCents != other.maxMrrCents
        case .categories: Set(one.categories) != Set(other.categories)
        case .businessModels: Set(one.businessModels) != Set(other.businessModels)
        case .acquisitions: one.acquisitionsCount != other.acquisitionsCount
        case .linkedin: one.linkedinUrl != other.linkedinUrl
        case .website: one.websiteUrl != other.websiteUrl
        case .openToInvitations: one.openToInvitations != other.openToInvitations
        }
    }

    /// Whether the server holds what was sent, give or take the order of a list and how the server tidies a link
    /// (it adds `https://` and lower-cases the host).
    private static func same(_ one: BuyerProfileUpdate, _ other: BuyerProfileUpdate) -> Bool {
        func tidied(_ update: BuyerProfileUpdate) -> BuyerProfileUpdate {
            var update = update
            (update.categories, update.businessModels) = (update.categories.sorted(), update.businessModels.sorted())
            (update.linkedinUrl, update.websiteUrl) = (looseLink(update.linkedinUrl), looseLink(update.websiteUrl))
            return update
        }
        return tidied(one) == tidied(other)
    }

    static func looseLink(_ link: String) -> String {
        var link = link.trimmed.lowercased()
        for scheme in ["https://", "http://"] where link.hasPrefix(scheme) { link.removeFirst(scheme.count) }
        if let hash = link.firstIndex(of: "#") { link = String(link[..<hash]) }
        while link.hasSuffix("/") { link.removeLast() }
        return link
    }

    /// Their adds and removes, applied to the server's list as it is now, so what the website added meanwhile stays.
    private static func merged(server: [String], original: [String], mine: [String]) -> [String] {
        let removed = Set(original).subtracting(mine)
        let kept = server.filter { !removed.contains($0) }
        return kept + mine.filter { !original.contains($0) && !kept.contains($0) }
    }

    private func take(_ field: Field, from source: BuyerProfileUpdate, into update: inout BuyerProfileUpdate) {
        switch field {
        case .buyerType: update.buyerType = source.buyerType
        case .companyName: update.companyName = source.companyName
        case .about: update.about = source.about
        case .budgetMin: update.budgetMinCents = source.budgetMinCents
        case .budgetMax: update.budgetMaxCents = source.budgetMaxCents
        case .minMrr: update.minMrrCents = source.minMrrCents
        case .maxMrr: update.maxMrrCents = source.maxMrrCents
        case .categories: update.categories = Self.merged(server: update.categories, original: original.categories, mine: source.categories)
        case .businessModels:
            update.businessModels = Self.merged(server: update.businessModels, original: original.businessModels, mine: source.businessModels)
        case .acquisitions: update.acquisitionsCount = source.acquisitionsCount
        case .linkedin: update.linkedinUrl = source.linkedinUrl
        case .website: update.websiteUrl = source.websiteUrl
        case .openToInvitations: update.openToInvitations = source.openToInvitations
        }
    }

    /// Takes what the server has as the start. Fields in `keeping` stay as they are on screen.
    private func rebase(onto profile: BuyerProfile, keeping: Set<Field>) {
        original = BuyerProfileUpdate(profile)
        completeness = profile.completeness
        proof = profile.proof
        show(original, except: keeping)
    }

    private func show(_ profile: BuyerProfileUpdate, except kept: Set<Field>) {
        for field in Field.allCases where !kept.contains(field) {
            switch field {
            case .buyerType: buyerTypeValue = profile.buyerType
            case .companyName: companyName = profile.companyName
            case .about: about = profile.about
            case .budgetMin: budgetMin = DollarAmount.text(profile.budgetMinCents)
            case .budgetMax: budgetMax = DollarAmount.text(profile.budgetMaxCents)
            case .minMrr: minMrr = DollarAmount.text(profile.minMrrCents)
            case .maxMrr: maxMrr = DollarAmount.text(profile.maxMrrCents)
            case .categories: categories = profile.categories
            case .businessModels: businessModels = profile.businessModels
            case .acquisitions: acquisitions = profile.acquisitionsCount.map(String.init) ?? ""
            case .linkedin: linkedin = profile.linkedinUrl
            case .website: website = profile.websiteUrl
            case .openToInvitations: openToInvitations = profile.openToInvitations
            }
        }
    }

    private func changed(_ field: Field) {
        problems[field] = nil
        isSaved = false
    }
}

private extension Set {
    /// The one element, when there is exactly one.
    var only: Element? { count == 1 ? first : nil }
}
