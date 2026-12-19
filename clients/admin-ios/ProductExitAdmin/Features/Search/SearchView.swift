import AdminCore
import ProductExitKit
import SwiftUI

/// Accounts and listings from one box.
struct SearchView: View {
    let env: AdminEnvironment
    @State private var recent: RecentSearches
    @State private var text = ""
    @State private var state = Loadable<StaffResult<AdminSearchResults>>.loading
    @State private var answered = ""
    @FocusState private var isFocused: Bool

    init(env: AdminEnvironment) {
        self.env = env
        _recent = State(initialValue: RecentSearches(userID: env.user.id))
    }

    private var query: String { text.trimmingCharacters(in: .whitespacesAndNewlines) }

    var body: some View {
        ScreenScroll {
            PageTitle("Search", subtitle: env.isAdmin ? "Accounts and listings." : "Listings in every state.")
            SearchBox(prompt: env.isAdmin ? "Name, email, product, or id" : "Product, seller, email, or id", text: $text)
                .focused($isFocused)
                .onSubmit { recent.add(query) }
            if query.isEmpty { suggestions } else { results }
        }
        .brandHeader(suffix: "Admin")
        .task(id: query) { await search() }
    }

    private func search() async {
        let query = query
        guard !query.isEmpty else { return }
        if query != answered { do { try await Task.sleep(for: .milliseconds(350)) } catch { return } }
        do {
            let found = try await StaffResult.from { [client = env.client, role = env.role] in try await AdminSearch.load(client, role: role, text: query) }
            guard !Task.isCancelled else { return }
            state = .loaded(found)
            answered = query
        } catch is CancellationError {
        } catch {
            guard !Task.isCancelled, query != answered else { return }
            state = .failed(message: error.userMessage)
        }
    }

    @ViewBuilder private var suggestions: some View {
        if recent.items.isEmpty {
            Secondary("Paste an id, or type part of a name or email.")
        } else {
            HStack {
                Text("Recent").headingStyle(16).foregroundStyle(Color.peTextSecondary)
                Spacer()
                Button("Clear") { recent.clear() }.font(.pe(15, .semibold)).frame(minHeight: 44)
            }
            ForEach(recent.items, id: \.self) { item in
                Button { text = item } label: {
                    Label(item, systemImage: "clock").font(.peBody).foregroundStyle(Color.peInk)
                        .frame(maxWidth: .infinity, minHeight: 44, alignment: .leading).contentShape(.rect)
                }
                .buttonStyle(.plain)
            }
        }
    }

    @ViewBuilder private var results: some View {
        switch state {
        case .loading: ProgressView("Searching").frame(maxWidth: .infinity, minHeight: 120)
        case .failed(let message): MessageCard(title: "Couldn't search", message: message, systemImage: "exclamationmark.triangle", retry: search)
        case .loaded(.twoFactorRequired): TwoFactorCard(retry: search)
        case .loaded(.allowed(let found)):
            if found.isPartial { Notice("Some results didn't load. Search again to retry.", tone: .warning) }
            if found.isEmpty, query == answered, !found.isPartial {
                MessageCard(title: "No matches", message: "Nothing matches “\(query)”.", systemImage: "magnifyingglass")
            }
            if !found.users.isEmpty {
                heading("Accounts", found.userTotal)
                ForEach(found.users.prefix(10)) { UserRow(user: $0).simultaneousGesture(remember) }
                if found.userTotal > 10 { more("All \(found.userTotal.formatted()) accounts", .accountsMatching(query)) }
            }
            if !found.listings.isEmpty {
                heading("Listings", found.hasMoreListings ? nil : found.listings.count)
                ForEach(found.listings.prefix(10)) { ListingRow(listing: $0).simultaneousGesture(remember) }
                if found.listings.count > 10 { more("More listings", .listingsMatching(query)) }
            }
        }
    }

    private var remember: some Gesture { TapGesture().onEnded { recent.add(query) } }

    private func heading(_ title: String, _ count: Int?) -> some View {
        Text(count.map { "\(title) (\($0.formatted()))" } ?? title).headingStyle(16).foregroundStyle(Color.peTextSecondary).accessibilityAddTraits(.isHeader)
    }

    /// The full list has its own box and filters.
    private func more(_ title: String, _ route: AdminRoute) -> some View {
        NavigationLink(title, value: route).buttonStyle(.brand(.outline))
    }
}
