import MarketplaceCore
import ProductExitKit
import SwiftUI

/// The menu that opens the public pages: recently sold businesses, the guides, the valuation calculator and the digest.
/// Browse has it in its tab header and opens `PublicPageView` for what is chosen. On a screen with a navigation bar,
/// `.publicMenu()` puts it in the toolbar and does both.
struct PublicMenu: View {
    @Binding var page: PublicPage?

    var body: some View {
        Menu {
            Button("Recently sold", systemImage: "checkmark.seal") { page = .sold }
            Button("Guides", systemImage: "book") { page = .guides }
            Button("What is my SaaS worth?", systemImage: "chart.line.uptrend.xyaxis") { page = .valuation }
            Button("The weekly digest", systemImage: "envelope") { page = .newsletter }
        } label: {
            Image(systemName: "line.3.horizontal.circle")
                .frame(minWidth: 44, minHeight: 44)
                .contentShape(.rect)
        }
        .accessibilityLabel("More from Product Exit")
        .accessibilityHint("Recently sold businesses, guides, the valuation calculator and the weekly digest")
    }
}

extension View {
    /// Puts `PublicMenu` in the toolbar and opens what it chooses. Put it inside a `NavigationStack`.
    func publicMenu() -> some View { modifier(PublicMenuModifier()) }
}

private struct PublicMenuModifier: ViewModifier {
    @State private var page: PublicPage?

    func body(content: Content) -> some View {
        content
            .toolbar { ToolbarItem(placement: .topBarTrailing) { PublicMenu(page: $page) } }
            .navigationDestination(item: $page) { PublicPageView(page: $0) }
    }
}

/// Any public page, such as one a guide links to.
struct PublicPageView: View {
    let page: PublicPage
    @Environment(SessionModel.self) private var session

    var body: some View {
        switch page {
        case .sold: SoldView(client: session.client)
        case .sale(let id): SaleRoute(client: session.client, id: id)
        case .story(let id): StoryRoute(client: session.client, id: id)
        case .guides: GuidesView(client: session.client)
        case .guide(let slug): GuideView(client: session.client, slug: slug)
        case .valuation: ValuationView(client: session.client)
        case .newsletter: NewsletterView(client: session.client)
        case .profile(let userID): ProfileRoute(userID: userID)
        }
    }
}

/// Someone's public profile, for wherever a person is named: a listing's seller, a reviewer. Works in any
/// `NavigationStack`, signed in or out.
struct ProfileRoute: View {
    let userID: String
    @Environment(SessionModel.self) private var session

    var body: some View {
        ProfileView(session: session, userID: userID)
            .id(session.user?.id) // what they can do there is the signed-in person's
    }
}

/// Opens links in guides: a page the app has opens here (a listing on its own page), the rest of the website says
/// where it is (`ComingNotice`), and other sites and email addresses open in Safari or Mail.
struct PublicLinks: ViewModifier {
    @State private var page: PublicPage?
    @State private var listing: ListingRoute?
    @State private var coming: ComingPage?
    @Environment(\.apiBaseURL) private var site
    @Environment(SessionModel.self) private var session
    @Environment(NotificationSettings.self) private var settings

    func body(content: Content) -> some View {
        content
            // Only for the content: the pages it opens have links of their own.
            .environment(\.openURL, OpenURLAction { url in
                switch PublicLinkTarget(url, host: site.host() ?? "") {
                case .page(let found): page = found
                case .listing(let route): listing = route
                case .website(let path): coming = ComingPage(path: path)
                case .external(let url): return .systemAction(url)
                case nil: return .discarded
                }
                return .handled
            })
            .navigationDestination(item: $page) { PublicPageView(page: $0) }
            .navigationDestination(item: $listing) {
                ListingPage(route: $0, api: ListingDetailAPI(client: session.client), settings: settings)
            }
            .comingNotice($coming)
    }
}

extension ComingPage {
    /// Where "List your SaaS" goes until selling is in the app.
    static let newListing = ComingPage(path: "/studio/listings/new", message: "Listing a business is done in Studio, on the website for now.")
}
