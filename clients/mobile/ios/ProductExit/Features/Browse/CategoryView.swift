import MarketplaceCore
import ProductExitKit
import SwiftUI

/// A category's own page, as the website's `/c/<category>`: its intro, its featured strip and its listings.
struct CategoryView: View {
    @Environment(SessionModel.self) private var session
    @State private var page: Loader<CategoryPage>
    @State private var featured: Loader<[Listing]>
    @State private var search: ListingSearch
    private let first: CategoryPage

    init(page: CategoryPage, api: ListingsAPI) {
        first = page
        let slug = page.category
        _page = State(initialValue: Loader { try await api.category(slug) })
        _featured = State(initialValue: Loader { try await api.featured(category: slug) })
        _search = State(initialValue: ListingSearch { try await api.page($0, offset: $1) })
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
                }
                FeaturedStrip(state: featured.state)
                BrowseResults(search: search, title: nil, empty: empty(shown))
            }
            .padding(20)
        }
        .background(Color.pePage.ignoresSafeArea())
        .refreshable {
            async let results: Void = search.refresh()
            async let intro: Void = page.load()
            async let strip: Void = featured.load()
            _ = await (results, intro, strip)
        }
        .navigationTitle(shown.label)
        .navigationBarTitleDisplayMode(.inline)
        .task(id: Key(personID: session.user?.id)) {
            await search.show(ListingFilter(category: first.category), personID: session.user?.id)
        }
        .task {
            async let intro: Void = page.loadIfNeeded()
            async let strip: Void = featured.loadIfNeeded()
            _ = await (intro, strip)
        }
    }

    private func empty(_ page: CategoryPage) -> BrowseResults.Empty {
        let name = page.category == "other" ? "this category" : page.label
        return .init(
            title: "Nothing in \(name) yet", message: "Nothing in \(name) is for sale right now. Pull down to check again.",
            systemImage: "storefront"
        )
    }
}
