import MarketplaceCore
import ProductExitKit
import SwiftUI

/// The marketplace. Works signed out; whoever signs in gets their own results.
struct BrowseView: View {
    @Environment(SessionModel.self) private var session
    @State private var search: ListingSearch
    @State private var text = ""
    @State private var path: [ListingRoute] = []
    @State private var detailAPI: ListingDetailAPI

    private let settings: NotificationSettings

    init(client: APIClient, settings: NotificationSettings) {
        self.settings = settings
        let api = ListingsAPI(client: client, chosenCurrency: { settings.displayCurrency })
        _search = State(initialValue: ListingSearch { try await api.page(text: $0, offset: $1) })
        _detailAPI = State(initialValue: ListingDetailAPI(client: client))
    }

    private struct SearchKey: Equatable {
        let text: String
        let personID: String?
    }

    var body: some View {
        NavigationStack(path: $path) {
            // One scroll view whatever the state, so the search field keeps its place and its focus.
            ScrollView {
                VStack(spacing: 0) {
                    BrowseHero(text: $text, isSearching: search.isSearching && search.state.value != nil)
                    BrowseResults(search: search, isFiltered: !text.isEmpty)
                        .padding(20)
                }
            }
            .refreshable { await search.refresh() }
            .scrollDismissesKeyboard(.immediately)
            .tabHeader()
            .navigationTitle("Browse") // for the back button
            .navigationDestination(for: ListingRoute.self) { ListingPage(route: $0, api: detailAPI, settings: settings) }
        }
        .task(id: SearchKey(text: text, personID: session.user?.id)) {
            await search.show(text, personID: session.user?.id)
        }
        .onChange(of: settings.displayCurrency) { Task { await search.refresh() } }
        .onChange(of: session.user?.id) { old, _ in
            // They may have been looking at something only they can see.
            if old != nil { path = [] }
        }
    }
}

/// The website's dark hero, with the search field.
private struct BrowseHero: View {
    @Binding var text: String
    let isSearching: Bool
    @FocusState private var isFocused: Bool

    var body: some View {
        VStack(alignment: .leading, spacing: 18) {
            Eyebrow("The marketplace for software and SaaS")
                .foregroundStyle(Color.peHeroAccent)
            Text("Goodbye software.\nHello software.")
                .displayStyle(38)
                .minimumScaleFactor(0.7)
                .foregroundStyle(.white)
                .accessibilityAddTraits(.isHeader)
            field.padding(.top, 6)
        }
        .padding(.horizontal, 20)
        .padding(.vertical, 32)
        .frame(maxWidth: .infinity, alignment: .leading)
        // Dark above the hero too, when it is pulled down.
        .background(alignment: .bottom) { Color.peHero.padding(.top, -600) }
    }

    private var field: some View {
        HStack(spacing: 10) {
            Image(systemName: "magnifyingglass")
                .foregroundStyle(Color(red: 0.39, green: 0.45, blue: 0.55))
                .accessibilityHidden(true)
            TextField(
                "Search listings", text: $text,
                prompt: Text("Search by niche, stack or keyword").foregroundStyle(Color(red: 0.39, green: 0.45, blue: 0.55))
            )
            .focused($isFocused)
            .font(.peBody)
            .foregroundStyle(Color.peHero)
            .autocorrectionDisabled()
            .textInputAutocapitalization(.never)
            .submitLabel(.search)
            if isSearching {
                ProgressView().tint(Color.peHero).accessibilityLabel("Searching")
            } else if !text.isEmpty {
                Button { text = ""; isFocused = true } label: {
                    Image(systemName: "xmark.circle.fill")
                        .foregroundStyle(Color(red: 0.39, green: 0.45, blue: 0.55))
                        .frame(width: 44, height: 44)
                        .contentShape(.rect)
                }
                .buttonStyle(.plain)
                .accessibilityLabel("Clear search")
            }
        }
        .padding(.leading, 16)
        .padding(.trailing, text.isEmpty ? 16 : 4)
        .frame(minHeight: 52)
        .background(.white, in: .rect(cornerRadius: 14))
        .contentShape(.rect(cornerRadius: 14))
        .onTapGesture { isFocused = true }
    }
}

private struct BrowseResults: View {
    let search: ListingSearch
    let isFiltered: Bool
    /// Grows with the text size, so large text gets one column.
    @ScaledMetric private var columnWidth = 320.0

    var body: some View {
        VStack(alignment: .leading, spacing: 18) {
            Text(isFiltered ? "Results" : "SaaS for sale")
                .displayStyle(30)
                .foregroundStyle(Color.peInk)
                .accessibilityAddTraits(.isHeader)
                .padding(.top, 12)
            if let error = search.reloadError {
                Label("Couldn't refresh. \(error)", systemImage: "exclamationmark.triangle")
                    .font(.peSmall)
                    .foregroundStyle(Color.peDanger)
            }
            switch search.state {
            case .loading:
                grid { ForEach(0..<4, id: \.self) { _ in SkeletonCard() } }
                    .accessibilityElement(children: .ignore)
                    .accessibilityLabel("Loading listings")
            case .failed(let message):
                MessageCard(title: "Couldn't load listings", message: message, systemImage: "exclamationmark.triangle", retry: search.retry)
            case .loaded(let listings) where listings.isEmpty:
                isFiltered
                    ? MessageCard(title: "No matches", message: "Nothing matches that search. Try other words.", systemImage: "magnifyingglass")
                    : MessageCard(title: "No listings yet", message: "Pull down to check again.", systemImage: "storefront")
            case .loaded(let listings):
                grid {
                    ForEach(listings) { listing in
                        NavigationLink(value: ListingRoute(listing)) { ListingCard(listing: listing) }
                            .buttonStyle(.card)
                    }
                }
                if let page = search.nextPage { footer(page) }
            }
        }
    }

    private func grid(@ViewBuilder content: () -> some View) -> some View {
        LazyVGrid(columns: [GridItem(.adaptive(minimum: columnWidth), spacing: 16, alignment: .top)], spacing: 16, content: content)
    }

    @ViewBuilder
    private func footer(_ page: ListingSearch.NextPage) -> some View {
        // Lazy, so that it loads when scrolled to and not before.
        LazyVStack(spacing: 8) {
            if let error = search.nextPageError {
                Text(error).font(.peSmall).multilineTextAlignment(.center)
                Button("Try again") { search.retryNextPage() }.buttonStyle(.brand(.outline))
            } else {
                ProgressView()
                    .accessibilityLabel("Loading more listings")
                    .task(id: page) { await search.loadMore(page) }
            }
        }
        .padding()
    }
}
