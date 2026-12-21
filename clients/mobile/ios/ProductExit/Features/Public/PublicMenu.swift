import MarketplaceCore
import ProductExitKit
import SwiftUI

/// The menu that opens the public pages: recently sold businesses, the guides, the valuation calculator and the digest.
/// For Browse's toolbar: `.publicMenu()` on the root of a `NavigationStack` puts it there and opens what is chosen.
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

/// Opens links in guides and stories: a public page the app has opens here, the rest of the website and other sites in
/// Safari.
struct PublicLinks: ViewModifier {
    @Binding var page: PublicPage?
    @Environment(\.apiBaseURL) private var site

    func body(content: Content) -> some View {
        content.environment(\.openURL, OpenURLAction { url in
            if let found = PublicPage(link: url, host: site.host() ?? "") {
                page = found
                return .handled
            }
            // Links without a host are to the website, which is where the API is.
            guard let absolute = URL(string: url.relativeString, relativeTo: site)?.absoluteURL,
                  ["https", "http", "mailto"].contains(absolute.scheme?.lowercased() ?? "")
            else { return .discarded }
            return .systemAction(absolute)
        })
        .navigationDestination(item: $page) { PublicPageView(page: $0) }
    }
}
