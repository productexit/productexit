import Foundation
import ProductExitKit
import Testing
@testable import MarketplaceCore

@Suite struct LegalTests {
    /// The bodies in migration 095: terms, privacy, acceptable use.
    private static func shippedBodies() throws -> [String] {
        let file = repository.appending(path: "server/migrations/095_legal_complete_text.sql")
        let parts = try String(contentsOf: file, encoding: .utf8).components(separatedBy: "$md$")
        return stride(from: 1, to: parts.count, by: 2).map { parts[$0] }
    }

    /// Letters, digits and punctuation in order, without spaces and the characters markdown uses.
    private func essence(_ text: String) -> String { String(text.filter { !$0.isWhitespace && !"#>*|-[]".contains($0) }) }

    @Test func noTextIsLostFromTheShippedDocuments() throws {
        let bodies = try Self.shippedBodies()
        #expect(bodies.count == 3)
        for body in bodies {
            let source = body.replacing(/\]\([^)]*\)/, with: "]")
            let shown = LegalText(markdown: body).blocks.map(\.plainText).joined(separator: "\n")
            #expect(essence(shown) == essence(source))
            #expect(essence(shown).count > 5000)
        }
    }

    @Test func theShippedDocumentsKeepTheirShape() throws {
        let bodies = try Self.shippedBodies()
        for body in bodies {
            let blocks = LegalText(markdown: body).blocks
            let lines = body.split(separator: "\n")
            func count(_ matches: (LegalText.Block.Kind) -> Bool) -> Int { blocks.filter { matches($0.kind) }.count }
            #expect(count { if case .heading = $0 { true } else { false } } == lines.count { $0.hasPrefix("#") })
            #expect(count { if case .listItem = $0 { true } else { false } } == lines.count { $0.hasPrefix("- ") })
            #expect(blocks.filter(\.isQuote).count == lines.count { $0.hasPrefix(">") })
            let rows = blocks.reduce(0) { if case .table(let table) = $1.kind { $0 + table.rows.count + 2 } else { $0 } }
            #expect(rows == lines.count { $0.hasPrefix("|") })
        }
    }

    @Test func readsEachKindOfBlock() {
        let text = LegalText(markdown: """
            # Title
            One **bold** line
            that wraps, with [terms](/legal/terms) and a@b.test.

            - first
              - inner

                more
            3. third

            > quoted

            | A | B |
            |---|---|
            | | `b1` |
            | a2 | b2 |

            ---
            """)
        #expect(text.blocks.map(\.description) == [
            "h1 Title", "p One bold line that wraps, with terms and a@b.test.", "li0 • first", "li1 • inner", "li1  more",
            "li0 3. third", "> p quoted", "table A,B / ,b1 / a2,b2", "rule",
        ])
        guard case .paragraph(let paragraph) = text.blocks[1].kind else { Issue.record("no paragraph"); return }
        #expect(paragraph.runs.compactMap(\.link).map(\.absoluteString) == ["/legal/terms", "mailto:a@b.test"])
        #expect(paragraph.runs.contains { $0.inlinePresentationIntent == .stronglyEmphasized })
    }

    @Test func aTableWithoutRowsKeepsItsHeader() {
        #expect(LegalText(markdown: "| A | B |\n|---|---|").blocks.map(\.description) == ["table A,B"])
    }

    @Test func htmlIsShownAsTextAndNothingIsEmpty() {
        #expect(LegalText(markdown: "<div>kept</div>").blocks.map(\.plainText).joined().contains("kept"))
        #expect(LegalText(markdown: "").blocks.isEmpty)
    }

    @Test(arguments: [
        ("/legal/acceptable-use", LegalKind.acceptableUse), ("/legal/terms", .terms), ("https://x.test/legal/fees", nil),
        ("/legal/other", nil), ("/pricing", nil), ("mailto:a@b.test", nil),
    ] as [(String, LegalKind?)])
    func linksBetweenDocuments(_ link: String, _ kind: LegalKind?) throws {
        #expect(LegalKind(link: try #require(URL(string: link))) == kind)
    }

    @MainActor @Test func asksForTheRightAddresses() async throws {
        let server = FakeServer()
        let api = LegalAPI(client: server.session().client)
        #expect(try await api.current().map(\.kind) == [.fees, .terms, .privacy])
        let document = HTTPResponse.json(##"{"document":{"kind":"acceptable_use","title":"Acceptable Use Policy","version":2,"effectiveAt":"2026-12-19T11:24:48Z","body":"# Hi","extra":1}}"##)
        server["/api/v1/legal/acceptable-use"] = document
        server["/api/v1/legal/acceptable-use/versions/2"] = document
        #expect(try await api.document(kind: .acceptableUse).body == "# Hi")
        #expect(try await api.document(kind: .acceptableUse, version: 2).version == 2)
    }
}

extension LegalText.Block: CustomStringConvertible {
    public var description: String {
        let text = switch kind {
        case .heading(let level, _): "h\(level) \(plainText)"
        case .paragraph: "p \(plainText)"
        case .listItem(let marker, let depth, _): "li\(depth) \(marker ?? "") \(plainText)"
        case .code: "code \(plainText)"
        case .table(let table):
            "table " + ([table.header] + table.rows).map { $0.map { String($0.characters) }.joined(separator: ",") }.joined(separator: " / ")
        case .rule: "rule"
        }
        return (isQuote ? "> " : "") + text
    }
}
