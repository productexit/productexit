import Foundation
import Observation
import ProductExitKit

/// Which side of a conversation the person signed in is on.
public enum ConversationRole: String, ServerEnum {
    case buyer, seller, unknown
}

/// The other person in a conversation.
public struct ConversationParty: Decodable, Hashable, Sendable {
    public let id: String
    public let displayName: String
    /// A path on the API host. Empty when there is no photo.
    public let avatarUrl: String
}

/// The API's `ConversationSummary`: one row of the inbox, about one listing.
public struct ConversationSummary: Decodable, Hashable, Identifiable, Sendable {
    public let id: String
    public let listingId: String
    /// The server has already masked it when an NDA hides the name.
    public let listingName: String
    public let role: ConversationRole
    public let other: ConversationParty
    /// Markdown.
    public let lastMessage: String
    public let lastMessageAt: Date
    public let unreadCount: Int

    /// One line for the row: plain text, or what was sent when there was only a file.
    public var preview: String {
        let text = MessageMarkdown.preview(lastMessage)
        return text.isEmpty ? "Sent a file" : text
    }

    /// "About Invoicely · you are the buyer".
    public var about: String {
        switch role {
        case .buyer: "\(listingName) · you are the buyer"
        case .seller: "\(listingName) · you are the seller"
        case .unknown: listingName
        }
    }
}

/// What the server answers a sent message with.
public struct SentMessage: Decodable, Equatable, Sendable {
    public let conversationId: String
    public let messageId: String
}

/// The listing inquiry endpoints. Every one needs an account.
public struct MessagesAPI: Sendable {
    private let client: APIClient

    public init(client: APIClient) { self.client = client }

    /// Newest activity first.
    public func conversations() async throws -> [ConversationSummary] {
        struct Answer: Decodable { let conversations: [ConversationSummary] }
        let answer: Answer = try await client.get("/api/v1/me/conversations")
        return answer.conversations
    }

    /// How many conversations have unread messages.
    public func unreadCount() async throws -> Int {
        struct Answer: Decodable { let count: Int }
        let answer: Answer = try await client.get("/api/v1/me/conversations/unread")
        return answer.count
    }

    /// 404 for anyone who is not the buyer or the seller.
    public func conversation(_ id: String) async throws -> Conversation {
        struct Answer: Decodable { let conversation: Conversation }
        let answer: Answer = try await client.get("/api/v1/conversations/\(id)")
        return answer.conversation
    }

    public func markRead(_ id: String) async throws { try await client.send(.post, "/api/v1/conversations/\(id)/read") }

    /// Both are idempotent.
    public func like(_ messageID: String) async throws { try await client.send(.put, "/api/v1/messages/\(messageID)/like") }
    public func unlike(_ messageID: String) async throws { try await client.send(.delete, "/api/v1/messages/\(messageID)/like") }

    /// Reporting twice does nothing more.
    public func report(_ messageID: String, reason: ReportReason, details: String) async throws {
        struct Body: Encodable, Sendable {
            let reason: String
            let details: String
        }
        try await client.send(.post, "/api/v1/messages/\(messageID)/report", body: Body(reason: reason.rawValue, details: details))
    }

    /// A file's bytes. Only the two people in the conversation can have them.
    public func attachment(_ id: String) async throws -> Data { try await client.data(.get, "/api/v1/attachments/\(id)") }

    /// Sends a message: `body` and one `files` part per file, as the website does.
    /// - Parameter path: `MessageDestination.path`.
    func send(to path: String, body: String, files: [UploadFile]) async throws -> SentMessage {
        try await client.upload(path, fields: ["body": body], field: "files", files: files)
    }
}

/// Where a message goes.
public enum MessageDestination: Hashable, Sendable {
    /// A reply in a conversation.
    case conversation(String)
    /// A question to a listing's seller. It starts the buyer's conversation about it, or continues the one they have.
    case listing(String)

    var path: String {
        switch self {
        case .conversation(let id): "/api/v1/conversations/\(id)/messages"
        case .listing(let id): "/api/v1/listings/\(id)/conversations"
        }
    }
}

/// The inbox of the person signed in, and how many conversations have unread messages.
@MainActor
@Observable
public final class Conversations {
    /// Once someone else is signed in, it fails with `otherAccount` and shows nothing of the person it was for.
    public var state: Loadable<[ConversationSummary]> { isStillTheirs ? loaded : .failed(message: Self.otherAccount) }
    /// Why the list couldn't be read again, while an older one stays on screen.
    public var reloadError: String? { isStillTheirs ? lastReloadError : nil }
    /// Conversations with unread messages, for a badge. From the list once it has loaded, or from `loadUnreadCount`.
    public var unreadCount: Int { isStillTheirs ? count : 0 }

    /// What a screen made for one account says once another is signed in, or nobody is.
    public nonisolated static let otherAccount = "You're no longer signed in to the account these messages are for."

    private var loaded = Loadable<[ConversationSummary]>.loading
    private var lastReloadError: String?
    private var count = 0
    @ObservationIgnored private let session: SessionModel
    @ObservationIgnored private let api: MessagesAPI
    /// Whose inbox this is. Nothing is shown to anyone else.
    @ObservationIgnored private let userID: String?
    @ObservationIgnored private var latest = 0

    public init(session: SessionModel) {
        self.session = session
        api = MessagesAPI(client: session.client)
        userID = session.user?.id
    }

    public func load() async {
        guard isStillTheirs else { return }
        latest += 1
        let mine = latest
        if case .failed = loaded { loaded = .loading }
        do {
            // Its own task: changing `state` can remove the view whose `.task` or refresh this is, as in `Loader`.
            let list = try await Task { [api] in try await api.conversations() }.value
            guard mine == latest, isStillTheirs else { return }
            lastReloadError = nil
            loaded = .loaded(list)
            count = list.count { $0.unreadCount > 0 }
        } catch is CancellationError {
        } catch {
            guard mine == latest, isStillTheirs else { return }
            if loaded.value == nil { loaded = .failed(message: error.userMessage) } else { lastReloadError = error.userMessage }
        }
    }

    /// Only the count, for a badge on a screen that doesn't show the list. A failure keeps the last count.
    public func loadUnreadCount() async {
        guard isStillTheirs, let fresh = try? await api.unreadCount(), isStillTheirs else { return }
        count = fresh
    }

    /// A conversation was read on its own screen: its row and the count say so before the next load.
    public func markedRead(_ id: String) {
        guard isStillTheirs, var list = loaded.value, let index = list.firstIndex(where: { $0.id == id }), list[index].unreadCount > 0
        else { return }
        list[index] = list[index].read()
        loaded = .loaded(list)
        count = list.count { $0.unreadCount > 0 }
    }

    private var isStillTheirs: Bool { userID != nil && session.user?.id == userID }
}

extension ConversationSummary {
    func read() -> ConversationSummary {
        ConversationSummary(
            id: id, listingId: listingId, listingName: listingName, role: role, other: other, lastMessage: lastMessage,
            lastMessageAt: lastMessageAt, unreadCount: 0
        )
    }
}

extension Date {
    /// When a message was sent, as the inbox says it: "Today, 3:04 PM", "Yesterday", or the date.
    public func messageTime(now: Date = .now, calendar: Calendar = .current, locale: Locale = .current) -> String {
        if calendar.isDate(self, inSameDayAs: now) {
            return "Today, \(formatted(Date.FormatStyle(date: .omitted, time: .shortened, locale: locale, calendar: calendar, timeZone: calendar.timeZone)))"
        }
        if let yesterday = calendar.date(byAdding: .day, value: -1, to: now), calendar.isDate(self, inSameDayAs: yesterday) {
            return "Yesterday"
        }
        let sameYear = calendar.component(.year, from: self) == calendar.component(.year, from: now)
        var style = Date.FormatStyle(locale: locale, calendar: calendar, timeZone: calendar.timeZone).month(.abbreviated).day()
        if !sameYear { style = style.year() }
        return formatted(style)
    }
}
