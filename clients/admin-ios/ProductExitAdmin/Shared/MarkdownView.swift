import AdminCore
import ProductExitKit
import SwiftUI

/// A Markdown document as the website lays it out. No images or raw HTML.
struct MarkdownView: View {
    private let blocks: [MarkdownBlock]
    init(_ source: String) { blocks = MarkdownBlock.parse(source) }

    var body: some View {
        LazyVStack(alignment: .leading, spacing: 14) {
            ForEach(Array(blocks.enumerated()), id: \.offset) { _, block in view(block) }
        }
        .textSelection(.enabled)
    }

    @ViewBuilder private func view(_ block: MarkdownBlock) -> some View {
        switch block {
        case .heading(let level, let text):
            inline(text).headingStyle(level == 1 ? 26 : level == 2 ? 21 : 18).foregroundStyle(Color.peInk).padding(.top, level == 1 ? 0 : 8).accessibilityAddTraits(.isHeader)
        case .paragraph(let text): inline(text).font(.peBody).foregroundStyle(Color.peTextSecondary)
        case .list(let items):
            VStack(alignment: .leading, spacing: 6) {
                ForEach(Array(items.enumerated()), id: \.offset) { _, item in
                    HStack(alignment: .firstTextBaseline, spacing: 8) {
                        Text(item.marker).font(.peBody).foregroundStyle(Color.peTextMuted)
                        inline(item.text).font(.peBody).foregroundStyle(Color.peTextSecondary)
                    }
                    .padding(.leading, CGFloat(item.level) * 20)
                    .accessibilityElement(children: .combine)
                }
            }
        case .quote(let text):
            inline(text).font(.peBody).foregroundStyle(Color.peInk).padding(12).frame(maxWidth: .infinity, alignment: .leading)
                .background(Color.warningTint, in: .rect(cornerRadius: 10))
        case .table(let header, let rows): table(header, rows)
        case .rule: Hairline()
        }
    }

    /// A row at a time, with each cell under its column's name: a phone is too narrow for a grid of sentences.
    private func table(_ header: [String], _ rows: [[String]]) -> some View {
        VStack(alignment: .leading, spacing: 0) {
            ForEach(Array(rows.enumerated()), id: \.offset) { index, row in
                if index > 0 { Hairline() }
                VStack(alignment: .leading, spacing: 8) {
                    ForEach(Array(row.enumerated()), id: \.offset) { column, cell in
                        VStack(alignment: .leading, spacing: 2) {
                            if column < header.count { inline(header[column]).font(.peCaption).foregroundStyle(Color.peTextMuted) }
                            inline(cell).font(.peBody).foregroundStyle(Color.peInk)
                        }
                    }
                }
                .padding(12)
                .accessibilityElement(children: .combine)
            }
        }
        .overlay { RoundedRectangle(cornerRadius: 10).strokeBorder(Color.peBorderStrong) }
    }

    private func inline(_ text: String) -> Text {
        Text((try? AttributedString(markdown: text, options: .init(interpretedSyntax: .inlineOnlyPreservingWhitespace))) ?? AttributedString(text))
    }
}
