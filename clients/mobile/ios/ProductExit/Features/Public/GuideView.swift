import MarketplaceCore
import ProductExitKit
import SwiftUI

/// One guide, as text that grows with the person's text size. Links to the app's own public pages open here; the rest
/// in Safari. Images and HTML are never shown.
struct GuideView: View {
    private struct Page: Sendable {
        let guide: Guide
        let text: LegalText
    }

    private let summary: GuideSummary?
    @State private var loader: Loader<Page>
    @State private var linked: PublicPage?

    /// - Parameter summary: from the list, to show its title while the text loads.
    init(client: APIClient, slug: String, summary: GuideSummary? = nil) {
        self.summary = summary
        _loader = State(initialValue: Loader {
            let guide = try await GuidesAPI(client: client).guide(slug: slug)
            return Page(guide: guide, text: LegalText(markdown: guide.body))
        })
    }

    var body: some View {
        LoadableView(loader.state, retry: loader.load) { page in
            ScrollView {
                // Not lazy, so VoiceOver can list every heading.
                VStack(alignment: .leading, spacing: 16) {
                    Text(page.guide.summary.title).displayStyle(32).foregroundStyle(Color.peInk)
                        .accessibilityAddTraits(.isHeader)
                    Text(byline(page.guide.summary)).font(.peSmall).foregroundStyle(Color.peTextSecondary)
                    Text(page.guide.summary.description).font(.pe(19)).foregroundStyle(Color.peTextSecondary)
                        .fixedSize(horizontal: false, vertical: true)
                    Hairline()
                    ForEach(page.text.blocks) { LegalBlockView(block: $0) }
                }
                .frame(maxWidth: 680, alignment: .leading)
                .padding(24)
                .frame(maxWidth: .infinity)
            }
            .refreshable { await loader.load() }
        }
        .background(Color.peSurface.ignoresSafeArea())
        .navigationTitle(loader.state.value?.guide.summary.title ?? summary?.title ?? "Guide")
        .navigationBarTitleDisplayMode(.inline)
        .modifier(PublicLinks(page: $linked))
        .task { await loader.loadIfNeeded() }
    }

    private func byline(_ guide: GuideSummary) -> String {
        ["By \(guide.author)", guide.dateText()].compactMap { $0 }.joined(separator: " · ")
    }
}
