import AdminCore
import ProductExitKit
import SwiftUI

/// New listings posted to Product Exit's Facebook Page and X account.
struct SocialPostsView: View {
    let env: AdminEnvironment
    @State private var status: SocialPostStatus?
    @State private var confirmation: Confirmation?

    var body: some View {
        LoadedScreen("Social posts") { [client = env.client, status] in try await SocialAPI.list(client, status: status) } content: { view, reload in
            ScreenScroll {
                FilterChips(
                    label: "Status", options: [.init(value: nil, title: "All")] + SocialPostStatus.allCases.map { .init(value: $0, title: $0.title) }, selection: $status
                )
                SectionCard(title: view.summary, detail: "Posts are built only from what a visitor without an NDA can see.") {
                    ForEach(Array(view.networks.enumerated()), id: \.offset) { _, network in ValueRow(label: network.network.label, value: network.state) }
                    Secondary("Removed and opted-out listings, and listings whose NDA now hides what a post showed, are taken down whether or not posting is on.")
                }
                if view.posts.isEmpty { EmptyCard(title: "No posts here", systemImage: "bubble.left.and.bubble.right") }
                ForEach(view.posts) { card($0) }
            }
            .confirmation($confirmation, reload: reload)
        }
        .id(status)
    }

    private func card(_ post: SocialPost) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            if let id = post.listingId {
                NavigationLink(value: AdminRoute.listing(id)) { Text(post.name).font(.pe(17, .semibold)).foregroundStyle(Color.brand).frame(minHeight: 28) }
            } else {
                Text(post.name).font(.pe(17, .semibold)).foregroundStyle(Color.peInk)
            }
            FlowLayout {
                Badge(post.network.label)
                Badge(post.statusLabel, tone: post.status == .posted ? .green : post.status == .failed ? .orange : post.status == .pending ? .amber : .neutral)
                if !post.listingStatus.isEmpty { Badge("Listing \(post.listingStatus.spaced)") }
            }
            Secondary((post.postedAt ?? post.createdAt).moment)
            if post.mayBeLive {
                Notice("The last attempt ended without a clear answer, so it won't be posted again by itself. Check \(post.network.label) before you retry, or delete the row if the post is already there.", title: "May be live", tone: .warning)
            }
            if !post.deleteReason.isEmpty { Secondary(post.deleteReason) }
            if !post.lastError.isEmpty { Secondary("\(post.lastError) (\(post.attempts) \(post.attempts == 1 ? "attempt" : "attempts"))") }
            if let url = URL(string: post.url), !post.url.isEmpty { Link("View post", destination: url).font(.pe(15, .semibold)).frame(minHeight: 44) }
            if env.isAdmin, post.canRetry || post.canDelete {
                HStack(spacing: 12) {
                    if post.canDelete {
                        Button("Delete…") {
                            confirmation = Confirmation(
                                title: "Delete the \(post.network.label) post for \(post.name)?",
                                message: post.status == .posted ? "It is taken down from \(post.network.label)." : "It won't be posted.", button: "Delete post", isDestructive: true
                            ) { _ in try await SocialAPI.delete(env.client, id: post.id) }
                        }
                        .buttonStyle(.brand(.danger))
                    }
                    if post.canRetry {
                        Button("Retry…") {
                            confirmation = Confirmation(
                                title: "Post \(post.name) to \(post.network.label) again?",
                                message: post.mayBeLive ? "It may already be there. Check first: retrying could post it twice." : "It is tried again within a few minutes.",
                                button: post.mayBeLive ? "I've checked: retry" : "Retry"
                            ) { _ in try await SocialAPI.retry(env.client, id: post.id) }
                        }
                        .buttonStyle(.brand(.outline))
                    }
                }
            }
        }
        .card(padding: 16)
    }
}
