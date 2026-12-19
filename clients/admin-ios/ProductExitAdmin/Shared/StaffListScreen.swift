import AdminCore
import ProductExitKit
import SwiftUI

/// A searchable staff list: loading, errors, two-factor, empty, and more as you scroll.
struct StaffListScreen<Item: Identifiable & Sendable, Row: View>: View where Item.ID: Sendable {
    let title: String
    let prompt: String
    /// "8 accounts", for the number that match.
    let count: (Int) -> String
    @State private var search: StaffSearch<Item>
    @State private var text = ""
    private let row: (Item) -> Row

    init(
        title: String, prompt: String, count: @escaping (Int) -> String,
        fetch: @escaping StaffSearch<Item>.Fetch, @ViewBuilder row: @escaping (Item) -> Row
    ) {
        self.title = title
        self.prompt = prompt
        self.count = count
        self.row = row
        _search = State(initialValue: StaffSearch(fetch: fetch))
    }

    var body: some View {
        NavigationStack {
            // One scroll view whatever the state, so the search field keeps its focus.
            ScrollView {
                VStack(alignment: .leading, spacing: 16) {
                    PageTitle(title)
                    field
                    results
                }
                .frame(maxWidth: 720)
                .padding(20)
                .padding(.top, 12)
                .frame(maxWidth: .infinity)
            }
            .refreshable { await search.reload() }
            .scrollDismissesKeyboard(.immediately)
            .safeAreaInset(edge: .bottom) {
                if let error = search.reloadError { ReloadErrorBanner(message: error) }
            }
            .brandHeader(suffix: "Admin")
        }
        .task(id: text) { await search.show(text) }
    }

    private var field: some View {
        HStack(spacing: 8) {
            Image(systemName: "magnifyingglass").foregroundStyle(Color.peTextMuted).accessibilityHidden(true)
            TextField(prompt, text: $text)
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
            MessageCard(
                title: "Turn on two-factor",
                message: "Staff accounts need two-factor sign-in. Turn it on under Security on the Product Exit website, then try again.",
                systemImage: "lock.shield", retry: search.reload
            )
        case .loaded(.allowed(let items)) where items.isEmpty:
            MessageCard(
                title: text.isEmpty ? "Nothing here yet" : "No matches",
                message: text.isEmpty ? "Pull down to check again." : "Try another search.", systemImage: "magnifyingglass"
            )
        case .loaded(.allowed(let items)):
            if let total = search.total {
                Text(count(total)).font(.peSmall).foregroundStyle(Color.peTextSecondary)
            }
            LazyVStack(spacing: 12) {
                ForEach(items) { item in
                    row(item)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .card(padding: 16)
                        .accessibilityElement(children: .combine)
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
