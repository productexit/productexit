import AdminCore
import ProductExitKit
import SwiftUI

/// Draft, preview and publish the legal documents.
struct LegalView: View {
    let env: AdminEnvironment
    @State private var kind = LegalKind.terms
    @State private var confirmation: Confirmation?
    @State private var isEditing = false

    var body: some View {
        LoadedScreen("Legal documents") { [client = env.client] in try await LegalAPI.list(client) } content: { documents, reload in
            let edit = LegalEdit(kind: kind, documents: documents)
            let published = documents.filter { $0.kind == kind && !$0.draft }
            ScreenScroll {
                FilterChips(label: "Document", options: LegalKind.allCases.map { .init(value: $0, title: $0.title) }, selection: $kind)
                SectionCard(title: edit.title, detail: "Each save replaces the draft. Publishing makes a version permanent and starts its effective date.") {
                    if let draft = edit.draft {
                        ValueRow(label: "Takes effect", value: draft.effectiveAt.moment)
                        if draft.requiresReacceptance { Badge("Everyone must accept it again", tone: .amber) }
                        Button("Discard draft…") {
                            confirmation = Confirmation(title: "Discard the draft of \(kind.title) version \(draft.version)?", message: "Its text is lost. Published versions stay as they are.", button: "Discard draft", isDestructive: true) { _ in
                                try await LegalAPI.discard(env.client, id: draft.id)
                            }
                        }
                        .buttonStyle(.brand(.danger))
                    } else {
                        Secondary("There is no draft. Editing starts from the latest version.")
                    }
                }
                SectionCard(title: "Published versions") {
                    if published.isEmpty { Secondary("None yet.") }
                    ForEach(published) { document in
                        VStack(alignment: .leading, spacing: 2) {
                            Text("Version \(document.version)").font(.pe(16, .semibold)).foregroundStyle(Color.peInk)
                            Secondary("Published \(document.publishedAt?.day ?? "") · effective \(document.effectiveAt.day)" + (document.requiresReacceptance ? " · asked for re-acceptance" : ""))
                        }
                    }
                }
                if !edit.preview.isEmpty {
                    Text(edit.draft == nil ? "Latest version" : "Preview").headingStyle().foregroundStyle(Color.peInk).accessibilityAddTraits(.isHeader)
                    MarkdownView(edit.preview).card()
                }
            }
            .actionBar(actions(edit))
            .confirmation($confirmation, reload: reload)
            .fullScreenCover(isPresented: $isEditing) { LegalEditor(client: env.client, edit: edit, reload: reload) }
        }
    }

    private func actions(_ edit: LegalEdit) -> [ActionItem] {
        let write = ActionItem(edit.draft == nil ? "Start a new version" : "Edit draft", "pencil") { isEditing = true }
        guard let draft = edit.draft, edit.canPublish else { return [write] }
        return [write, ActionItem("Publish…", "checkmark.seal") {
            confirmation = Confirmation(
                title: "Publish \(kind.title) version \(draft.version)?",
                message: "It becomes permanent: nobody can change or delete it. It takes effect \(draft.effectiveAt.moment)."
                    + (draft.requiresReacceptance ? " Everyone must accept it again, and every active member is emailed." : ""),
                button: "Publish"
            ) { _ in try await LegalAPI.publish(env.client, id: draft.id) }
        }]
    }
}

private struct LegalEditor: View {
    let client: APIClient
    let reload: Reload
    @State private var edit: LegalEdit
    @State private var selection = NSRange(location: 0, length: 0)
    @State private var isPreviewing = false

    init(client: APIClient, edit: LegalEdit, reload: @escaping Reload) {
        self.client = client
        self.reload = reload
        _edit = State(initialValue: edit)
    }

    var body: some View {
        EditorScreen(
            title: "\(edit.kind.title): \(edit.title.lowercased())", saveTitle: "Save draft", isDirty: edit.isDirty, savesUnchanged: edit.draft == nil,
            canSave: !edit.body.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty, save: { try await LegalAPI.saveDraft(client, edit) }, reload: reload
        ) {
            Picker("Show", selection: $isPreviewing) {
                Text("Write").tag(false)
                Text("Preview").tag(true)
            }
            .pickerStyle(.segmented)
            if isPreviewing {
                MarkdownView(edit.preview).card()
            } else {
                CodeEditor(label: "Text, in Markdown", text: $edit.body, selection: $selection).editorFrame(height: 440)
                if edit.kind == .fees {
                    Secondary("Keep the {{…}} placeholders, such as {{success_fee_percent}} and {{listing_plans}}: they are filled from the live platform settings and billing catalog. Save the draft to preview them.")
                }
            }
            DatePicker("Takes effect", selection: $edit.effectiveAt)
            if edit.kind.canRequireReacceptance {
                Toggle(isOn: $edit.requiresReacceptance) {
                    VStack(alignment: .leading, spacing: 2) {
                        Text("Everyone must accept it again").font(.peBody)
                        Secondary("Needs at least 14 days of notice, and emails every active member.")
                    }
                }
                .tint(.brandFill)
            }
        }
    }
}
