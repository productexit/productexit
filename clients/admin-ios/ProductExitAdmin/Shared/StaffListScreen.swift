import AdminCore
import ProductExitKit
import SwiftUI

/// A searchable list a page at a time: loading, errors, two-factor, empty, and more as you scroll.
struct StaffListScreen<Item: Identifiable & Sendable, Filters: View, Row: View>: View where Item.ID: Sendable {
    let title: String
    /// Nil for a list that can't be searched.
    let prompt: String?
    /// "8 accounts", for the number that match.
    let count: (Int) -> String
    /// Names the filter in use. A new one asks again.
    let scope: String
    private let fetch: StaffSearch<Item>.Fetch
    private let filters: Filters
    private let row: (Item) -> Row
    @State private var search: StaffSearch<Item>
    @State private var text = ""
    @State private var seenChanges = 0
    @Environment(ChangeLog.self) private var changes

    init(
        title: String, prompt: String? = nil, scope: String = "", count: @escaping (Int) -> String = { "\($0.formatted()) in all" },
        fetch: @escaping StaffSearch<Item>.Fetch, @ViewBuilder filters: () -> Filters = { EmptyView() },
        @ViewBuilder row: @escaping (Item) -> Row
    ) {
        self.title = title
        self.prompt = prompt
        self.scope = scope
        self.count = count
        self.fetch = fetch
        self.filters = filters()
        self.row = row
        _search = State(initialValue: StaffSearch(fetch: fetch))
    }

    private struct Key: Equatable { let text: String, scope: String }

    var body: some View {
        // One scroll view whatever the state, so the search field keeps its focus.
        ScreenScroll {
            if prompt != nil { field }
            filters
            results
        }
        .refreshable { await search.reload() }
        .safeAreaInset(edge: .bottom) {
            if let error = search.reloadError { ReloadErrorBanner(message: error) }
        }
        .screenTitle(title)
        .task(id: Key(text: text, scope: scope)) {
            await search.show(text, scope: scope, fetch: fetch)
            // Back from a screen that changed something.
            if seenChanges != changes.count, search.state.value != nil { await search.reload() }
            seenChanges = changes.count
        }
    }

    private var field: some View {
        HStack(spacing: 8) {
            Image(systemName: "magnifyingglass").foregroundStyle(Color.peTextMuted).accessibilityHidden(true)
            TextField(prompt ?? "", text: $text)
                .font(.peBody)
                .autocorrectionDisabled()
                .textInputAutocapitalization(.never)
                .submitLabel(.search)
            if !text.isEmpty {
                Button { text = "" } label: {
                    Image(systemName: "xmark.circle.fill")
                        .foregroundStyle(Color.peTextMuted)
                        .frame(width: 44, height: 44)
                        .contentShape(.rect)
                }
                .buttonStyle(.plain)
                .accessibilityLabel("Clear search")
            }
        }
        .padding(.leading, 12)
        .frame(minHeight: 48)
        .background(Color.peSurface, in: .rect(cornerRadius: 10))
        .overlay { RoundedRectangle(cornerRadius: 10).strokeBorder(Color.peBorderStrong) }
    }

    @ViewBuilder private var results: some View {
        switch search.state {
        case .loading:
            ProgressView("Loading").frame(maxWidth: .infinity, minHeight: 160)
        case .failed(let message):
            MessageCard(title: "Couldn't load this", message: message, systemImage: "exclamationmark.triangle", retry: search.reload)
        case .loaded(.twoFactorRequired):
            TwoFactorCard(retry: search.reload)
        case .loaded(.allowed(let items)) where items.isEmpty:
            MessageCard(
                title: text.isEmpty ? "Nothing here" : "No matches",
                message: text.isEmpty ? "Pull down to check again." : "Try another search.", systemImage: "magnifyingglass"
            )
        case .loaded(.allowed(let items)):
            if let total = search.total {
                Text(count(total)).font(.peSmall).foregroundStyle(Color.peTextSecondary)
            }
            LazyVStack(spacing: 12) {
                ForEach(items) { item in
                    row(item)
                }
                if let next = search.next { footer(next) }
            }
        }
    }

    @ViewBuilder private func footer(_ next: String) -> some View {
        if let error = search.nextPageError {
            Text(error).font(.peSmall)
            Button("Try again") { Task { await search.retryNextPage() } }.buttonStyle(.brand(.outline))
        } else {
            ProgressView().accessibilityLabel("Loading more").task(id: next) { await search.loadMore() }
        }
    }
}
