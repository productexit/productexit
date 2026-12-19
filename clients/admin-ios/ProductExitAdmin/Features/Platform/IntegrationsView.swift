import AdminCore
import ProductExitKit
import SwiftUI

/// Third-party credentials. A value saved here overrides the environment variable of the same name.
struct IntegrationsView: View {
    let env: AdminEnvironment
    @State private var editing: IntegrationGroup?

    var body: some View {
        LoadedScreen("Integrations") { [client = env.client] in try await IntegrationsAPI.list(client) } content: { list, reload in
            ScreenScroll {
                Secondary("Values saved here override the environment variable of the same name and apply within seconds, with no restart. Secrets are encrypted and never shown again.")
                if !list.storageKeyDedicated {
                    Notice("Saved credentials are encrypted with JWT_SECRET. Set SETTINGS_ENCRYPTION_KEY so rotating the login secret doesn't lose them.", tone: .warning)
                }
                ForEach(list.groups) { group in
                    Button { editing = group } label: {
                        VStack(alignment: .leading, spacing: 8) {
                            Text(group.label).font(.pe(17, .semibold)).foregroundStyle(Color.peInk)
                            let count = group.settings.count(where: \.set)
                            Badge("\(count) of \(group.settings.count) set", tone: count == group.settings.count ? .green : count == 0 ? .neutral : .amber)
                            if !group.help.isEmpty { Secondary(group.help) }
                        }
                        .multilineTextAlignment(.leading)
                        .card(padding: 16)
                    }
                    .buttonStyle(.card)
                }
            }
            .sheet(item: $editing) { IntegrationEditor(client: env.client, group: $0, reload: reload) }
        }
    }
}

private struct IntegrationEditor: View {
    let client: APIClient
    let group: IntegrationGroup
    let reload: Reload
    @State private var edits: IntegrationEdits

    init(client: APIClient, group: IntegrationGroup, reload: @escaping Reload) {
        self.client = client
        self.group = group
        self.reload = reload
        _edits = State(initialValue: IntegrationEdits(group))
    }

    var body: some View {
        EditorScreen(title: group.label, isDirty: !edits.isEmpty, save: { try await IntegrationsAPI.save(client, edits) }, reload: reload) {
            if !group.help.isEmpty { Secondary(group.help) }
            if group.id == "meta_ads" { MetaAdsCard(client: client) }
            ForEach(group.settings) { setting in field(setting) }
            Secondary("What you save here takes effect within seconds.")
        }
        .coveredInAppSwitcher()
    }

    private func field(_ setting: IntegrationSetting) -> some View {
        let isCleared = edits.isCleared(setting.key)
        return VStack(alignment: .leading, spacing: 8) {
            Text(setting.label).font(.pe(16, .semibold)).foregroundStyle(Color.peInk)
            Text(setting.key).font(.peMono(12)).foregroundStyle(Color.peTextMuted)
            Badge(isCleared ? "Will be removed" : setting.source.label + (setting.secret && setting.set ? " · \(setting.hint)" : ""), tone: isCleared ? .orange : setting.set ? .green : .neutral)
            Group {
                if setting.secret {
                    SecureField(setting.set ? "Enter a new value to replace it" : "Not set", text: $edits[setting.key])
                } else {
                    TextField("Not set", text: $edits[setting.key], axis: .vertical)
                }
            }
            .textContentType(.none)
            .font(.peMono(15))
            .autocorrectionDisabled()
            .textInputAutocapitalization(.never)
            .keyboardType(.asciiCapable)
            .padding(12)
            .frame(minHeight: 48)
            .background(Color.peInset, in: .rect(cornerRadius: 10))
            .overlay { RoundedRectangle(cornerRadius: 10).strokeBorder(Color.peTextMuted) }
            .disabled(isCleared)
            .opacity(isCleared ? 0.5 : 1)
            .privacySensitive(setting.secret)
            .accessibilityLabel(setting.label)
            if setting.source == .database {
                Button(isCleared ? "Keep the saved value" : "Remove the saved value") { edits.toggleCleared(setting.key) }
                    .font(.pe(15, .semibold)).foregroundStyle(isCleared ? Color.brand : Color.peDanger).frame(minHeight: 44)
            }
            if !setting.help.isEmpty { Secondary(setting.help) }
        }
        .card(padding: 16)
    }
}

private struct MetaAdsCard: View {
    @State private var loader: Loader<MetaAdsConnection>

    init(client: APIClient) { _loader = State(initialValue: Loader { try await IntegrationsAPI.metaAds(client) }) }

    var body: some View {
        ZStack {
            switch loader.state {
            case .loading: ProgressView("Checking the Meta connection")
            case .failed(let message): ErrorText(message)
            case .loaded(let connection):
                Notice(lines(connection).joined(separator: "\n"), title: connection.headline, tone: connection.isHealthy ? .good : connection.configured ? .danger : .plain)
            }
        }
        .frame(maxWidth: .infinity)
        .task { await loader.load() }
    }

    private func lines(_ connection: MetaAdsConnection) -> [String] {
        var lines: [String] = []
        if !connection.configured, !connection.missing.isEmpty { lines.append("Missing: \(connection.missing.joined(separator: ", "))") }
        if !connection.error.isEmpty { lines.append(connection.error) }
        if connection.ok {
            lines += ["Ad account \(connection.accountId) · \(connection.accountStatus) · \(connection.currency)", "Spent so far \(connection.spent)", connection.limit]
        }
        if let until = connection.throttledUntil { lines.append("Meta is rate limiting calls until \(until.moment).") }
        if let checked = connection.checkedAt { lines.append("Checked \(checked.moment)") }
        return lines
    }
}
