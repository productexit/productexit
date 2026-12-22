import MarketplaceCore
import ProductExitKit
import SwiftUI

/// Runs a saved search in the Browse tab.
struct OpenInBrowse {
    let run: @MainActor (ListingFilter) -> Void

    @MainActor func callAsFunction(_ filter: ListingFilter) { run(filter) }
}

extension EnvironmentValues {
    @Entry var openInBrowse = OpenInBrowse { _ in }
}

/// What they follow: listings they watch, their saved searches, and invitations from sellers.
struct SavedView: View {
    private enum Section: Hashable, CaseIterable {
        case watching, searches, invitations

        var title: String {
            switch self {
            case .watching: "Watching"
            case .searches: "Searches"
            case .invitations: "Invitations"
            }
        }
    }

    let settings: NotificationSettings
    @Environment(SessionModel.self) private var session
    @State private var detailAPI: ListingDetailAPI
    @State private var section = Section.watching
    @Environment(AppNavigation.self) private var navigator

    init(client: APIClient, settings: NotificationSettings) {
        self.settings = settings
        _detailAPI = State(initialValue: ListingDetailAPI(client: client))
    }

    var body: some View {
        NavigationStack {
            SignedInContent(
                title: "Saved", prompt: "Sign in to see the listings you watch, your saved searches and invitations from sellers.",
                systemImage: "heart"
            ) { _ in
                VStack(spacing: 0) {
                    Picker("Show", selection: $section) {
                        ForEach(Section.allCases, id: \.self) { Text($0.title).tag($0) }
                    }
                    .pickerStyle(.segmented)
                    .controlSize(.large)
                    .padding(.horizontal, 20)
                    .padding(.top, 8)
                    switch section {
                    case .watching: WatchlistView()
                    case .searches: SavedSearchesView()
                    case .invitations: InvitationsView(session: session, showsAccountLink: true)
                    }
                }
                .background(Color.pePage.ignoresSafeArea())
            }
            .tabHeader()
            .navigationTitle("Saved")
            .navigationDestination(for: ListingRoute.self) { ListingPage(route: $0, api: detailAPI, settings: settings) }
        }
        // A notification, push or link that opens here.
        .onChange(of: navigator.request, initial: true) {
            switch navigator.take(.saved) {
            case .watchlist: section = .watching
            case .savedSearches: section = .searches
            case .invitations: section = .invitations
            default: break
            }
        }
    }
}
