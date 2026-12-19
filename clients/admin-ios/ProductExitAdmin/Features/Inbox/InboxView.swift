import AdminCore
import ProductExitKit
import SwiftUI

/// Everything waiting for staff, oldest first.
struct InboxView: View {
    let env: AdminEnvironment
    @State private var loader: Loader<InboxSnapshot>
    @State private var filter: InboxKind?

    init(env: AdminEnvironment) {
        self.env = env
        _loader = State(initialValue: Loader { [client = env.client, role = env.role] in try await InboxAPI.load(client, role: role) })
    }

    var body: some View {
        ScreenScroll {
            PageTitle("Inbox", subtitle: subtitle)
            switch loader.state {
            case .loading:
                SkeletonCard()
                SkeletonCard()
            case .failed(let message):
                MessageCard(title: "Couldn't load this", message: message, systemImage: "exclamationmark.triangle", retry: loader.load)
            case .loaded(let inbox):
                content(inbox)
            }
        }
        .refreshable { await Task { await loader.load() }.value }
        .safeAreaInset(edge: .bottom) {
            if let error = loader.reloadError { ReloadErrorBanner(message: error) }
        }
        .brandHeader(suffix: "Admin")
        // Again on every return: what was open has probably been dealt with.
        .task { await loader.load() }
    }

    private var subtitle: String {
        switch loader.state.value?.total {
        case nil: "What's waiting for you."
        case 0: "Nothing is waiting."
        case 1: "1 thing is waiting, oldest first."
        case let total?: "\(total.formatted()) things are waiting, oldest first."
        }
    }

    @ViewBuilder private func content(_ inbox: InboxSnapshot) -> some View {
        // The chosen kind can empty while you work through it.
        let shown = filter.flatMap { inbox.waitingKinds.contains($0) ? $0 : nil }
        if inbox.waitingKinds.count > 1 {
            FilterChips(
                label: "Filter by type",
                options: [.init(value: nil, title: "All", count: inbox.total)]
                    + inbox.waitingKinds.map { .init(value: $0, title: $0.shortTitle, count: inbox.count($0)) },
                selection: Binding { shown } set: { filter = $0 }
            )
        }
        if inbox.needsTwoFactor { TwoFactorCard(retry: loader.load) }
        if !inbox.failed.isEmpty {
            Notice(inbox.failed.map(\.section.title).uniqued().joined(separator: ", ") + ". Pull down to try again.", title: "Some of this didn't load", tone: .warning)
        }
        let items = inbox.items.filter { shown == nil || $0.kind == shown }
        if items.isEmpty, inbox.failed.isEmpty, !inbox.needsTwoFactor {
            EmptyCard(title: "All clear", message: "Nothing is waiting. Every queue is clear.")
        }
        LazyVStack(spacing: 12) {
            ForEach(items) { InboxRow(item: $0) }
        }
        ForEach(inbox.waitingKinds.filter { shown == nil || $0 == shown }) { kind in
            let count = inbox.count(kind)
            if count > inbox.items.count(where: { $0.kind == kind }) {
                NavigationLink("See all \(count.formatted()): \(kind.shortTitle.lowercased())", value: kind.all).buttonStyle(.brand(.outline))
            }
        }
    }
}

private struct InboxRow: View {
    let item: InboxItem

    var body: some View {
        RowLink(item.route) {
            HStack(alignment: .top, spacing: 12) {
                Image(systemName: item.kind.systemImage).foregroundStyle(Color.brand).frame(width: 26).padding(.top, 2).accessibilityHidden(true)
                VStack(alignment: .leading, spacing: 4) {
                    HStack(alignment: .firstTextBaseline) {
                        Text(item.kind.title).font(.peCaption).foregroundStyle(Color.peTextMuted)
                        Spacer(minLength: 8)
                        if let since = item.waitingSince {
                            Text(since, format: .relative(presentation: .numeric, unitsStyle: .abbreviated))
                                .font(.peCaption).foregroundStyle(isLate ? Color.peDanger : Color.peTextMuted)
                        }
                    }
                    Text(item.title).font(.pe(16, .semibold)).foregroundStyle(Color.peInk).lineLimit(2)
                    if !item.detail.isEmpty {
                        Text(item.detail).font(.peSmall).foregroundStyle(Color.peTextSecondary).lineLimit(2)
                    }
                }
            }
        }
    }

    private var isLate: Bool { item.kind == .dispute && (item.waitingSince?.timeIntervalSinceNow ?? 0) <= -48 * 3600 }
}

extension Array where Element: Hashable {
    func uniqued() -> [Element] {
        var seen = Set<Element>()
        return filter { seen.insert($0).inserted }
    }
}
