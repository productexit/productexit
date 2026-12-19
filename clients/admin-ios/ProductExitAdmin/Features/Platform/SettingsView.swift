import AdminCore
import ProductExitKit
import SwiftUI

/// Platform rules that change how buyers are treated.
struct SettingsView: View {
    let env: AdminEnvironment
    @State private var isEditing = false

    var body: some View {
        LoadedScreen("Settings") { [client = env.client] in try await SettingsAPI.identityThreshold(client) } content: { threshold, reload in
            ScreenScroll {
                SectionCard(title: "Identity check threshold", detail: "A bid, offer or accepted counter at or above this amount needs a verified identity. Other currencies are compared in USD.") {
                    ValueRow(label: "Current", value: threshold.text)
                    Button("Change…") { isEditing = true }.buttonStyle(.brand(.outline))
                }
                Secondary("Every change is written to the audit log.")
            }
            .sheet(isPresented: $isEditing) { ThresholdEditor(client: env.client, current: threshold, reload: reload) }
        }
    }
}

private struct ThresholdEditor: View {
    let client: APIClient
    let current: IdentityThreshold
    let reload: Reload
    @State private var text: String

    init(client: APIClient, current: IdentityThreshold, reload: @escaping Reload) {
        self.client = client
        self.current = current
        self.reload = reload
        _text = State(initialValue: current.dollars)
    }

    var body: some View {
        let cents = IdentityThreshold.cents(from: text)
        EditorScreen(
            title: "Identity threshold", isDirty: text != current.dollars, canSave: cents != nil,
            save: { if let cents { try await SettingsAPI.setIdentityThreshold(client, cents: cents) } }, reload: reload
        ) {
            InputField(label: "Threshold (USD)", text: $text, help: "A whole number of dollars, up to $100,000,000. 0 turns the check off.", keyboard: .numberPad)
            if let cents {
                Notice(cents == 0 ? "Nobody is asked to verify their identity because of an amount." : "Identity is asked for at \(Money(cents: cents, currency: "USD").short) and above.", title: cents == 0 ? "The check will be off" : nil, tone: cents == 0 ? .warning : .plain)
            }
        }
    }
}
