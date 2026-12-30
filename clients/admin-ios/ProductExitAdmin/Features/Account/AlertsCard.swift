import AdminCore
import ProductExitKit
import SwiftUI

/// Push alerts: turning them on, which ones, and where they went when iOS blocks them.
struct AlertsCard: View {
    let env: AdminEnvironment
    @Environment(PushRegistration.self) private var push
    @Environment(\.openURL) private var openURL
    @State private var isAsking = false

    var body: some View {
        SectionCard(title: "Alerts", detail: "On this phone's lock screen. They never name a person.") {
            switch push.permission {
            case .notDetermined:
                Button("Turn on alerts") {
                    isAsking = true
                    Task {
                        await push.accept()
                        isAsking = false
                    }
                }
                .buttonStyle(.brand)
                .disabled(isAsking)
            case .denied:
                Notice("Notifications are off for PE Admin in iOS Settings.", tone: .warning)
                Button("Open Settings") {
                    if let url = URL(string: UIApplication.openNotificationSettingsURLString) { openURL(url) }
                }
                .buttonStyle(.brand(.outline))
            case .allowed:
                if push.registrationFailed {
                    Notice("The server didn't accept this phone, so no alerts reach it.", tone: .warning)
                    Button("Try again") { Task { await push.refreshPermission() } }.buttonStyle(.brand(.outline))
                }
                AlertSwitches(env: env)
            }
        }
    }
}

private struct AlertSwitches: View {
    private let env: AdminEnvironment
    @Environment(PushRegistration.self) private var push
    @State private var loader: Loader<StaffAlertSettings>
    /// What was switched here, on top of what was loaded.
    @State private var changed: [StaffAlertKind: Bool] = [:]
    @State private var saving: Set<StaffAlertKind> = []
    @State private var error: String?

    init(env: AdminEnvironment) {
        self.env = env
        let client = env.client
        _loader = State(initialValue: Loader { try await StaffAlertsAPI.settings(client) })
    }

    var body: some View {
        Group {
            switch loader.state {
            case .loading: ProgressView().frame(maxWidth: .infinity)
            case .failed(let message):
                ErrorText(message)
                Button("Try again") {
                    Task {
                        await loader.load()
                        await push.refreshPermission() // what stopped the settings may have stopped the phone too
                    }
                }
                .buttonStyle(.brand(.outline))
            case .loaded(let settings):
                ForEach(StaffAlertKind.visible(to: env.role)) { kind in
                    Toggle(isOn: Binding { changed[kind] ?? settings[kind] } set: { save(kind, $0, was: changed[kind] ?? settings[kind]) }) {
                        VStack(alignment: .leading, spacing: 2) {
                            Text(kind.title).font(.peBody).foregroundStyle(Color.peInk)
                            Secondary(kind.hint)
                        }
                    }
                    .tint(.brandFill)
                    .disabled(saving.contains(kind))
                }
                if let error { ErrorText(error) }
            }
        }
        .task { await loader.loadIfNeeded() }
    }

    private func save(_ kind: StaffAlertKind, _ isOn: Bool, was: Bool) {
        changed[kind] = isOn
        saving.insert(kind)
        error = nil
        Task {
            defer { saving.remove(kind) }
            do {
                try await StaffAlertsAPI.set(env.client, kind, isOn)
            } catch {
                changed[kind] = was
                self.error = error.userMessage
            }
        }
    }
}
