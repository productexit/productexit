import MarketplaceCore
import ProductExitKit
import SwiftUI

/// The Terms, the Privacy Policy or another legal document, as text that grows with the person's text size.
/// Put it in a `NavigationStack`: links to other documents open on top of it.
struct LegalDocumentView: View {
    private struct Page: Sendable {
        let document: LegalDocument
        let text: LegalText
    }

    private let client: APIClient
    @State private var loader: Loader<Page>
    @State private var linked: LegalKind?
    @Environment(\.apiBaseURL) private var baseURL

    /// - Parameter version: nil for the one in force.
    init(client: APIClient, kind: LegalKind, version: Int? = nil) {
        self.client = client
        _loader = State(initialValue: Loader {
            let document = try await LegalAPI(client: client).document(kind: kind, version: version)
            return Page(document: document, text: LegalText(markdown: document.body))
        })
    }

    var body: some View {
        LoadableView(loader.state, retry: loader.load) { page in
            ScrollView {
                // Not lazy, so VoiceOver can list every heading.
                VStack(alignment: .leading, spacing: 16) {
                    ForEach(page.text.blocks) { LegalBlockView(block: $0) }
                    Hairline().padding(.top, 16)
                    Text("Version \(page.document.version), effective \(page.document.effectiveAt.formatted(date: .long, time: .omitted))")
                        .font(.peSmall)
                        .foregroundStyle(Color.peTextSecondary)
                }
                .frame(maxWidth: 680, alignment: .leading)
                .padding(24)
                .frame(maxWidth: .infinity)
            }
        }
        .background(Color.peSurface.ignoresSafeArea())
        .navigationTitle(loader.state.value?.document.title ?? "")
        .navigationBarTitleDisplayMode(.inline)
        .environment(\.openURL, OpenURLAction { url in
            if let kind = LegalKind(link: url) {
                linked = kind
                return .handled
            }
            // Other links without a host are to the website, which is where the API is.
            return .systemAction(URL(string: url.relativeString, relativeTo: baseURL)?.absoluteURL ?? url)
        })
        .navigationDestination(item: $linked) { LegalDocumentView(client: client, kind: $0) }
        .task { await loader.loadIfNeeded() }
    }
}

/// One block of markdown from `LegalText`, in the brand's type. Guides use it too.
struct LegalBlockView: View {
    let block: LegalText.Block

    var body: some View {
        if block.isQuote {
            content
                .padding(16)
                .frame(maxWidth: .infinity, alignment: .leading)
                .background(Color.peInset, in: .rect(cornerRadius: 10))
                .overlay { RoundedRectangle(cornerRadius: 10).strokeBorder(Color.peBorder) }
        } else {
            content
        }
    }

    @ViewBuilder
    private var content: some View {
        switch block.kind {
        case .heading(let level, let text):
            Text(text)
                .headingStyle(level == 1 ? 30 : level == 2 ? 22 : 18)
                .foregroundStyle(Color.peInk)
                .fixedSize(horizontal: false, vertical: true)
                .padding(.top, level == 1 ? 0 : 12)
                .accessibilityAddTraits(.isHeader)
        case .paragraph(let text):
            LegalProse(text)
        case .listItem(let marker, let depth, let text):
            HStack(alignment: .firstTextBaseline, spacing: 10) {
                // The marker keeps its room in a further paragraph of the item.
                Text(marker ?? "•").foregroundStyle(Color.peTextSecondary)
                    .opacity(marker == nil ? 0 : 1)
                    .accessibilityHidden(marker == nil || marker == "•")
                LegalProse(text)
            }
            .font(.peBody)
            .padding(.leading, CGFloat(min(depth, 3)) * 20)
        case .code(let text):
            Text(text).font(.peMono(14)).foregroundStyle(Color.peTextSecondary)
        case .table(let table):
            LegalTable(table: table)
        case .rule:
            Hairline()
        }
    }
}

/// Text with its bold words, code and links drawn in the brand's type.
private struct LegalProse: View {
    private let text: AttributedString

    init(_ text: AttributedString, weight: BrandFonts.Weight = .regular) {
        var styled = text
        styled.font = .pe(16, weight)
        for run in text.runs {
            if run.inlinePresentationIntent?.contains(.stronglyEmphasized) == true { styled[run.range].font = .pe(16, .semibold) }
            if run.inlinePresentationIntent?.contains(.code) == true { styled[run.range].font = .peMono(15) }
            if run.link != nil {
                styled[run.range].foregroundColor = .brand
                styled[run.range].underlineStyle = .single
            }
        }
        self.text = styled
    }

    var body: some View {
        Text(text)
            .lineSpacing(4)
            .foregroundStyle(Color.peTextSecondary)
            .fixedSize(horizontal: false, vertical: true)
            .frame(maxWidth: .infinity, alignment: .leading)
    }
}

/// A phone is too narrow for columns, above all with large text, so each row is a group with its cells labelled.
private struct LegalTable: View {
    let table: LegalText.Table

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            if table.rows.isEmpty {
                VStack(alignment: .leading, spacing: 10) {
                    ForEach(Array(table.header.enumerated()), id: \.offset) { LegalProse($1, weight: .semibold) }
                }
                .padding(16)
            }
            ForEach(Array(table.rows.enumerated()), id: \.offset) { index, row in
                if index > 0 { Hairline() }
                VStack(alignment: .leading, spacing: 10) {
                    ForEach(Array(zip(table.header, row).enumerated()), id: \.offset) { column, cell in
                        VStack(alignment: .leading, spacing: 2) {
                            Text(cell.0).font(.pe(13, .medium, relativeTo: .footnote)).foregroundStyle(Color.peTextMuted)
                            LegalProse(cell.1, weight: column == 0 ? .semibold : .regular)
                        }
                    }
                }
                .padding(16)
                .accessibilityElement(children: .combine)
            }
        }
        .card(padding: 0)
    }
}
