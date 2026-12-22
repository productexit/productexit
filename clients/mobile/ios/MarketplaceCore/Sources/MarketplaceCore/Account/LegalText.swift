import Foundation

/// A legal document's markdown as a list of blocks to draw one under another. Foundation parses it; this puts its runs
/// of text back together into blocks. HTML shows as text, as it must never run.
public struct LegalText: Sendable {
    public struct Table: Sendable {
        public let header: [AttributedString]
        /// As many cells as the header has. An empty cell is empty text.
        public let rows: [[AttributedString]]
    }

    public struct Block: Identifiable, Sendable {
        public enum Kind: Sendable {
            case heading(level: Int, AttributedString)
            case paragraph(AttributedString)
            /// `marker` is nil for a further paragraph of the same item. `depth` is 0 for a list that isn't in another.
            case listItem(marker: String?, depth: Int, AttributedString)
            case code(String)
            case table(Table)
            case rule
        }

        public let id: Int
        public let kind: Kind
        public let isQuote: Bool
    }

    public let blocks: [Block]

    public init(markdown: String) { self.init(markdown: markdown, cleaning: { _ in }) }

    /// - Parameter cleaning: changes the parsed text before it is put into blocks, such as to drop what mustn't show.
    init(markdown: String, cleaning: (inout AttributedString) -> Void) {
        guard var text = try? AttributedString(
            markdown: markdown, options: .init(allowsExtendedAttributes: false, interpretedSyntax: .full)
        ) else {
            // Better plain than missing.
            blocks = [Block(id: 0, kind: .paragraph(AttributedString(markdown)), isQuote: false)]
            return
        }
        cleaning(&text)
        var builder = Builder()
        for (intent, range) in text.runs[\.presentationIntent] {
            builder.add(AttributedString(text[range]), intent?.components ?? [])
        }
        builder.endTable()
        blocks = builder.blocks
    }

    private struct Builder {
        typealias Component = PresentationIntent.IntentType

        var blocks: [Block] = []
        private var tableID: Int?
        private var tableIsQuote = false
        private var columns = 0
        /// The header is row 0.
        private var cells: [[AttributedString]] = []
        private var markedItems: Set<Int> = []

        /// - Parameter components: what the text is in, innermost first.
        mutating func add(_ text: AttributedString, _ components: [Component]) {
            let isQuote = components.contains { $0.kind == .blockQuote }
            if addCell(text, components, isQuote: isQuote) { return }
            endTable()
            append(kind(of: text, components), isQuote: isQuote)
        }

        mutating func endTable() {
            guard tableID != nil else { return }
            append(.table(Table(header: cells.first ?? [], rows: Array(cells.dropFirst()))), isQuote: tableIsQuote)
            tableID = nil
            cells = []
        }

        private mutating func append(_ kind: Block.Kind, isQuote: Bool) {
            blocks.append(Block(id: blocks.count, kind: kind, isQuote: isQuote))
        }

        private mutating func addCell(_ text: AttributedString, _ components: [Component], isQuote: Bool) -> Bool {
            var id: Int?, row = 0, column = 0, width = 0
            for component in components {
                switch component.kind {
                case .table(let columns): (id, width) = (component.identity, columns.count)
                case .tableRow(let index): row = index
                case .tableCell(let index): column = index
                default: break
                }
            }
            guard let id else { return false }
            if id != tableID {
                endTable()
                (tableID, tableIsQuote, columns) = (id, isQuote, width)
            }
            // Empty cells have no text, so they are never reported: make room for them.
            while cells.count <= row { cells.append(Array(repeating: AttributedString(), count: columns)) }
            if column < columns { cells[row][column] += text }
            return true
        }

        private mutating func kind(of text: AttributedString, _ components: [Component]) -> Block.Kind {
            for component in components {
                switch component.kind {
                case .header(let level): return .heading(level: level, text)
                case .thematicBreak: return .rule
                case .codeBlock: return .code(String(text.characters).trimmingCharacters(in: .newlines))
                default: break
                }
            }
            guard let item = components.firstIndex(where: { if case .listItem = $0.kind { true } else { false } }),
                  case .listItem(let ordinal) = components[item].kind
            else { return .paragraph(text) }
            let isOrdered = components[item...].dropFirst().first?.kind == .orderedList
            let depth = components[item...].count { if case .listItem = $0.kind { true } else { false } } - 1
            let isFirst = markedItems.insert(components[item].identity).inserted
            return .listItem(marker: isFirst ? (isOrdered ? "\(ordinal)." : "•") : nil, depth: depth, text)
        }
    }
}

extension LegalText.Block {
    /// The words in it, for tests.
    var plainText: String {
        func plain(_ text: AttributedString) -> String { String(text.characters) }
        return switch kind {
        case .heading(_, let text), .paragraph(let text), .listItem(_, _, let text): plain(text)
        case .code(let text): text
        case .table(let table): ([table.header] + table.rows).map { $0.map(plain).joined(separator: " ") }.joined(separator: "\n")
        case .rule: ""
        }
    }
}
