import MarketplaceCore
import ProductExitKit
import SwiftUI

/// A success story opened from a link: loads it first.
struct StoryRoute: View {
    @State private var loader: Loader<CaseStudy>

    init(client: APIClient, id: String) {
        _loader = State(initialValue: Loader { try await SoldAPI(client: client).story(id: id) })
    }

    var body: some View {
        LoadableView(loader.state, retry: loader.load) { StoryView(story: $0) }
            .navigationTitle("Success story")
            .navigationBarTitleDisplayMode(.inline)
            .task { await loader.loadIfNeeded() }
    }
}

/// A success story both sides agreed to publish, with the deal's timeline.
struct StoryView: View {
    let story: CaseStudy

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 20) {
                Text(story.headline).displayStyle(32).foregroundStyle(Color.peInk).accessibilityAddTraits(.isHeader)
                Text(story.outcome()).foregroundStyle(Color.peTextSecondary)
                NavigationLink { SaleView(sale: story.sale) } label: {
                    Text("See the sale").font(.pe(16, .semibold)).foregroundStyle(Color.brand).frame(minHeight: 44)
                }
                ForEach(Array(story.paragraphs.enumerated()), id: \.offset) { _, paragraph in
                    Text(paragraph).font(.pe(17)).foregroundStyle(Color.peInk).fixedSize(horizontal: false, vertical: true)
                }
                ForEach(Array(story.quotes.enumerated()), id: \.offset) { _, quote in
                    HStack(alignment: .top, spacing: 14) {
                        RoundedRectangle(cornerRadius: 2).fill(Color.brand).frame(width: 4).accessibilityHidden(true)
                        VStack(alignment: .leading, spacing: 6) {
                            Text("“\(quote.text)”").font(.pe(19)).foregroundStyle(Color.peInk)
                            Text(quote.byline).font(.peSmall).foregroundStyle(Color.peTextSecondary)
                        }
                        .fixedSize(horizontal: false, vertical: true)
                    }
                    .accessibilityElement(children: .combine)
                }
                if !story.timeline.isEmpty { timeline }
            }
            .frame(maxWidth: 720, alignment: .leading)
            .padding(20)
            .frame(maxWidth: .infinity)
        }
        .background(Color.pePage.ignoresSafeArea())
        .font(.peBody)
        .navigationTitle("Success story")
        .navigationBarTitleDisplayMode(.inline)
    }

    private var timeline: some View {
        VStack(alignment: .leading, spacing: 12) {
            Text("How the deal went").headingStyle(22).accessibilityAddTraits(.isHeader)
            ForEach(Array(story.timeline.enumerated()), id: \.offset) { _, event in
                HStack(alignment: .firstTextBaseline, spacing: 12) {
                    Circle().fill(Color.brand).frame(width: 10, height: 10).accessibilityHidden(true)
                    VStack(alignment: .leading, spacing: 2) {
                        Text(event.label).font(.pe(16, .semibold)).foregroundStyle(Color.peInk)
                        Text(event.at.formatted(date: .abbreviated, time: .omitted)).font(.peSmall)
                            .foregroundStyle(Color.peTextSecondary)
                    }
                }
                .accessibilityElement(children: .combine)
            }
        }
    }
}
