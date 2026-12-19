import AdminCore
import ProductExitKit
import SwiftUI
import UniformTypeIdentifiers

/// Keys for the read-only partner API.
struct APIKeysView: View {
    let env: AdminEnvironment
    @State private var confirmation: Confirmation?
    @State private var isIssuing = false
    @State private var issued: IssuedAPIKey?

    var body: some View {
        LoadedScreen("API keys") { [client = env.client] in try await APIKeysAPI.list(client) } content: { keys, reload in
            ScreenScroll {
                Secondary("Partners read published listings, as a signed-out visitor sees them.")
                if keys.isEmpty { EmptyCard(title: "No keys yet", message: "Issue one for a partner.", systemImage: "key") }
                ForEach(keys) { card($0) }
            }
            .actionBar([ActionItem("Issue a key", "plus") { isIssuing = true }])
            .confirmation($confirmation, reload: reload)
            .sheet(isPresented: $isIssuing) { IssueEditor(client: env.client, issued: $issued, reload: reload) }
            .sheet(item: Binding { isIssuing ? nil : issued } set: { issued = $0 }) { IssuedKeyView(key: $0) }
        }
    }

    private func card(_ key: PartnerAPIKey) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            Text(key.name).font(.pe(17, .semibold)).foregroundStyle(Color.peInk)
            Secondary(key.owner)
            Text(key.prefix + "…").font(.peMono(14)).foregroundStyle(Color.peTextSecondary)
            Secondary("\(key.rateLimit.formatted()) requests an hour · last used \(key.lastUsedAt?.day ?? "never") · issued \(key.createdAt.day)")
            if let revoked = key.revokedAt {
                Badge("Revoked \(revoked.day)", tone: .orange)
            } else {
                Button("Revoke…") {
                    confirmation = Confirmation(title: "Revoke \(key.name)'s key?", message: "\(key.owner) loses access at once. A revoked key can't be brought back.", button: "Revoke key", isDestructive: true) { _ in
                        try await APIKeysAPI.revoke(env.client, id: key.id)
                    }
                }
                .buttonStyle(.brand(.danger))
            }
        }
        .card(padding: 16)
    }
}

private struct IssueEditor: View {
    let client: APIClient
    @Binding var issued: IssuedAPIKey?
    let reload: Reload
    @State private var name = ""
    @State private var owner = ""
    @State private var rateLimit = "600"

    private func trimmed(_ text: String) -> String { text.trimmingCharacters(in: .whitespacesAndNewlines) }
    private var limit: Int? { FormParsing.wholeNumber(rateLimit).flatMap { APIKeysAPI.rateLimits.contains($0) ? $0 : nil } }

    var body: some View {
        EditorScreen(
            title: "Issue a key", saveTitle: "Issue", isDirty: !name.isEmpty || !owner.isEmpty,
            canSave: !trimmed(name).isEmpty && !trimmed(owner).isEmpty && name.count <= 100 && owner.count <= 200 && limit != nil,
            save: { if let limit { issued = try await APIKeysAPI.issue(client, name: trimmed(name), owner: trimmed(owner), rateLimit: limit) } }, reload: reload
        ) {
            InputField(label: "Name", text: $name, limit: 100)
            InputField(label: "Owner or contact", text: $owner, limit: 200)
            InputField(label: "Requests per hour", text: $rateLimit, help: "From 1 to 100,000.", keyboard: .numberPad)
            Secondary("The key is shown once, right after this.")
        }
    }
}

private struct IssuedKeyView: View {
    let key: IssuedAPIKey
    @State private var isCopied = false
    @State private var isAskingToClose = false
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        NavigationStack {
            ScreenScroll {
                Notice("It won't be shown again. If it is lost, revoke it and issue another.", title: "Copy the key for \(key.key.name) now", tone: .warning)
                Text(key.secret).font(.peMono(16)).foregroundStyle(Color.peInk).textSelection(.enabled).privacySensitive().card()
                Button(isCopied ? "Copied" : "Copy key") {
                    // Stays on this device, and only for two minutes.
                    UIPasteboard.general.setItems([[UTType.plainText.identifier: key.secret]], options: [.localOnly: true, .expirationDate: Date.now.addingTimeInterval(120)])
                    isCopied = true
                    AccessibilityNotification.Announcement("Copied").post()
                }
                .buttonStyle(.brand)
                if isCopied { Secondary("It stays on the clipboard for two minutes, on this device only.") }
            }
            .screenTitle("New key")
            .toolbar { ToolbarItem(placement: .confirmationAction) { Button("Done") { if isCopied { dismiss() } else { isAskingToClose = true } } } }
            .confirmationDialog("Close without copying the key?", isPresented: $isAskingToClose, titleVisibility: .visible) {
                Button("Close", role: .destructive) { dismiss() }
                Button("Go back", role: .cancel) {}
            } message: { Text("It can't be shown again.") }
        }
        .interactiveDismissDisabled()
        .coveredInAppSwitcher()
    }
}
