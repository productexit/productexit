import Foundation
import Observation
import ProductExitKit

/// Someone's public profile: `GET /api/v1/profiles/{id}`. Never an email address or a background check report.
public struct PublicProfile: Decodable, Sendable, Identifiable {
    public let id: String
    let displayName: String
    let firstName: String
    let lastName: String
    public let headline: String
    public let about: String
    public let expertise: [String]
    /// Empty when there is no photo.
    public let avatarUrl: String
    public let backgroundClear: Bool
    public let identityVerified: Bool
    public let memberSince: Date
    /// Nil when they haven't saved a buyer profile.
    public let buyer: PublicBuyer?
    public let track: TrackRecord
    /// Up to 50, newest first.
    let reviews: [Review]

    /// Their full name, or the name they show when they gave none.
    public var name: String {
        let full = "\(firstName) \(lastName)".trimmingCharacters(in: .whitespaces)
        return full.isEmpty ? displayName : full
    }

    /// "Founder · member since 2024".
    public func subtitle(calendar: Calendar = .current) -> String {
        let since = "member since \(calendar.component(.year, from: memberSince))"
        return headline.isEmpty ? since : "\(headline) · \(since)"
    }
}

/// What someone looks for as a buyer.
public struct PublicBuyer: Decodable, Sendable {
    public enum Kind: String, ServerEnum {
        case none = "", individual, company, fund, searchFund = "search_fund", unknown

        public var label: String? {
            switch self {
            case .individual: "Individual"
            case .company: "Company"
            case .fund: "Fund"
            case .searchFund: "Search fund"
            case .none, .unknown: nil
            }
        }
    }

    /// The band of the funds they proved. Never an amount.
    public enum ProofTier: String, ServerEnum {
        case none = "", under50k = "under_50k", from50kTo250k = "50k_250k", from250kTo1m = "250k_1m", over1m = "1m_plus", unknown

        public var label: String? {
            switch self {
            case .under50k: "Under $50k"
            case .from50kTo250k: "$50k–$250k"
            case .from250kTo1m: "$250k–$1m"
            case .over1m: "$1m+"
            case .none, .unknown: nil
            }
        }
    }

    public let buyerType: Kind
    public let companyName: String
    public let about: String
    let budgetMinCents: Int64?
    let budgetMaxCents: Int64?
    public let currency: String
    let categories: [String]
    let businessModels: [String]
    public let linkedinUrl: String
    public let websiteUrl: String
    public let proofOfFunds: Bool
    public let proofTier: ProofTier

    /// "Fund · Acme Capital".
    public var kindLine: String { [buyerType.label, companyName.isEmpty ? nil : companyName].compactMap { $0 }.joined(separator: " · ") }

    /// "Budget $50,000–$250,000", "Budget from $50,000", or nil when they gave none.
    public func budget(locale: Locale = .current) -> String? {
        let money = { (cents: Int64) in Money(cents: cents, currency: currency).formatted(trimZeroFraction: true, locale: locale) }
        switch (budgetMinCents, budgetMaxCents) {
        case let (min?, max?): return "Budget \(money(min))–\(money(max))"
        case let (min?, nil): return "Budget from \(money(min))"
        case let (nil, max?): return "Budget up to \(money(max))"
        case (nil, nil): return nil
        }
    }

    public var categoryLabels: [String] { categories.map(PublicLabels.category) }

    /// "Subscription, Seat-based".
    public var businessModelsText: String? {
        businessModels.isEmpty ? nil : businessModels.map(PublicLabels.billingModel).joined(separator: ", ")
    }

    /// "Proof of funds $250k–$1m", or nil without verified funds.
    public var proofText: String? {
        guard proofOfFunds else { return nil }
        return ["Proof of funds", proofTier.label].compactMap { $0 }.joined(separator: " ")
    }

    /// Their LinkedIn and website, when they are web addresses.
    public var links: [(label: String, url: URL)] {
        [("LinkedIn", linkedinUrl), ("Website", websiteUrl)].compactMap { label, text in
            guard let url = URL(string: text), ["https", "http"].contains(url.scheme?.lowercased() ?? ""), url.host() != nil
            else { return nil }
            return (label, url)
        }
    }
}

public enum ReviewRole: String, ServerEnum { case buyer, seller, unknown }

/// Someone's history on Product Exit.
public struct TrackRecord: Decodable, Sendable {
    public struct Deal: Decodable, Hashable, Sendable {
        /// "a SaaS business in {category}" while its NDA hides the name.
        public let listingName: String
        public let role: ReviewRole
        public let completedAt: Date

        /// "Sold Acme", "Bought a SaaS business in analytics".
        public var line: String { "\(role == .seller ? "Sold" : "Bought") \(listingName)" }
    }

    public let dealsAsBuyer: Int
    public let dealsAsSeller: Int
    /// In US dollars, such as "$100k–$500k". Empty with no deals.
    let volumeBand: String
    public let ratingAverage: Double?
    public let ratingCount: Int
    let medianResponseSeconds: Int?
    public let recentDeals: [Deal]

    public var volume: String { volumeBand.isEmpty ? "None yet" : "\(volumeBand) total" }

    public var rating: String {
        guard let ratingAverage, ratingCount > 0 else { return "No reviews yet" }
        return "\(JSNumber.fixed(ratingAverage, digits: 1)) (\(ratingCount) \(ratingCount == 1 ? "review" : "reviews"))"
    }

    /// How many of five stars to fill, as the website rounds the average. Nil with no reviews.
    public var stars: Int? {
        guard let ratingAverage, ratingCount > 0 else { return nil }
        return min(5, max(0, JSNumber.round(ratingAverage)))
    }

    /// What VoiceOver says for the stars: "4.3 out of 5".
    public var starsLabel: String? {
        guard let ratingAverage, ratingCount > 0 else { return nil }
        return "\(JSNumber.fixed(ratingAverage, digits: 1)) out of 5"
    }

    public var responseTime: String {
        medianResponseSeconds.map { "\(PublicLabels.responseTime($0)) (median, 90 days)" } ?? "No data yet"
    }
}

/// A review of one side of a completed deal by the other.
public struct Review: Decodable, Hashable, Identifiable, Sendable {
    public struct Reply: Decodable, Hashable, Sendable {
        public let body: String
        public let createdAt: Date
    }

    public let id: String
    public let reviewerId: String
    public let reviewerName: String
    public let reviewerAvatarUrl: String
    public let reviewerRole: ReviewRole
    public let revieweeId: String
    public let rating: Int
    /// Only on reviews of a seller.
    public let accuracy: Int?
    public let communication: Int
    /// Only on reviews of a seller.
    public let handover: Int?
    public let body: String
    public let createdAt: Date
    /// Nil until published.
    public let publishedAt: Date?
    public let reply: Reply?
    /// Staff took it off the profile.
    let hidden: Bool
    /// "a SaaS business in {category}" while its NDA hides the name.
    public let listingName: String

    /// On a profile: published and not taken down. The server sends no others, and a stray one is never shown.
    public var isShown: Bool { publishedAt != nil && !hidden }

    /// "Buyer of Acme".
    public var context: String { "\(reviewerRole == .seller ? "Seller" : "Buyer") of \(listingName)" }

    public var date: Date { publishedAt ?? createdAt }

    /// The scores besides the overall rating, as "Communication 5/5".
    public var scores: [(label: String, value: String)] {
        [("Listing accuracy", accuracy), ("Communication", communication), ("Handover", handover)].compactMap { label, value in
            value.map { (label, "\($0)/5") }
        }
    }
}

/// What the person reviewed can do about a review: one public reply, or a report to staff.
public enum ReviewAnswerKind: Sendable {
    case reply, report

    public static let maxLength = 1000

    /// What is wrong with the text, by the server's rule: 1 to 1,000 characters once trimmed.
    public static func problem(with text: String) -> String? {
        let count = text.trimmingCharacters(in: .whitespacesAndNewlines).unicodeScalars.count
        if count == 0 { return "Write something first." }
        return count > maxLength ? "Use at most 1,000 characters." : nil
    }
}

enum PublicLabels {
    /// "food_and_beverage" is "Food & beverage".
    static func category(_ raw: String) -> String {
        let words = raw.replacing("_and_", with: " & ").replacing("_", with: " ")
        return words.prefix(1).uppercased() + words.dropFirst()
    }

    static func billingModel(_ raw: String) -> String {
        switch raw {
        case "subscription": "Subscription"
        case "usage_based": "Usage-based"
        case "seat_based": "Seat-based"
        default: category(raw)
        }
    }

    /// "under an hour", "about 3 hours", "about 2 days", rounded as the website rounds.
    static func responseTime(_ seconds: Int) -> String {
        if seconds < 3600 { return "under an hour" }
        let hours = (seconds + 1800) / 3600
        if hours < 24 { return "about \(hours) \(hours == 1 ? "hour" : "hours")" }
        let days = (hours + 12) / 24
        return "about \(days) \(days == 1 ? "day" : "days")"
    }
}

/// `GET /api/v1/profiles/{id}` and what the person reviewed can do with their reviews.
public struct ProfilesAPI: Sendable {
    public struct ReviewPage: Decodable, Sendable {
        let reviews: [Review]
        let nextCursor: String?
    }

    private let client: APIClient

    public init(client: APIClient) { self.client = client }

    public func profile(userID: String) async throws -> PublicProfile {
        struct Answer: Decodable { let profile: PublicProfile }
        let answer: Answer = try await client.get("/api/v1/profiles/\(PathSegment.escaped(userID))")
        return answer.profile
    }

    /// Newest first. Nil for the first page.
    public func reviews(userID: String, cursor: String?) async throws -> ReviewPage {
        var query = [URLQueryItem(name: "limit", value: "50")]
        if let cursor { query.append(URLQueryItem(name: "cursor", value: cursor)) }
        return try await client.get("/api/v1/profiles/\(PathSegment.escaped(userID))/reviews", query: query)
    }

    public func reply(reviewID: String, body: String) async throws -> Review {
        struct Body: Encodable, Sendable { let body: String }
        struct Answer: Decodable { let review: Review }
        let answer: Answer = try await client.post("/api/v1/reviews/\(PathSegment.escaped(reviewID))/reply", body: Body(body: body))
        return answer.review
    }

    public func report(reviewID: String, reason: String) async throws {
        struct Body: Encodable, Sendable { let reason: String }
        try await client.send(.post, "/api/v1/reviews/\(PathSegment.escaped(reviewID))/report", body: Body(reason: reason))
    }
}

/// One person's public profile, with every review there is to see, and, when it is theirs, a way to answer each.
/// Make one per person shown; it works signed out.
@MainActor
@Observable
public final class PublicProfileModel {
    public enum State {
        case loading
        case notFound
        case failed(message: String)
        case loaded(PublicProfile)
    }

    public struct AnswerKey: Hashable, Sendable {
        public let reviewID: String
        public let kind: ReviewAnswerKind

        public init(reviewID: String, kind: ReviewAnswerKind) {
            self.reviewID = reviewID
            self.kind = kind
        }
    }

    public private(set) var state = State.loading
    /// Why the profile couldn't be read again, while the older one stays on screen.
    public private(set) var reloadError: String?
    /// Every review loaded so far, newest first. Only ones that are published and not taken down.
    public private(set) var reviews: [Review] = []
    public private(set) var isLoadingMore = false
    /// Why more reviews couldn't load.
    public private(set) var moreError: String?
    /// What went wrong with a reply or a report, next to it.
    public private(set) var answerProblems: [AnswerKey: String] = [:]
    public private(set) var sending: Set<AnswerKey> = []
    /// Reviews they reported here.
    public private(set) var reported: Set<String> = []
    /// Whether the person signed in has blocked them, as far as is known: false signed out, or when the list couldn't load.
    public var isBlockedByMe: Bool { blockedBy != nil && blockedBy == session.user?.id }

    /// Whether it is known if the person signed in blocked them.
    public enum BlocksState: Equatable, Sendable {
        /// Signed out, or their own profile.
        case notNeeded
        case loading
        case known
        case failed(message: String)
    }

    public var blocks: BlocksState {
        guard let id = session.user?.id, id != userID else { return .notNeeded }
        return blocksFor == id ? blocksState : .loading
    }

    public let userID: String
    @ObservationIgnored private let session: SessionModel
    @ObservationIgnored private let api: ProfilesAPI
    /// Nil until more have been asked for; then where the next page starts, or nil at the end.
    @ObservationIgnored private var cursor: String??
    @ObservationIgnored private var latest = 0
    /// Who had blocked them when last asked, so that it never holds for the next person who signs in.
    private var blockedBy: String?
    private var blocksState = BlocksState.loading
    /// Whose `blocksState` it is.
    private var blocksFor: String?

    public init(session: SessionModel, userID: String) {
        self.session = session
        self.userID = userID
        api = ProfilesAPI(client: session.client)
    }

    public var profile: PublicProfile? {
        if case .loaded(let profile) = state { profile } else { nil }
    }

    /// The person signed in is the one shown.
    public var isMine: Bool { session.user?.id == userID }

    public var hasMoreReviews: Bool {
        guard let profile else { return false }
        switch cursor {
        case .none: return reviews.count < profile.track.ratingCount
        case .some(let next): return next != nil
        }
    }

    public func load() async {
        async let blocks: Void = loadBlocks()
        await loadProfile()
        await blocks
    }

    private func loadProfile() async {
        latest += 1
        let mine = latest
        if case .failed = state { state = .loading }
        if case .notFound = state { state = .loading }
        do {
            let profile = try await Task { [api, userID] in try await api.profile(userID: userID) }.value
            guard mine == latest else { return }
            reloadError = nil
            cursor = nil
            moreError = nil
            reviews = profile.reviews.filter(\.isShown)
            state = .loaded(profile)
        } catch is CancellationError {
        } catch {
            guard mine == latest else { return }
            if profile == nil {
                state = error.code == .notFound ? .notFound : .failed(message: error.userMessage)
            } else {
                reloadError = error.userMessage
            }
        }
    }

    /// The server has blocked (true) or unblocked them.
    public func blockChanged(_ isBlocked: Bool) {
        blockedBy = isBlocked ? session.user?.id : nil
        (blocksState, blocksFor) = (.known, session.user?.id)
    }

    /// For Try again, when `blocks` failed.
    public func retryBlocks() async { await loadBlocks() }

    /// Only the person signed in can have blocked anyone, and never themselves.
    private func loadBlocks() async {
        guard let askedID = session.user?.id, askedID != userID else { return }
        if blocksFor != askedID || blocksState != .known { (blocksState, blocksFor) = (.loading, askedID) }
        let client = session.client
        do {
            let people = try await Task(operation: { try await BlocksAPI(client: client).list() }).value
            guard session.user?.id == askedID else { return }
            blockedBy = people.contains { $0.id == userID } ? askedID : nil
            (blocksState, blocksFor) = (.known, askedID)
        } catch is CancellationError {
        } catch {
            guard session.user?.id == askedID else { return }
            (blocksState, blocksFor) = (.failed(message: "We couldn't check whether you blocked this person. \(error.userMessage)"), askedID)
        }
    }

    public func loadIfNeeded() async {
        if profile == nil { await load() }
    }

    /// The next page, without the reviews already shown.
    public func loadMoreReviews() async {
        guard hasMoreReviews, !isLoadingMore else { return }
        isLoadingMore = true
        defer { isLoadingMore = false }
        moreError = nil
        let generation = latest
        do {
            let page = try await Task { [api, userID, cursor] in try await api.reviews(userID: userID, cursor: cursor ?? nil) }.value
            guard generation == latest else { return }
            let known = Set(reviews.map(\.id))
            reviews += page.reviews.filter { $0.isShown && !known.contains($0.id) }
            cursor = .some(page.nextCursor)
        } catch is CancellationError {
        } catch {
            guard generation == latest else { return }
            moreError = "Couldn't load more reviews. \(error.userMessage)"
        }
    }

    // MARK: Answering a review

    /// Only the person reviewed, and only once it is published.
    public func canReport(_ review: Review) -> Bool { isMine && review.revieweeId == userID && review.isShown }

    /// Once only.
    public func canReply(_ review: Review) -> Bool { canReport(review) && review.reply == nil }

    /// Call when they change the text.
    public func edited(_ key: AnswerKey) { answerProblems[key] = nil }

    /// Posts their one public reply. On success the review shows it.
    /// - Returns: whether it was posted.
    public func reply(to review: Review, text: String) async -> Bool {
        let key = AnswerKey(reviewID: review.id, kind: .reply)
        guard canReply(review), let body = start(key, text: text) else { return false }
        defer { sending.remove(key) }
        let askedID = session.user?.id
        do {
            let updated = try await api.reply(reviewID: review.id, body: body)
            guard session.user?.id == askedID else { return false }
            if let index = reviews.firstIndex(where: { $0.id == review.id }) { reviews[index] = updated }
            return true
        } catch is CancellationError {
        } catch {
            guard session.user?.id == askedID else { return false }
            answerProblems[key] = error.userMessage
            // Already replied, perhaps by a try whose answer was lost: show the reply there is.
            if error.code == .conflict { await load() }
        }
        return false
    }

    /// Reports it to staff.
    /// - Returns: whether it was reported.
    public func report(_ review: Review, reason: String) async -> Bool {
        let key = AnswerKey(reviewID: review.id, kind: .report)
        guard canReport(review), !reported.contains(review.id), let reason = start(key, text: reason) else { return false }
        defer { sending.remove(key) }
        let askedID = session.user?.id
        do {
            try await api.report(reviewID: review.id, reason: reason)
            guard session.user?.id == askedID else { return false }
            reported.insert(review.id)
            return true
        } catch is CancellationError {
        } catch {
            guard session.user?.id == askedID else { return false }
            answerProblems[key] = error.userMessage
        }
        return false
    }

    /// The trimmed text to send, or nil with the reason in `answerProblems`.
    private func start(_ key: AnswerKey, text: String) -> String? {
        guard !sending.contains(key) else { return nil }
        if let problem = ReviewAnswerKind.problem(with: text) {
            answerProblems[key] = problem
            return nil
        }
        answerProblems[key] = nil
        sending.insert(key)
        return text.trimmingCharacters(in: .whitespacesAndNewlines)
    }
}
