import MarketplaceCore
import ProductExitKit
import SwiftUI

/// The marketplace. Works signed out; whoever signs in gets their own results.
struct BrowseView: View {
    @Environment(SessionModel.self) private var session
    @State private var api: ListingsAPI
    @State private var search: ListingSearch
    @State private var detailAPI: ListingDetailAPI
    @State private var facets: FilterFacets
    @State private var categories: Loader<[CategoryPage]>
    @State private var featured: Loader<[Listing]>
    @State private var filter = ListingFilter()
    @State private var path = NavigationPath()
    @State private var showsFilters = false
    @State private var publicPage: PublicPage?
    @Environment(AppNavigation.self) private var navigator
    @Environment(Watchlist.self) private var watchlist
    @AccessibilityFocusState private var filtersFocused: Bool

    private let settings: NotificationSettings
    /// A saved search to run, from Saved.
    @Binding private var opened: ListingFilter?

    init(client: APIClient, settings: NotificationSettings, opened: Binding<ListingFilter?> = .constant(nil)) {
        self.settings = settings
        _opened = opened
        let api = ListingsAPI(client: client, chosenCurrency: { settings.displayCurrency })
        _detailAPI = State(initialValue: ListingDetailAPI(client: client))
        _api = State(initialValue: api)
        _search = State(initialValue: ListingSearch(currency: { await api.priceCurrency() }) { try await api.page($0, offset: $1) })
        _facets = State(initialValue: FilterFacets(facets: { try await api.facets() }, assetTypes: { try await api.assetTypes() }) {
            try await api.count($0.priced(in: await api.priceCurrency()))
        })
        _categories = State(initialValue: Loader { try await api.categories() })
        _featured = State(initialValue: Loader { try await api.featured() })
    }

    private struct SearchKey: Equatable {
        let filter: ListingFilter
        let personID: String?
    }

    var body: some View {
        NavigationStack(path: $path) {
            // One scroll view whatever the state, so the search field keeps its place and its focus.
            ScrollView {
                VStack(spacing: 0) {
                    BrowseHero(text: $filter.text, isSearching: search.isSearching && search.state.value != nil)
                    VStack(alignment: .leading, spacing: 28) {
                        FilterBar(
                            filter: filter, categories: categories.state.value ?? [], priceCurrency: search.sentCurrency,
                            filtersFocused: $filtersFocused, openFilters: { showsFilters = true }, remove: remove
                        )
                        if let title = SaveSearchOffer.browse(filter, nothingListed: search.state.value?.isEmpty == true) {
                            SaveSearchButton(title: title, filter: filter) { slug in
                                categories.state.value?.first { $0.category == slug }?.label ?? CategoryName.label(slug)
                            }
                        }
                        if !filter.isFiltered {
                            FeaturedStrip(state: featured.state)
                            CategoryRow(state: categories.state)
                        }
                        VStack(alignment: .leading, spacing: 18) {
                            Text(filter.isFiltered ? "Results" : "SaaS for sale")
                                .displayStyle(30)
                                .foregroundStyle(Color.peInk)
                                .accessibilityAddTraits(.isHeader)
                            StageTabs(stage: $filter.stage)
                            BrowseResults(search: search, showsTotal: true, empty: emptyResults)
                        }
                    }
                    .padding(20)
                }
            }
            .refreshable {
                async let results: Void = search.refresh()
                async let strip: Void = featured.load()
                async let list: Void = categories.load()
                async let hearts: Void = watchlist.refreshHearts()
                _ = await (results, strip, list, hearts)
            }
            .scrollDismissesKeyboard(.immediately)
            .tabHeader { PublicMenu(page: $publicPage) } // the tab's header has no navigation bar
            .navigationDestination(item: $publicPage) { PublicPageView(page: $0) }
            .navigationTitle("Browse") // for the back button
            .navigationDestination(for: ListingRoute.self) { ListingPage(route: $0, api: detailAPI, settings: settings) }
            // Cards in Browse, the featured strip and category pages push the card itself.
            .navigationDestination(for: Listing.self) { ListingPage(route: ListingRoute($0), api: detailAPI, settings: settings) }
            .navigationDestination(for: CategoryPage.self) { CategoryView(page: $0, api: api, settings: settings) }
        }
        .sheet(isPresented: $showsFilters) {
            FiltersSheet(
                applied: filter, categories: categories, facets: facets, priceCurrency: search.sentCurrency,
                personID: session.user?.id
            ) { filter = $0 }
        }
        .task(id: SearchKey(filter: filter, personID: session.user?.id)) {
            await search.show(filter, personID: session.user?.id)
        }
        .task {
            async let strip: Void = featured.loadIfNeeded()
            async let list: Void = categories.loadIfNeeded()
            async let hearts: Void = watchlist.loadIfNeeded() // a failure at launch is tried again here
            _ = await (strip, list, hearts)
        }
        // A new search asks for the currency again; bounds already typed keep theirs.
        .onChange(of: settings.displayCurrency) { Task { await search.refresh() } }
        .onChange(of: opened, initial: true) {
            guard let search = opened else { return }
            opened = nil
            path = NavigationPath()
            filter = search
        }
        .onChange(of: session.user?.id) { old, _ in
            // They may have been looking at something only they can see.
            if old != nil { path = NavigationPath() }
        }
        // A notification, push or link that opens here.
        .onChange(of: navigator.request, initial: true) {
            switch navigator.take(.browse) {
            case .listing(let route): path.append(route)
            case .profile(let userID): publicPage = .profile(userID: userID)
            case .page(let page): publicPage = page
            case .home:
                showsFilters = false
                publicPage = nil
                path = NavigationPath()
            default: break
            }
        }
    }

    private var emptyResults: BrowseResults.Empty {
        filter.isFiltered
            ? .init(
                title: "No listings match these filters", message: "Widen the filters, or clear them to see every listing.",
                systemImage: "line.3.horizontal.decrease.circle", actionTitle: "Clear all filters"
            ) {
                filter = filter.cleared()
                filter.text = ""
                filtersFocused = true
            }
            : .init(
                title: "No listings yet",
                message: "Nothing is for sale right now. Get listing alerts, above, and we'll email you when one is listed. Pull down to check again.",
                systemImage: "storefront"
            )
    }

    /// The chip that had focus is gone: VoiceOver goes to the Filters button.
    private func remove(_ chip: ListingFilter.Chip) {
        filter = filter.removing(chip)
        filtersFocused = true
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

/// The Filters button, then each choice in force as a chip that takes it off.
private struct FilterBar: View {
    let filter: ListingFilter
    let categories: [CategoryPage]
    let priceCurrency: String?
    var filtersFocused: AccessibilityFocusState<Bool>.Binding
    let openFilters: () -> Void
    let remove: (ListingFilter.Chip) -> Void

    var body: some View {
        let chips = filter.chips
        FlowLayout(spacing: 8) {
            Button(action: openFilters) {
                Label(chips.isEmpty ? "Filters" : "Filters · \(chips.count)", systemImage: "line.3.horizontal.decrease")
                    .font(.pe(15, .semibold, relativeTo: .subheadline))
                    .padding(.horizontal, 16)
                    .frame(minHeight: 44)
                    .foregroundStyle(Color.peInk)
                    .background(Color.peSurface, in: .capsule)
                    .overlay { Capsule().strokeBorder(Color.peBorderStrong) }
            }
            .buttonStyle(.plain)
            .accessibilityLabel(chips.isEmpty ? "Filters and sorting" : "Filters and sorting, \(chips.count) chosen")
            .accessibilityFocused(filtersFocused)
            ForEach(chips) { chip in
                let label = filter.label(for: chip, categoryName: name, currency: priceCurrency)
                Button { remove(chip) } label: {
                    HStack(spacing: 6) {
                        Text(label)
                        Image(systemName: "xmark").imageScale(.small).accessibilityHidden(true)
                    }
                    .font(.pe(14, .medium, relativeTo: .subheadline))
                    .padding(.horizontal, 14)
                    .frame(minHeight: 44)
                    .foregroundStyle(Color.brand)
                    .background(Color.brandTint, in: .capsule)
                }
                .buttonStyle(.plain)
                .accessibilityLabel(label)
                .accessibilityHint("Removes this filter")
            }
        }
    }

    private func name(_ slug: String) -> String {
        categories.first { $0.category == slug }?.label ?? CategoryName.label(slug)
    }
}

/// The website's stage tabs, above the results.
private struct StageTabs: View {
    @Binding var stage: ListingStage?

    var body: some View {
        Picker("Stage", selection: $stage) {
            Text("All stages").tag(ListingStage?.none)
            Text("Post-revenue").tag(ListingStage?.some(.postRevenue))
            Text("Pre-revenue").tag(ListingStage?.some(.preRevenue))
        }
        .pickerStyle(.segmented)
        .controlSize(.large)
    }
}

/// Every category with listings, and how many. One opens its own page.
private struct CategoryRow: View {
    let state: Loadable<[CategoryPage]>

    var body: some View {
        // Nothing while loading or if it can't: the filters offer categories too.
        if let categories = state.value?.filter({ $0.listings > 0 }), !categories.isEmpty {
            VStack(alignment: .leading, spacing: 12) {
                Text("Categories").headingStyle(22).foregroundStyle(Color.peInk).accessibilityAddTraits(.isHeader)
                ScrollView(.horizontal) {
                    HStack(spacing: 8) {
                        ForEach(categories) { category in
                            NavigationLink(value: category) {
                                HStack(spacing: 6) {
                                    Text(category.label).foregroundStyle(Color.peInk)
                                    Text(category.listings.formatted()).foregroundStyle(Color.peTextMuted)
                                }
                                .font(.pe(15, .medium, relativeTo: .subheadline))
                                .padding(.horizontal, 16)
                                .frame(minHeight: 44)
                                .background(Color.peSurface, in: .capsule)
                                .overlay { Capsule().strokeBorder(Color.peBorder) }
                            }
                            .buttonStyle(.plain)
                            .accessibilityLabel("\(category.label), \(category.listings) \(category.listings == 1 ? "listing" : "listings")")
                        }
                    }
                }
                .scrollIndicators(.hidden)
            }
        }
    }
}

/// The results grid, with its loading, empty and error states. Shared with the category pages.
struct BrowseResults: View {
    struct Empty {
        let title: String
        let message: String
        let systemImage: String
        var actionTitle: String?
        var action: (@MainActor () -> Void)?
    }

    let search: ListingSearch
    /// "12 listings for “crm”", above the cards.
    let showsTotal: Bool
    let empty: Empty
    /// Grows with the text size, so large text gets one column.
    @ScaledMetric private var columnWidth = 320.0

    var body: some View {
        VStack(alignment: .leading, spacing: 18) {
            if showsTotal, let summary = search.summary {
                Text(summary).font(.peBody).foregroundStyle(Color.peTextSecondary)
            }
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
                if let actionTitle = empty.actionTitle, let action = empty.action {
                    MessageCard(
                        title: empty.title, message: empty.message, systemImage: empty.systemImage, actionTitle: actionTitle,
                        retry: { action() }
                    )
                } else {
                    MessageCard(title: empty.title, message: empty.message, systemImage: empty.systemImage)
                }
            case .loaded(let listings):
                grid {
                    ForEach(listings) { listing in
                        WatchableListingCard(listing: listing, value: ListingRoute(listing))
                    }
                }
                .opacity(search.isSearching ? 0.6 : 1)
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
