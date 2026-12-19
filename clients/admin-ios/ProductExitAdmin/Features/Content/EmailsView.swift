import AdminCore
import ProductExitKit
import SwiftUI

/// The emails people receive, and what has been sent lately.
struct EmailsView: View {
    let env: AdminEnvironment
    @State private var tab = Tab.templates

    private enum Tab: Hashable { case templates, deliveries }

    var body: some View {
        ZStack {
            switch tab {
            case .templates: TemplatesList(client: env.client)
            case .deliveries: DeliveriesList(client: env.client)
            }
        }
        .safeAreaInset(edge: .top, spacing: 0) {
            Picker("Show", selection: $tab) {
                Text("Templates").tag(Tab.templates)
                Text("Deliveries").tag(Tab.deliveries)
            }
            .pickerStyle(.segmented)
            .frame(maxWidth: 720)
            .padding(.horizontal, 20)
            .padding(.vertical, 8)
            .frame(maxWidth: .infinity)
            .background(Color.pePage)
        }
    }
}

private struct TemplatesList: View {
    let client: APIClient
    @State private var editing: EmailTemplate?
    @State private var text = ""

    var body: some View {
        LoadedScreen("Email") { [client] in try await EmailsAPI.templates(client) } content: { list, reload in
            ScreenScroll {
                if !list.emailConfigured { Notice("Email isn't set up yet, so nothing is being sent. Add SMTP details under Integrations.", tone: .warning) }
                SearchBox(prompt: "Find a template", text: $text)
                let shown = list.templates.filter { text.isEmpty || "\($0.name) \($0.description) \($0.key)".localizedCaseInsensitiveContains(text) }
                if shown.isEmpty { Secondary("No templates match.") }
                ForEach(shown) { template in
                    Button { editing = template } label: {
                        VStack(alignment: .leading, spacing: 6) {
                            Text(template.name).font(.pe(17, .semibold)).foregroundStyle(Color.peInk)
                            Secondary(template.description)
                            if template.customized { Badge(template.updatedAt.map { "Edited \($0.day)" } ?? "Edited", tone: .brand) }
                        }
                        .multilineTextAlignment(.leading)
                        .card(padding: 16)
                    }
                    .buttonStyle(.card)
                }
            }
            .sheet(item: $editing) { TemplateEditor(client: client, template: $0, reload: reload) }
        }
    }
}

private struct TemplateEditor: View {
    let client: APIClient
    let template: EmailTemplate
    let reload: Reload
    @State private var subject: String
    @State private var text: String
    @State private var selection: NSRange
    @State private var preview: EmailPreview?
    @State private var sentTo: String?
    @State private var isRestored = false
    @State private var confirmation: Confirmation?
    @Environment(\.dismiss) private var dismiss

    init(client: APIClient, template: EmailTemplate, reload: @escaping Reload) {
        self.client = client
        self.template = template
        self.reload = reload
        _subject = State(initialValue: template.subject)
        _text = State(initialValue: template.body)
        _selection = State(initialValue: NSRange(location: (template.body as NSString).length, length: 0))
    }

    var body: some View {
        EditorScreen(
            title: template.name, isDirty: subject != template.subject || text != template.body,
            canSave: !subject.isEmpty && !text.isEmpty && subject.count <= 200 && text.count <= 10_000,
            save: { try await EmailsAPI.save(client, key: template.key, subject: subject, body: text) }, reload: reload
        ) {
            Secondary("\(template.description) Plain text. A change applies to the next email sent.")
            InputField(label: "Subject", text: $subject, limit: 200)
            Text("Body").font(.pe(14, .medium, relativeTo: .subheadline)).foregroundStyle(Color.peTextSecondary)
            CodeEditor(label: "Body", text: $text, selection: $selection).editorFrame()
            if text.count > 7500 { Text("\(text.count.formatted()) of 10,000").font(.peCaption).foregroundStyle(text.count > 10_000 ? Color.peDanger : Color.peTextMuted) }
            if !template.variables.isEmpty {
                SectionCard(title: "Placeholders", detail: "Tap one to put it where the cursor is.") {
                    ForEach(template.variables) { variable in
                        Button {
                            let result = TextInsertion.insert(variable.placeholder, into: text, at: selection)
                            selection = result.cursor
                            text = result.text
                        } label: {
                            VStack(alignment: .leading, spacing: 2) {
                                Text(variable.placeholder).font(.peMono(14)).foregroundStyle(Color.brand)
                                Secondary(variable.help)
                            }
                            .frame(maxWidth: .infinity, minHeight: 44, alignment: .leading)
                            .contentShape(.rect)
                        }
                        .buttonStyle(.plain)
                        .accessibilityHint("Inserts it at the cursor")
                    }
                }
            }
            ActionButton("Preview with sample data") { preview = try await EmailsAPI.preview(client, key: template.key, subject: subject, body: text) }
            if let preview {
                VStack(alignment: .leading, spacing: 8) {
                    Text(preview.subject).font(.pe(16, .semibold)).foregroundStyle(Color.peInk)
                    Prose(preview.body)
                }
                .card(padding: 16)
            }
            ActionButton("Send me a test") { sentTo = try await EmailsAPI.sendTest(client, key: template.key, subject: subject, body: text) }
            if let sentTo { Notice("Test sent to \(sentTo).", tone: .good) }
            if template.customized {
                Button("Restore default…") {
                    confirmation = Confirmation(title: "Restore the built-in text for “\(template.name)”?", message: "Your edited version is lost.", button: "Restore default", isDestructive: true) { _ in
                        try await EmailsAPI.reset(client, key: template.key)
                        isRestored = true
                    }
                }
                .buttonStyle(.brand(.danger))
            }
        }
        .confirmation($confirmation) {
            // Also called when it failed, and then the text here must stay.
            await reload()
            if isRestored { dismiss() }
        }
    }
}

private struct DeliveriesList: View {
    let client: APIClient
    @State private var template: String?
    @State private var names: [String: String] = [:]
    @State private var confirmation: Confirmation?
    @State private var result: String?

    private struct Page: Sendable { let names: [String: String]; let deliveries: [EmailDelivery] }

    var body: some View {
        LoadedScreen("Email") { [client, template] in
            async let templates = EmailsAPI.templates(client)
            async let deliveries = EmailsAPI.deliveries(client, template: template)
            return try await Page(names: Dictionary(templates.templates.map { ($0.key, $0.name) }, uniquingKeysWith: { $1 }), deliveries: deliveries)
        } content: { page, reload in
            ScreenScroll {
                Secondary("The latest 100 emails. Failed ones were retried 6 times. A hard bounce or spam complaint is skipped and not sent.")
                if let result { Notice(result, tone: .good) }
                if let template, page.deliveries.contains(where: { $0.status == .failed }) {
                    let name = page.names[template] ?? template
                    Button("Requeue all failed “\(name)” emails…") {
                        confirmation = Confirmation(title: "Requeue every failed “\(name)” email?", message: "Fix the cause first. Only the last 7 days are requeued.", button: "Requeue all") { _ in
                            result = try await EmailsAPI.requeue(client, .allFailed(template: template))
                        }
                    }
                    .buttonStyle(.brand(.outline))
                }
                if page.deliveries.isEmpty { EmptyCard(title: "No emails yet", systemImage: "envelope") }
                ForEach(page.deliveries) { card($0, page.names[$0.templateKey] ?? $0.templateKey, reload) }
            }
            .confirmation($confirmation, reload: reload)
            .onAppear { names = page.names }
        }
        .id(template)
        .filterBar {
            Menu {
                Button("All templates") { template = nil }
                ForEach(names.sorted { $0.value < $1.value }, id: \.key) { key, name in Button(name) { template = key } }
            } label: {
                Label(template.map { names[$0] ?? $0 } ?? "All templates", systemImage: "line.3.horizontal.decrease").font(.pe(16, .semibold)).frame(minHeight: 44)
            }
            .frame(maxWidth: .infinity, alignment: .leading)
        }
    }

    private func card(_ delivery: EmailDelivery, _ name: String, _ reload: @escaping Reload) -> some View {
        VStack(alignment: .leading, spacing: 6) {
            Text(name).font(.pe(16, .semibold)).foregroundStyle(Color.peInk)
            Secondary("\(delivery.recipient) · \((delivery.sentAt ?? delivery.createdAt).moment)")
            FlowLayout {
                Badge(delivery.status.label, tone: delivery.status == .sent ? .green : delivery.status == .failed ? .orange : delivery.status == .pending ? .amber : .neutral)
                if delivery.attempts > 0, delivery.status != .sent { Badge(delivery.attempts == 1 ? "1 try" : "\(delivery.attempts) tries") }
            }
            if !delivery.lastError.isEmpty { Prose(delivery.lastError) }
            if delivery.status == .failed { ActionButton("Requeue", reload: reload) { result = try await EmailsAPI.requeue(client, .one(delivery.id)) } }
        }
        .card(padding: 16)
    }
}
