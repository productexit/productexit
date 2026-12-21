import MarketplaceCore
import ProductExitKit
import SwiftUI

/// What the Inbox shows. Activity joins Messages with the notifications.
enum InboxSegment: String, CaseIterable, Identifiable {
    case messages = "Messages"

    var id: Self { self }
}

/// Messages about listings, newest first. Needs an account.
struct InboxView: View {
    /// For the listing pages a conversation opens.
    let settings: NotificationSettings
    @Environment(SessionModel.self) private var session

    var body: some View {
        NavigationStack {
            SignedInContent(title: "Inbox", prompt: "Sign in to see your messages.", systemImage: "tray") { _ in
                InboxContent(session: session, settings: settings)
            }
            .tabHeader()
            .navigationTitle("Inbox") // for the back button
        }
    }
}

private struct InboxContent: View {
    let settings: NotificationSettings
    @State private var conversations: Conversations
    @State private var segment = InboxSegment.messages
    @Environment(\.scenePhase) private var scenePhase

    init(session: SessionModel, settings: NotificationSettings) {
        self.settings = settings
        _conversations = State(initialValue: Conversations(session: session))
    }

    var body: some View {
        VStack(spacing: 0) {
            Picker("Show", selection: $segment) {
                ForEach(InboxSegment.allCases) { Text($0.rawValue).tag($0) }
            }
            .pickerStyle(.segmented)
            .padding(.horizontal, 20)
            .padding(.vertical, 8)
            if let error = conversations.reloadError {
                ProblemText("This may be out of date. \(error)")
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .padding(.horizontal, 20)
                    .padding(.bottom, 8)
            }
            switch segment {
            case .messages: messages
            }
        }
        .background(Color.pePage.ignoresSafeArea())
        .threadDestination(settings: settings) { conversations.markedRead($0) }
        .onAppear { AttachmentFile.removeAll() } // any left from a thread closed in a hurry
        .task(id: scenePhase) {
            // Only while it is on screen and the app is in front.
            guard scenePhase == .active else { return }
            while !Task.isCancelled {
                await conversations.load()
                try? await Task.sleep(for: .seconds(20))
            }
        }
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
