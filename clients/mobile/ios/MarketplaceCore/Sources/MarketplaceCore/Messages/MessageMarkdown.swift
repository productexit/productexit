import Foundation

/// A message's markdown, as the website shows it: bold, italic, lists, quotes, code and links. Never images, since a
/// remote image would tell its host who read the message, and never raw HTML, which shows as the text it is.
public enum MessageMarkdown {
    /// Schemes a link may have. Anything else stays as its words, without the link.
    static let linkSchemes: Set<String> = ["http", "https", "mailto"]

    /// Blocks to draw one under another, parsed as legal documents are. Links in them are for Safari.
    public static func blocks(_ markdown: String) -> [LegalText.Block] {
        LegalText(markdown: markdown, cleaning: clean).blocks.filter { block in
            switch block.kind {
            case .paragraph(let text), .listItem(marker: _, depth: _, let text), .heading(level: _, let text):
                // What only held an image.
                !String(text.characters).trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
            default: true
            }
        }
    }

    /// One plain line for the inbox: no markdown, at most `limit` characters.
    public static func preview(_ markdown: String, limit: Int = 90) -> String {
        var text = markdown
        let rules: [(String, String)] = [
            (#"```[\s\S]*?```"#, " code "),
            (#"!?\[([^\]]*)\]\([^)]*\)"#, "$1"),
            (#"(?m)^\s{0,3}(#{1,6}|>|[-*+]|\d+\.)\s+"#, ""),
            (#"[*_`~]"#, ""),
            (#"\s+"#, " "),
        ]
        for (pattern, template) in rules {
            text = text.replacingOccurrences(of: pattern, with: template, options: .regularExpression)
        }
        text = text.trimmingCharacters(in: .whitespaces)
        guard text.count > limit else { return text }
        return String(text.prefix(limit - 1)).trimmingCharacters(in: .whitespaces) + "…"
    }

    private static func clean(_ text: inout AttributedString) {
        // Images go with their words, as on the website.
        if text.runs.contains(where: { $0.imageURL != nil }) {
            var kept = AttributedString()
            for run in text.runs where run.imageURL == nil { kept += text[run.range] }
            text = kept
        }
        let refused = text.runs.filter { run in run.link.map { !linkSchemes.contains($0.scheme?.lowercased() ?? "") } ?? false }
        for range in refused.map(\.range) { text[range].link = nil }
        linkBareAddresses(&text)
    }

    /// The website turns a written address into a link, so the app does too. Not in code, and not in a link already.
    private static func linkBareAddresses(_ text: inout AttributedString) {
        guard let detector = try? NSDataDetector(types: NSTextCheckingResult.CheckingType.link.rawValue) else { return }
        var found: [(Range<AttributedString.Index>, URL)] = []
        for run in text.runs where run.link == nil && run.inlinePresentationIntent?.contains(.code) != true {
            let words = String(text[run.range].characters)
            for match in detector.matches(in: words, range: NSRange(words.startIndex..., in: words)) {
                guard let url = match.url, ["http", "https"].contains(url.scheme?.lowercased() ?? ""),
                      let match = Range(match.range, in: words) else { continue }
                let start = words.distance(from: words.startIndex, to: match.lowerBound)
                let lower = text.characters.index(run.range.lowerBound, offsetBy: start)
                let upper = text.characters.index(lower, offsetBy: words[match].count)
                found.append((lower..<upper, url))
            }
        }
        for (range, url) in found { text[range].link = url }
    }
}
