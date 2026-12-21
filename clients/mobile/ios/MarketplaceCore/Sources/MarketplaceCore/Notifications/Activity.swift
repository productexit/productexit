import Foundation
import Observation
import ProductExitKit

/// One notification, as the website's bell shows it. In the app, the title and body are shown in full; a push only ever
/// carries a fixed title.
public struct ActivityItem: Decodable, Hashable, Identifiable, Sendable {
    public let id: String
    public let title: String
    public let body: String
    /// Relative to the site.
    public let link: String
    let readAt: Date?
    public let createdAt: Date

    public var isUnread: Bool { readAt == nil }
    /// Where it opens.
    public var destination: AppLink { AppLink(path: link) }

    func read(at date: Date) -> ActivityItem {
        ActivityItem(id: id, title: title, body: body, link: link, readAt: readAt ?? date, createdAt: createdAt)
    }
}

/// `/api/v1/me/notifications`. Every one needs an account.
public struct ActivityAPI: Sendable {
    public struct Page: Decodable, Sendable {
        public let notifications: [ActivityItem]
        /// Empty on the last page.
        public let nextCursor: String
    }

    private let client: APIClient

    public init(client: APIClient) { self.client = client }

    /// Newest first.
    public func page(cursor: String? = nil, limit: Int = 30) async throws -> Page {
        var query = [URLQueryItem(name: "limit", value: String(limit))]
        if let cursor, !cursor.isEmpty { query.append(URLQueryItem(name: "cursor", value: cursor)) }
        return try await client.get("/api/v1/me/notifications", query: query)
    }

    public func unreadCount() async throws -> Int {
        struct Answer: Decodable { let count: Int }
        let answer: Answer = try await client.get("/api/v1/me/notifications/unread-count")
        return answer.count
    }

    public func markRead(ids: [String]) async throws {
        struct Body: Encodable, Sendable { let ids: [String] }
        try await client.send(.post, "/api/v1/me/notifications/read", body: Body(ids: ids))
    }

    public func markAllRead() async throws {
        struct Body: Encodable, Sendable { let all = true }
        try await client.send(.post, "/api/v1/me/notifications/read", body: Body())
    }
}

/// The Inbox's Activity: notifications of the person signed in, in pages, read one at a time or all at once.
@MainActor
@Observable
public final class Activity {
    /// Once someone else is signed in, it fails with `Conversations.otherAccount` and shows nothing of the person it was for.
    public var state: Loadable<[ActivityItem]> { isStillTheirs ? loaded : .failed(message: Conversations.otherAccount) }
    /// Why the list couldn't be read again, while an older one stays on screen.
    public var reloadError: String? { isStillTheirs ? lastReloadError : nil }
    /// Why the next page didn't come.
    public var moreError: String? { isStillTheirs ? lastMoreError : nil }
    public var canLoadMore: Bool { isStillTheirs && !(cursor ?? "").isEmpty }
    public private(set) var isLoadingMore = false
    /// From the server: every unread notification, not only those loaded.
    public var unreadCount: Int { isStillTheirs ? count : 0 }
    /// Whether there is anything to mark read: the count, or a row on screen (the count may have failed or lag).
    public var hasUnread: Bool { unreadCount > 0 || (state.value?.contains(where: \.isUnread) ?? false) }

    private var loaded = Loadable<[ActivityItem]>.loading
    private var lastReloadError: String?
    private var lastMoreError: String?
    private var cursor: String?
    private var count = 0
    @ObservationIgnored private let session: SessionModel
    @ObservationIgnored private let api: ActivityAPI
    @ObservationIgnored private let userID: String?
    @ObservationIgnored private var latest = 0

    public init(session: SessionModel) {
        self.session = session
        api = ActivityAPI(client: session.client)
        userID = session.user?.id
    }

    /// The first page again, and the unread count.
    public func load() async {
        guard isStillTheirs else { return }
        latest += 1
        let mine = latest
        if case .failed = loaded { loaded = .loading }
        async let unread = try? await Task { [api] in try await api.unreadCount() }.value
        do {
            // Its own task: changing `state` can remove the view whose `.task` or refresh this is.
            let page = try await Task { [api] in try await api.page() }.value
            guard mine == latest, isStillTheirs else { return }
            lastReloadError = nil
            lastMoreError = nil
            loaded = .loaded(page.notifications)
            cursor = page.nextCursor
        } catch is CancellationError {
        } catch {
            guard mine == latest, isStillTheirs else { return }
            if loaded.value == nil { loaded = .failed(message: error.userMessage) } else { lastReloadError = error.userMessage }
        }
        if let fresh = await unread, mine == latest, isStillTheirs { count = fresh }
    }

    /// The next page, at the end of the list.
    public func loadMore() async {
        guard isStillTheirs, !isLoadingMore, let cursor, !cursor.isEmpty, let list = loaded.value else { return }
        isLoadingMore = true
        defer { isLoadingMore = false }
        let mine = latest
        do {
            let page = try await Task { [api] in try await api.page(cursor: cursor) }.value
            guard mine == latest, isStillTheirs else { return }
            let known = Set(list.map(\.id))
            loaded = .loaded(list + page.notifications.filter { !known.contains($0.id) })
            self.cursor = page.nextCursor
            lastMoreError = nil
        } catch is CancellationError {
        } catch {
            guard mine == latest, isStillTheirs else { return }
            lastMoreError = error.userMessage
        }
    }

    /// Marks it read, here at once and then on the server, and says where it opens. A failure to mark it is left to the
    /// next load to correct: opening it matters more.
    public func open(_ item: ActivityItem) async -> AppLink {
        guard isStillTheirs else { return .home }
        if item.isUnread {
            markedRead { $0.id == item.id }
            try? await api.markRead(ids: [item.id])
        }
        return item.destination
    }

    /// Nil when done, or what went wrong.
    public func markAllRead() async -> String? {
        guard isStillTheirs else { return Conversations.otherAccount }
        do {
            try await api.markAllRead()
            guard isStillTheirs else { return nil }
            markedRead { _ in true }
            count = 0
            return nil
        } catch {
            return error.userMessage
        }
    }

    private func markedRead(_ which: (ActivityItem) -> Bool) {
        guard var list = loaded.value else {
            count = max(0, count - 1)
            return
        }
        var changed = 0
        for index in list.indices where list[index].isUnread && which(list[index]) {
            list[index] = list[index].read(at: .now)
            changed += 1
        }
        loaded = .loaded(list)
        count = max(0, count - changed)
    }

    private var isStillTheirs: Bool { userID != nil && session.user?.id == userID }
}

/// The badges: conversations with unread messages (the Messages segment) and unread activity (the Activity segment).
/// The Inbox tab and the app's icon show `inbox`. For the life of the app: it follows whoever is signed in.
@MainActor
@Observable
public final class UnreadCounts {
    public var messages: Int { session.user?.id == countedFor ? messageCount : 0 }
    public var activity: Int { session.user?.id == countedFor ? activityCount : 0 }
    /// The larger count. A message is both an unread conversation and its notification, so one reads 1 and goes when
    /// the thread is read (which reads the notification too, on the server). It is never 0 while a conversation is
    /// unread, even when its notification was read on its own, marked with the rest or pruned. A message and an
    /// unrelated notification read 1 until one of them is read.
    public var inbox: Int { max(messages, activity) }

    private var messageCount = 0
    private var activityCount = 0
    private var countedFor: String?
    @ObservationIgnored private let session: SessionModel

    public init(session: SessionModel) { self.session = session }

    /// Both counts. A failure keeps the last one; an answer for someone who has left is dropped.
    public func load() async {
        guard let user = session.user?.id else { return }
        if countedFor != user {
            countedFor = user
            messageCount = 0
            activityCount = 0
        }
        let client = session.client
        async let messages = try? await MessagesAPI(client: client).unreadCount()
        async let activity = try? await ActivityAPI(client: client).unreadCount()
        let (newMessages, newActivity) = await (messages, activity)
        guard session.user?.id == user, countedFor == user else { return }
        if let newMessages { messageCount = newMessages }
        if let newActivity { activityCount = newActivity }
    }

    /// What a screen that has just loaded knows better.
    public func update(messages: Int? = nil, activity: Int? = nil) {
        guard let user = session.user?.id, user == countedFor else { return }
        if let messages { messageCount = messages }
        if let activity { activityCount = activity }
    }
}
