import MarketplaceCore
import ProductExitKit
import SwiftUI

/// A category's own page, as the website's `/c/<category>`: its intro, its featured strip and its listings.
struct CategoryView: View {
    @Environment(SessionModel.self) private var session
    @Environment(Watchlist.self) private var watchlist
    @State private var page: Loader<CategoryPage>
    @State private var featured: Loader<[Listing]>
    @State private var search: ListingSearch
    private let first: CategoryPage
    private let settings: NotificationSettings

    init(page: CategoryPage, api: ListingsAPI, settings: NotificationSettings) {
        first = page
        self.settings = settings
        let slug = page.category
        _page = State(initialValue: Loader { try await api.category(slug) })
        _featured = State(initialValue: Loader { try await api.featured(category: slug) })
        // Unlike the website's category page, prices are converted to the person's currency, as in Browse.
        _search = State(initialValue: ListingSearch(currency: { await api.priceCurrency() }) { try await api.page($0, offset: $1) })
    }

    private struct Key: Equatable {
        let personID: String?
    }

    var body: some View {
        // The list's own copy until the page's own arrives, which has the newest intro.
        let shown = page.state.value ?? first
        ScrollView {
            VStack(alignment: .leading, spacing: 28) {
                VStack(alignment: .leading, spacing: 14) {
                    Text(shown.heading)
                        .displayStyle(32)
                        .foregroundStyle(Color.peInk)
                        .accessibilityAddTraits(.isHeader)
                    ForEach(Array(shown.paragraphs.enumerated()), id: \.offset) { _, paragraph in
                        Text(paragraph).font(.peBody).foregroundStyle(Color.peTextSecondary).lineSpacing(3)
                    }
                    SaveSearchButton(
                        title: SaveSearchOffer.category(
                            slug: shown.category, label: shown.label, isEmpty: search.state.value?.isEmpty == true
                        ),
                        filter: ListingFilter(category: first.category)
                    ) { _ in shown.label }
                }
                FeaturedStrip(state: featured.state)
                BrowseResults(search: search, showsTotal: true, empty: empty(shown))
            }
            .padding(20)
        }
        .background(Color.pePage.ignoresSafeArea())
        .refreshable {
            async let results: Void = search.refresh()
            async let intro: Void = page.load()
            async let strip: Void = featured.load()
            async let hearts: Void = watchlist.refreshHearts()
            _ = await (results, intro, strip, hearts)
        }
        .navigationTitle(shown.label)
        .navigationBarTitleDisplayMode(.inline)
        .task(id: Key(personID: session.user?.id)) {
            await search.show(ListingFilter(category: first.category), personID: session.user?.id)
        }
        .onChange(of: settings.displayCurrency) { Task { await search.refresh() } }
        .task {
            async let intro: Void = page.loadIfNeeded()
            async let strip: Void = featured.loadIfNeeded()
            async let hearts: Void = watchlist.loadIfNeeded()
            _ = await (intro, strip, hearts)
        }
    }

    private func empty(_ page: CategoryPage) -> BrowseResults.Empty {
        let name = SaveSearchOffer.categoryName(slug: page.category, label: page.label)
        return .init(
            title: "Nothing in \(name) yet",
            message: "Nothing in \(name) is for sale right now. Tap “Alert me”, above, and we'll email you when one is listed.",
            systemImage: "storefront"
        )
    }
}
