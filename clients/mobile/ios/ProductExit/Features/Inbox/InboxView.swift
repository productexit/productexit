import MarketplaceCore
import ProductExitKit
import SwiftUI

/// What the Inbox shows: conversations, and notifications (as the website's bell has them).
enum InboxSegment: String, CaseIterable, Identifiable {
    case messages = "Messages"
    case activity = "Activity"

    var id: Self { self }
}

/// Messages about listings, and activity, newest first. Needs an account.
struct InboxView: View {
    /// For the listing pages a conversation opens.
    let settings: NotificationSettings
    @Environment(SessionModel.self) private var session
    @State private var path = NavigationPath()

    var body: some View {
        NavigationStack(path: $path) {
            SignedInContent(title: "Inbox", prompt: "Sign in to see your messages and activity.", systemImage: "tray") { _ in
                InboxContent(session: session, settings: settings, path: $path)
            }
            .tabHeader()
            .navigationTitle("Inbox") // for the back button
        }
    }
}

private struct InboxContent: View {
    let settings: NotificationSettings
    @Binding var path: NavigationPath
    @State private var conversations: Conversations
    @State private var activity: Activity
    @State private var segment = InboxSegment.messages
    @State private var listing: ListingRoute?
    @State private var publicPage: PublicPage?
    @Environment(\.scenePhase) private var scenePhase
    @Environment(SessionModel.self) private var session
    @Environment(AppNavigation.self) private var navigator
    @Environment(UnreadCounts.self) private var counts

    init(session: SessionModel, settings: NotificationSettings, path: Binding<NavigationPath>) {
        self.settings = settings
        _path = path
        _conversations = State(initialValue: Conversations(session: session))
        _activity = State(initialValue: Activity(session: session))
    }

    var body: some View {
        VStack(spacing: 0) {
            Picker("Show", selection: $segment) {
                ForEach(InboxSegment.allCases) { Text(label($0)).tag($0) }
            }
            .pickerStyle(.segmented)
            .padding(.horizontal, 20)
            .padding(.vertical, 8)
            if let error = segment == .messages ? conversations.reloadError : activity.reloadError {
                ProblemText("This may be out of date. \(error)")
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .padding(.horizontal, 20)
                    .padding(.bottom, 8)
            }
            switch segment {
            case .messages: messages
            case .activity:
                ActivityView(activity: activity) { item in
                    Task { navigator.open(await activity.open(item), from: .inbox) }
                }
            }
        }
        .background(Color.pePage.ignoresSafeArea())
        .threadDestination(settings: settings) { id in
            conversations.markedRead(id)
            Task { await counts.load() } // reading it read its notification too
        }
        .navigationDestination(item: $listing) {
            ListingPage(route: $0, api: ListingDetailAPI(client: session.client), settings: settings)
        }
        .navigationDestination(item: $publicPage) { PublicPageView(page: $0) }
        .onAppear { AttachmentFile.removeAll() } // any left from a thread closed in a hurry
        .task(id: TaskKey(phase: scenePhase, segment: segment)) {
            // Only while it is on screen and the app is in front.
            guard scenePhase == .active else { return }
            while !Task.isCancelled {
                switch segment {
                case .messages: await conversations.load()
                case .activity: await activity.load()
                }
                try? await Task.sleep(for: .seconds(20))
            }
        }
        .onChange(of: conversations.unreadCount) { counts.update(messages: conversations.unreadCount) }
        .onChange(of: activity.unreadCount) { counts.update(activity: activity.unreadCount) }
        // A notification, push or link that opens here.
        .onChange(of: navigator.request, initial: true) {
            switch navigator.take(.inbox) {
            case .thread(let id):
                segment = .messages
                path = NavigationPath()
                path.append(ThreadRoute(id: id))
            case .inbox:
                segment = .messages
                path = NavigationPath()
            case .listing(let route): listing = route
            case .profile(let userID): publicPage = .profile(userID: userID)
            case .page(let page): publicPage = page
            default: break
            }
        }
    }

    private struct TaskKey: Equatable {
        let phase: ScenePhase
        let segment: InboxSegment
    }

    /// "Activity (3)" while it has unread items.
    private func label(_ segment: InboxSegment) -> String {
        let unread = segment == .messages ? counts.messages : counts.activity
        return unread == 0 ? segment.rawValue : "\(segment.rawValue) (\(unread))"
    }

    private var messages: some View {
        LoadableView(
            list: conversations.state,
            empty: EmptyMessage(
                title: "No conversations yet",
                message: "Open a listing and choose Message the seller to ask a question. Replies come here.",
                systemImage: "bubble.left.and.bubble.right"
            ),
            retry: conversations.load
        ) { rows in
            List(rows) { row in
                NavigationLink(value: ThreadRoute(id: row.id)) { ConversationRow(conversation: row) }
            }
            .listStyle(.plain)
            .scrollContentBackground(.hidden)
        }
        .refreshable { await conversations.load() }
    }
}

private struct ConversationRow: View {
    let conversation: ConversationSummary

    var body: some View {
        let isUnread = conversation.unreadCount > 0
        HStack(alignment: .top, spacing: 12) {
            ProfileAvatar(name: conversation.other.displayName, photo: conversation.other.avatarUrl, size: 40)
            VStack(alignment: .leading, spacing: 3) {
                ViewThatFits(in: .horizontal) {
                    HStack(alignment: .firstTextBaseline) { name(isUnread); Spacer(minLength: 8); time }
                    VStack(alignment: .leading, spacing: 2) { name(isUnread); time }
                }
                Text(conversation.listingName).font(.peSmall).foregroundStyle(Color.peTextMuted).lineLimit(1)
                HStack(alignment: .firstTextBaseline) {
                    Text(conversation.preview)
                        .font(.pe(15, isUnread ? .semibold : .regular))
                        .foregroundStyle(isUnread ? Color.peInk : Color.peTextSecondary)
                        .lineLimit(2)
                    Spacer(minLength: 0)
                    if isUnread { Badge("\(conversation.unreadCount)", tone: .orange) }
                }
            }
        }
        .padding(.vertical, 6)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(accessibilityText)
    }

    private func name(_ isUnread: Bool) -> some View {
        Text(conversation.other.displayName).font(.pe(16, isUnread ? .bold : .medium)).foregroundStyle(Color.peInk)
    }

    private var time: some View {
        Text(conversation.lastMessageAt.messageTime()).font(.peCaption).foregroundStyle(Color.peTextMuted)
    }

    private var accessibilityText: String {
        let unread = conversation.unreadCount == 0 ? "" : conversation.unreadCount == 1 ? ", 1 unread" : ", \(conversation.unreadCount) unread"
        return "\(conversation.other.displayName), about \(conversation.listingName)\(unread). \(conversation.preview). "
            + conversation.lastMessageAt.messageTime()
    }
}
