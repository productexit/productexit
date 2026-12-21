import Foundation
import Observation
import ProductExitKit

/// One message in a conversation.
public struct ChatMessage: Decodable, Hashable, Identifiable, Sendable {
    public let id: String
    public let senderId: String
    /// Markdown. "Removed by Product Exit" once staff removed it.
    public let body: String
    public let removed: Bool
    public let createdAt: Date
    public var likeCount: Int
    public var likedByMe: Bool
    public var reportedByMe: Bool
    public let attachments: [MessageAttachment]

    /// Which message is being reported, in a line: its words, or when it was sent and its files when it has no words.
    public var reportPreview: String {
        let words = MessageMarkdown.preview(body)
        guard words.isEmpty else { return words }
        let files = attachments.map(\.filename).joined(separator: ", ")
        return files.isEmpty ? "Sent \(createdAt.messageTime())" : "Sent \(createdAt.messageTime()): \(files)"
    }
}

/// The API's `Conversation`: a summary, its latest messages oldest first, and for the seller the buyer's card.
public struct Conversation: Decodable, Sendable {
    public internal(set) var summary: ConversationSummary
    public internal(set) var messages: [ChatMessage]
    /// The buyer, when the person signed in is the seller.
    public let buyer: BuyerSummary?
    /// Whether the person signed in blocked the other. Never whether the other blocked them.
    public let blockedByMe: Bool

    private enum Keys: String, CodingKey { case messages, buyer, blockedByMe }

    public init(from decoder: any Decoder) throws {
        summary = try ConversationSummary(from: decoder)
        let container = try decoder.container(keyedBy: Keys.self)
        messages = try container.decode([ChatMessage].self, forKey: .messages)
        buyer = try container.decodeIfPresent(BuyerSummary.self, forKey: .buyer)
        blockedByMe = try container.decode(Bool.self, forKey: .blockedByMe)
    }
}

public enum BuyerType: String, ServerEnum {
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

/// What a seller sees about a buyer. Never an email.
public struct BuyerSummary: Decodable, Hashable, Sendable {
    public let id: String
    public let displayName: String
    public let avatarUrl: String
    public let buyerType: BuyerType
    public let budgetMinCents: Int64?
    public let budgetMaxCents: Int64?
    public let currency: String
    public let identityVerified: Bool
    public let backgroundClear: Bool
    public let proofOfFunds: Bool
    public let proofTier: ProofTier
    public let memberSince: Date
    public let acquisitions: Int
    public let responseRateBps: Int?
    public let ratingAverage: Double?
    public let ratingCount: Int
    public let proBuyer: Bool
}

/// The words of the buyer card, as the website writes them.
public struct BuyerCardText: Sendable {
    public struct Check: Hashable, Sendable {
        public let text: String
        public let isMet: Bool
    }

    /// "Company · $50,000–$250,000 · member since 2024 · 2 completed acquisitions on Product Exit · 85% response rate".
    public let summary: String
    /// "4.5 (3 reviews)", or "No reviews yet".
    public let rating: String
    public let checks: [Check]

    /// - Parameter backgroundChecksOffered: the server's `backgroundChecks` setting. Without it, "No background check"
    ///   isn't said, since nobody could have one.
    public init(_ buyer: BuyerSummary, backgroundChecksOffered: Bool, locale: Locale = .current) {
        func money(_ cents: Int64) -> String { Money(cents: cents, currency: buyer.currency).formatted(trimZeroFraction: true, locale: locale) }
        let budget: String? = switch (buyer.budgetMinCents, buyer.budgetMaxCents) {
        case let (min?, max?): "\(money(min))–\(money(max))"
        case let (min?, nil): "From \(money(min))"
        case let (nil, max?): "Up to \(money(max))"
        case (nil, nil): nil
        }
        var calendar = Calendar(identifier: .gregorian)
        calendar.timeZone = TimeZone(identifier: "UTC")!
        let year = calendar.component(.year, from: buyer.memberSince)
        let deals = "\(buyer.acquisitions) completed \(buyer.acquisitions == 1 ? "acquisition" : "acquisitions") on Product Exit"
        let response = buyer.responseRateBps.map {
            "\((Double($0) / 10_000).formatted(.percent.precision(.fractionLength(0...1)).locale(locale))) response rate"
        } ?? "No replies yet"
        summary = [buyer.buyerType.label, budget, "member since \(year)", deals, response].compactMap { $0 }.joined(separator: " · ")

        if let average = buyer.ratingAverage, buyer.ratingCount > 0 {
            rating = "\(average.formatted(.number.precision(.fractionLength(1)).locale(locale))) "
                + "(\(buyer.ratingCount) \(buyer.ratingCount == 1 ? "review" : "reviews"))"
        } else {
            rating = "No reviews yet"
        }

        var checks = [Check(text: buyer.identityVerified ? "Identity verified" : "Identity not verified", isMet: buyer.identityVerified)]
        if buyer.backgroundClear || backgroundChecksOffered {
            checks.append(Check(text: buyer.backgroundClear ? "Background check clear" : "No background check", isMet: buyer.backgroundClear))
        }
        let tier = buyer.proofTier.label.map { " \($0)" } ?? ""
        checks.append(Check(text: buyer.proofOfFunds ? "Proof of funds\(tier)" : "No proof of funds", isMet: buyer.proofOfFunds))
        self.checks = checks
    }
}

/// One conversation: reading it, replying, liking and reporting messages. Shown, it is marked read.
@MainActor
@Observable
public final class MessageThread {
    public let id: String
    /// Once someone else is signed in, it fails with `Conversations.otherAccount` and shows nothing of the person it was for.
    public var state: Loadable<Conversation> { isStillTheirs ? loaded : .failed(message: Conversations.otherAccount) }
    /// Why it couldn't be read again, while the older one stays on screen.
    public var reloadError: String? { isStillTheirs ? lastReloadError : nil }
    private var loaded = Loadable<Conversation>.loading
    private var lastReloadError: String?
    /// Why a like didn't change.
    public var notice: String?
    /// Messages whose like is being changed.
    public private(set) var liking: Set<String> = []
    public private(set) var backgroundChecksOffered = false
    /// The reply being written. It outlives every reload.
    public let composer: Composer

    @ObservationIgnored private let session: SessionModel
    @ObservationIgnored private let api: MessagesAPI
    @ObservationIgnored private let userID: String?
    @ObservationIgnored private let onRead: @MainActor (String) -> Void
    @ObservationIgnored private var latest = 0
    @ObservationIgnored private var hasSettings = false

    /// - Parameter draft: a message that may not have arrived, to send from here if it didn't.
    /// - Parameter onRead: told when the server has marked it read, so the inbox can say so at once.
    public init(session: SessionModel, id: String, draft: Composer? = nil, onRead: @escaping @MainActor (String) -> Void = { _ in }) {
        self.session = session
        self.id = id
        self.onRead = onRead
        api = MessagesAPI(client: session.client)
        userID = session.user?.id
        composer = Composer(session: session, destination: .conversation(id))
        if let draft { composer.adopt(draft) }
    }

    public var conversation: Conversation? { state.value }

    /// Reads it, and marks it read when it has unread messages. Call it while it is on screen, and only then.
    public func load() async {
        guard isStillTheirs else { return }
        latest += 1
        let mine = latest
        if case .failed = loaded { loaded = .loading }
        do {
            let conversation = try await Task { [api, id] in try await api.conversation(id) }.value
            guard mine == latest, isStillTheirs else { return }
            lastReloadError = nil
            loaded = .loaded(conversation)
            if conversation.summary.unreadCount > 0 { await markRead() }
        } catch is CancellationError {
        } catch {
            guard mine == latest, isStillTheirs else { return }
            if loaded.value == nil {
                loaded = .failed(message: error.code == .notFound
                    ? "This conversation doesn't exist, or it isn't yours." : error.userMessage)
            } else {
                lastReloadError = error.userMessage
            }
        }
        if !hasSettings, conversation?.summary.role == .seller { await loadSettings() }
    }

    /// Sends the reply, then reads the conversation again so that it shows. A failure is on the composer.
    public func send() async -> Bool {
        guard conversation?.blockedByMe != true else { return false }
        let sent = await composer.send()
        await load() // also after a failure: it may have arrived
        return sent != nil
    }

    // MARK: Messages

    public func isMine(_ message: ChatMessage) -> Bool { message.senderId == session.user?.id }

    /// Only others' messages can be liked, and not once they were removed.
    public func canLike(_ message: ChatMessage) -> Bool { !isMine(message) && !message.removed }

    /// Others' messages, once each.
    public func canReport(_ message: ChatMessage) -> Bool { !isMine(message) && !message.removed && !message.reportedByMe }

    /// Likes it, or takes the like away.
    public func toggleLike(_ message: ChatMessage) async {
        guard canLike(message), isStillTheirs, !liking.contains(message.id) else { return }
        liking.insert(message.id)
        defer { liking.remove(message.id) }
        notice = nil
        let like = !message.likedByMe
        do {
            if like { try await api.like(message.id) } else { try await api.unlike(message.id) }
            guard isStillTheirs else { return }
            update(message.id) { shown in
                guard shown.likedByMe != like else { return }
                shown.likedByMe = like
                shown.likeCount = max(0, shown.likeCount + (like ? 1 : -1))
            }
        } catch is CancellationError {
        } catch {
            guard isStillTheirs else { return }
            notice = "\(like ? "Couldn't like it" : "Couldn't take the like away"). \(error.userMessage)"
        }
    }

    /// A form to report one message.
    public func reportForm(for message: ChatMessage) -> MessageReportForm {
        MessageReportForm(api: api, messageID: message.id) { [weak self] in
            self?.update(message.id) { $0.reportedByMe = true }
        }
    }

    // MARK: Blocking

    /// Instead of the composer, while they have blocked the other person.
    public var blockedLine: String? {
        guard let conversation, conversation.blockedByMe else { return nil }
        let name = conversation.summary.other.displayName
        return "You blocked \(name), so neither of you can send messages here. Unblock them to reply."
    }

    // MARK: Plumbing

    private func markRead() async {
        do {
            try await api.markRead(id)
            guard isStillTheirs, var conversation else { return }
            conversation = conversation.read()
            loaded = .loaded(conversation)
            onRead(id)
        } catch {
            // The next load tries again.
        }
    }

    private func loadSettings() async {
        struct Settings: Decodable { let backgroundChecks: Bool? }
        guard let settings = try? await session.client.get("/api/v1/settings", as: Settings.self) else { return }
        hasSettings = true
        backgroundChecksOffered = settings.backgroundChecks ?? false
    }

    private func update(_ messageID: String, _ change: (inout ChatMessage) -> Void) {
        guard var conversation, let index = conversation.messages.firstIndex(where: { $0.id == messageID }) else { return }
        change(&conversation.messages[index])
        loaded = .loaded(conversation)
    }

    private var isStillTheirs: Bool { userID != nil && session.user?.id == userID }
}

extension Conversation {
    fileprivate func read() -> Conversation {
        var copy = self
        copy.summary = summary.read()
        return copy
    }
}

/// Why a message is reported.
public enum ReportReason: String, CaseIterable, Identifiable, Sendable {
    case spam, harassment, scam, inappropriate, other

    public var id: Self { self }

    public var label: String {
        switch self {
        case .spam: "Spam or promotion"
        case .harassment: "Harassment or abuse"
        case .scam: "Scam or fraud"
        case .inappropriate: "Inappropriate content"
        case .other: "Something else"
        }
    }
}

/// Reporting one message to Product Exit.
@MainActor
@Observable
public final class MessageReportForm {
    public nonisolated static let maxDetails = 500

    public var reason: ReportReason? { didSet { reasonProblem = nil } }
    public var details = ""
    public private(set) var reasonProblem: String?
    /// Why it wasn't sent.
    public private(set) var problem: String?
    public private(set) var isWorking = false

    @ObservationIgnored private let api: MessagesAPI
    @ObservationIgnored private let messageID: String
    @ObservationIgnored private let reported: @MainActor () -> Void

    init(api: MessagesAPI, messageID: String, reported: @escaping @MainActor () -> Void) {
        self.api = api
        self.messageID = messageID
        self.reported = reported
    }

    public var hasChanges: Bool { reason != nil || !details.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty }

    public var detailsProblem: String? {
        details.unicodeScalars.count > Self.maxDetails ? "Details can be up to 500 characters." : nil
    }

    /// - Returns: whether the server has it.
    public func submit() async -> Bool {
        guard !isWorking else { return false }
        problem = nil
        guard let reason else {
            reasonProblem = "Choose a reason."
            return false
        }
        guard detailsProblem == nil else { return false }
        isWorking = true
        defer { isWorking = false }
        do {
            try await api.report(messageID, reason: reason, details: details.trimmingCharacters(in: .whitespacesAndNewlines))
            reported()
            return true
        } catch is CancellationError {
        } catch {
            problem = error.userMessage
        }
        return false
    }
}
