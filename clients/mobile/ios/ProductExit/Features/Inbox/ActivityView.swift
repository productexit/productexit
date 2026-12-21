import MarketplaceCore
import ProductExitKit
import SwiftUI

/// The Inbox's Activity: what the website's bell lists. A row is marked read when it is opened; Mark all read does the rest.
struct ActivityView: View {
    let activity: Activity
    /// Opens a row: `Activity.open` has marked it read and said where it goes.
    let open: (ActivityItem) -> Void
    @State private var problem: String?
    @State private var isMarking = false
    @AccessibilityFocusState private var problemFocused: Bool

    var body: some View {
        LoadableView(
            list: activity.state,
            empty: EmptyMessage(
                title: "Nothing yet",
                message: "Offers, bids, NDAs, deals and listings you watch show up here once something happens.",
                systemImage: "bell"
            ),
            retry: activity.load
        ) { rows in
            List {
                Section {
                    ForEach(rows) { item in
                        Button { open(item) } label: { ActivityRow(item: item) }
                            .accessibilityHint("Opens it")
                            .onAppear { if item.id == rows.last?.id { Task { await activity.loadMore() } } }
                    }
                    if activity.isLoadingMore {
                        ProgressView().frame(maxWidth: .infinity)
                    } else if let error = activity.moreError {
                        VStack(alignment: .leading, spacing: 8) {
                            ProblemText(error)
                            Button("Try again") { Task { await activity.loadMore() } }.frame(minHeight: 44)
                        }
                    }
                } header: {
                    header
                }
            }
            .listStyle(.plain)
            .scrollContentBackground(.hidden)
        }
        .refreshable { await activity.load() }
    }

    private var header: some View {
        VStack(alignment: .leading, spacing: 4) {
            HStack {
                Spacer()
                Button("Mark all read") { Task { await markAllRead() } }
                    .font(.pe(15, .semibold))
                    .frame(minHeight: 44)
                    .disabled(activity.unreadCount == 0 && !isMarking)
                    .accessibilityHint(activity.unreadCount == 0 ? "Everything is read" : "Marks every notification read")
            }
            if let problem {
                ProblemText(problem).accessibilityFocused($problemFocused)
            }
        }
        .textCase(nil)
    }

    private func markAllRead() async {
        guard !isMarking else { return }
        isMarking = true
        defer { isMarking = false }
        problem = await activity.markAllRead()
        if problem != nil { problemFocused = true }
    }
}

private struct ActivityRow: View {
    let item: ActivityItem

    var body: some View {
        HStack(alignment: .top, spacing: 12) {
            Circle()
                .fill(item.isUnread ? Color.brand : Color.clear)
                .frame(width: 8, height: 8)
                .padding(.top, 7)
                .accessibilityHidden(true)
            VStack(alignment: .leading, spacing: 3) {
                Text(item.title)
                    .font(.pe(16, item.isUnread ? .bold : .medium))
                    .foregroundStyle(Color.peInk)
                    .multilineTextAlignment(.leading)
                if !item.body.isEmpty {
                    Text(item.body).font(.peSmall).foregroundStyle(Color.peTextSecondary).lineLimit(3).multilineTextAlignment(.leading)
                }
                Text(item.createdAt.messageTime()).font(.peCaption).foregroundStyle(Color.peTextMuted)
            }
            Spacer(minLength: 0)
        }
        .padding(.vertical, 6)
        .frame(minHeight: 44)
        .contentShape(.rect)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(spoken)
    }

    private var spoken: String {
        let unread: String = item.isUnread ? "Unread: " : ""
        let body: String = item.body.isEmpty ? "" : ". \(item.body)"
        return "\(unread)\(item.title)\(body). \(item.createdAt.messageTime())"
    }
}
