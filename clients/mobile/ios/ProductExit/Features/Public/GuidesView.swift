import MarketplaceCore
import ProductExitKit
import SwiftUI

/// Every guide, newest first. Works signed out.
struct GuidesView: View {
    private let client: APIClient
    @State private var loader: Loader<[GuideSummary]>

    init(client: APIClient) {
        self.client = client
        _loader = State(initialValue: Loader { try await GuidesAPI(client: client).list() })
    }

    var body: some View {
        LoadableView(
            list: loader.state,
            empty: EmptyMessage(title: "No guides yet", message: "Guides appear here when they are published. Pull down to check again.",
                                systemImage: "book"),
            retry: loader.load
        ) { guides in
            List {
                Section {
                    ForEach(guides) { guide in
                        NavigationLink { GuideView(client: client, slug: guide.slug, summary: guide) } label: { GuideRow(guide: guide) }
                    }
                } header: {
                    Text("Valuation, due diligence, deal structure, escrow and handover, written for first-time sellers and buyers.")
                        .font(.peSmall)
                        .textCase(nil)
                }
            }
        }
        .refreshable { await loader.load() }
        .navigationTitle("Guides")
        .task { await loader.loadIfNeeded() }
    }
}

private struct GuideRow: View {
    let guide: GuideSummary

    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            let byline = guide.byline()
            if !byline.isEmpty { Text(byline).font(.peSmall).foregroundStyle(Color.peTextSecondary) }
            Text(guide.title).font(.pe(17, .semibold)).foregroundStyle(Color.peInk)
            Text(guide.description).font(.peSmall).foregroundStyle(Color.peTextSecondary)
        }
        .padding(.vertical, 4)
        .accessibilityElement(children: .combine)
    }
}
