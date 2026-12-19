import AdminCore
import Foundation
import ProductExitKit
import Testing

struct EmailTests {
    @Test func placeholdersGoWhereTheCursorIs() {
        let middle = TextInsertion.insert("{{.Name}}", into: "Hi , welcome", at: NSRange(location: 3, length: 0))
        #expect(middle.text == "Hi {{.Name}}, welcome")
        #expect(middle.cursor == NSRange(location: 12, length: 0))
        #expect(TextInsertion.insert("X", into: "a😀b", at: NSRange(location: 3, length: 1)).text == "a😀X") // Replaces a selection, counted as the text view does.
        #expect(TextInsertion.insert("X", into: "ab", at: NSRange(location: 99, length: 4)).text == "abX")
    }

    private let template = """
    {"key":"welcome","name":"Welcome","description":"D","variables":[{"name":"Name","help":"Their name"}],"subject":"S","body":"B","defaultSubject":"S","defaultBody":"B","customized":true,"updatedAt":null}
    """

    @Test func requests() async throws {
        let api = FakeAPI { [template] sent in
            .ok(sent.path.hasSuffix("preview") ? #"{"subject":"S1","body":"B1"}"# : sent.path.hasSuffix("test") ? #"{"sentTo":"a@x.test"}"#
                : sent.path.hasSuffix("requeue") ? #"{"requeued":2}"# : sent.path.hasSuffix("deliveries") ? #"{"deliveries":[]}"#
                : #"{"templates":[\#(template)],"emailConfigured":false}"#)
        }
        let client = api.client
        #expect(try await EmailsAPI.templates(client).templates[0].variables[0].placeholder == "{{.Name}}")
        try await EmailsAPI.save(client, key: "welcome", subject: "S", body: "B")
        try await EmailsAPI.reset(client, key: "welcome")
        #expect(try await EmailsAPI.preview(client, key: "welcome", subject: "S", body: "B").body == "B1")
        #expect(try await EmailsAPI.sendTest(client, key: "welcome", subject: "S", body: "B") == "a@x.test")
        _ = try await EmailsAPI.deliveries(client, template: "welcome")
        #expect(try await EmailsAPI.requeue(client, .one("e")) == "2 emails were requeued.")
        _ = try await EmailsAPI.requeue(client, .allFailed(template: "welcome"))
        let text = #"{"body":"B","subject":"S"}"#
        #expect(api.sent.map { "\($0.line) \($0.query ?? "")\($0.json)" } == [
            "GET /admin/email-templates ", "PUT /admin/email-templates/welcome \(text)", "DELETE /admin/email-templates/welcome ",
            "POST /admin/email-templates/welcome/preview \(text)", "POST /admin/email-templates/welcome/test \(text)", "GET /admin/email-deliveries template=welcome",
            #"POST /admin/email-deliveries/requeue {"ids":["e"]}"#, #"POST /admin/email-deliveries/requeue {"template":"welcome"}"#,
        ])
    }
}

struct LegalTests {
    private func document(_ kind: String, version: Int, draft: Bool) -> String {
        """
        {"id":"\(kind)\(version)","version":\(version),"effectiveAt":"2026-12-01T10:00:00Z","publishedAt":null,"requiresReacceptance":false,"kind":"\(kind)","title":"T","body":"B\(version)","renderedBody":"R","draft":\(draft)}
        """
    }

    private let now = Date(timeIntervalSince1970: 1_797_000_000)

    @Test func startsFromTheDraftOrTheLatestVersion() throws {
        let documents: [LegalDocument] = try decode("[\(document("terms", version: 2, draft: true)),\(document("terms", version: 1, draft: false)),\(document("fees", version: 4, draft: false))]")
        let terms = LegalEdit(kind: .terms, documents: documents, now: now)
        #expect(terms.draft?.version == 2)
        #expect(terms.body == "B2" && terms.title == "Draft of version 2")
        #expect(!terms.isDirty)
        let fees = LegalEdit(kind: .fees, documents: documents, now: now)
        #expect(fees.draft == nil && fees.body == "B4" && fees.title == "Start a new version")
        #expect(fees.effectiveAt == now.addingTimeInterval(15 * 86_400))
    }

    /// What is published is the saved draft, not what is on screen.
    @Test func unsavedChangesBlockPublishing() throws {
        var edit = LegalEdit(kind: .terms, documents: try decode("[\(document("terms", version: 2, draft: true))]"), now: now)
        #expect(edit.canPublish)
        edit.body += "x"
        #expect(edit.isDirty && !edit.canPublish)
        #expect(edit.preview == "B2x")
        edit.body = "B2"
        #expect(edit.preview == "R") // The server fills the placeholders of the saved text.
    }

    @Test func onlyTermsAndPrivacyAskForAcceptance() async throws {
        #expect(LegalKind.allCases.filter(\.canRequireReacceptance) == [.terms, .privacy])
        var edit = LegalEdit(kind: .fees, documents: [], now: now)
        edit.body = "B"
        edit.requiresReacceptance = true
        let api = FakeAPI()
        try await LegalAPI.saveDraft(api.client, edit)
        try await LegalAPI.publish(api.client, id: "1")
        try await LegalAPI.discard(api.client, id: "1")
        #expect(api.sent.map { "\($0.line) \($0.json)" } == [
            #"PUT /admin/legal {"body":"B","effectiveAt":"2026-12-26T14:40:00Z","kind":"fees","requiresReacceptance":false}"#, "POST /admin/legal/1/publish ", "DELETE /admin/legal/1 ",
        ])
    }

    @MainActor @Test func aRefusalNamesWhatIsMissing() async {
        let runner = ActionRunner()
        await runner.run { throw APIError.response(.init(status: 409, code: "LEGAL_HAS_PLACEHOLDERS", message: "Fill the blanks.", missing: ["[COMPANY]", "{{nope}}"])) }
        #expect(runner.error == "Fill the blanks.\n[COMPANY]\n{{nope}}")
    }
}

struct MarkdownTests {
    @Test func blocks() {
        let blocks = MarkdownBlock.parse("""
        # Title
        Some text
        that wraps.

        - one
          still one
        - two

        3. three
        4. four

        > **Draft**
        > more

        | A | B |
        |---|:-:|
        | 1 | `x` |

        ---
        End
        """)
        #expect(blocks == [
            .heading(level: 1, "Title"), .paragraph("Some text that wraps."), .list([.init(marker: "•", "one still one"), .init(marker: "•", "two")]),
            .list([.init(marker: "3.", "three"), .init(marker: "4.", "four")]), .quote("**Draft** more"), .table(header: ["A", "B"], rows: [["1", "`x`"]]), .rule, .paragraph("End"),
        ])
    }

    @Test func nestedAndEdgeCases() {
        #expect(MarkdownBlock.parse("- a\n  - b") == [.list([.init(marker: "•", "a"), .init(marker: "•", level: 1, "b")])])
        #expect(MarkdownBlock.parse("") == [])
        #expect(MarkdownBlock.parse("a | b") == [.paragraph("a | b")])
        #expect(MarkdownBlock.parse("#hash and 1.5 and -x") == [.paragraph("#hash and 1.5 and -x")])
    }

    /// The real documents: nothing dropped on the way to the screen.
    @Test func noTextOfTheLegalDocumentsIsLost() throws {
        let root = URL(filePath: #filePath).deletingLastPathComponent().appending(path: "../../../../../server/migrations")
        let sql = try String(contentsOf: root.appending(path: "095_legal_complete_text.sql"), encoding: .utf8)
        func words(_ text: String) -> [String] { text.split { !$0.isLetter && !$0.isNumber }.map(String.init) }
        let bodies = sql.components(separatedBy: "$md$").enumerated().filter { $0.offset % 2 == 1 }.map(\.element)
        #expect(bodies.count == 3)
        for body in bodies {
            let blocks = MarkdownBlock.parse(body)
            #expect(blocks.count > 40)
            #expect(words(blocks.map(\.allText).joined(separator: " ")) == words(body))
        }
        #expect(bodies.flatMap(MarkdownBlock.parse).contains { if case .table = $0 { true } else { false } })
    }
}
