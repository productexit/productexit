import Foundation

/// The blocks of a Markdown document. Text inside one keeps its inline marks, for `AttributedString(markdown:)`.
public enum MarkdownBlock: Equatable, Sendable {
    public struct Item: Equatable, Sendable {
        public let marker: String
        public let level: Int
        public var text: String
        public init(marker: String, level: Int = 0, _ text: String) {
            self.marker = marker
            self.level = level
            self.text = text
        }
    }

    case heading(level: Int, String)
    case paragraph(String)
    case list([Item])
    case quote(String)
    case table(header: [String], rows: [[String]])
    case rule

    /// Everything it says, for search and tests.
    public var allText: String {
        switch self {
        case .heading(_, let text), .paragraph(let text), .quote(let text): text
        case .list(let items): items.map { $0.marker == "•" ? $0.text : "\($0.marker) \($0.text)" }.joined(separator: " ")
        case .table(let header, let rows): ([header] + rows).joined().joined(separator: " ")
        case .rule: ""
        }
    }

    public static func parse(_ source: String) -> [MarkdownBlock] {
        var blocks: [MarkdownBlock] = []
        var isOpen = false // Whether the next plain line carries on the last block.
        let lines = source.replacingOccurrences(of: "\r\n", with: "\n").components(separatedBy: "\n")
        var index = 0
        while index < lines.count {
            let line = lines[index]
            let text = line.trimmingSpaces
            index += 1
            if text.isEmpty { isOpen = false; continue }

            if let match = text.wholeMatch(of: /(#{1,6})\s+(.*?)\s*#*/) {
                blocks.append(.heading(level: match.1.count, String(match.2)))
                isOpen = false
            } else if text.wholeMatch(of: /(-\s*){3,}|(\*\s*){3,}|(_\s*){3,}/) != nil {
                blocks.append(.rule)
                isOpen = false
            } else if text.hasPrefix(">") {
                let quoted = String(text.dropFirst()).trimmingSpaces
                if isOpen, case .quote(let before)? = blocks.last { blocks[blocks.count - 1] = .quote(join(before, quoted)) } else { blocks.append(.quote(quoted)) }
                isOpen = true
            } else if text.hasPrefix("|"), index < lines.count, lines[index].trimmingSpaces.wholeMatch(of: /\|?(\s*:?-+:?\s*\|?)+/) != nil {
                index += 1
                var rows: [[String]] = []
                while index < lines.count, lines[index].trimmingSpaces.hasPrefix("|") {
                    rows.append(cells(lines[index]))
                    index += 1
                }
                blocks.append(.table(header: cells(text), rows: rows))
                isOpen = false
            } else if let match = text.wholeMatch(of: /([-*+]|\d{1,9}[.)])\s+(.*)/) {
                let marker = match.1.first!.isNumber ? match.1.dropLast() + "." : "•"
                let item = Item(marker: String(marker), level: min(line.prefix(while: \.isWhitespace).count / 2, 3), String(match.2))
                if isOpen, case .list(let items)? = blocks.last { blocks[blocks.count - 1] = .list(items + [item]) } else { blocks.append(.list([item])) }
                isOpen = true
            } else if isOpen, let last = blocks.last {
                switch last {
                case .paragraph(let before): blocks[blocks.count - 1] = .paragraph(join(before, text))
                case .quote(let before): blocks[blocks.count - 1] = .quote(join(before, text))
                case .list(var items):
                    items[items.count - 1].text = join(items[items.count - 1].text, text)
                    blocks[blocks.count - 1] = .list(items)
                case .heading, .table, .rule: blocks.append(.paragraph(text))
                }
            } else {
                blocks.append(.paragraph(text))
                isOpen = true
            }
        }
        return blocks
    }

    private static func join(_ before: String, _ after: String) -> String { before.isEmpty ? after : after.isEmpty ? before : before + " " + after }

    private static func cells(_ line: String) -> [String] {
        var line = line.trimmingSpaces
        if line.hasPrefix("|") { line.removeFirst() }
        if line.hasSuffix("|") { line.removeLast() }
        return line.split(separator: "|", omittingEmptySubsequences: false).map { String($0).trimmingSpaces }
    }
}
