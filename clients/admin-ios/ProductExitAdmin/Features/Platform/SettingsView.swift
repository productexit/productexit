import AdminCore
import ProductExitKit
import SwiftUI

/// Platform rules that change how buyers and sellers are treated.
struct SettingsView: View {
    let env: AdminEnvironment
    @State private var isEditing = false
    @State private var confirmation: Confirmation?

    private struct Values: Sendable {
        let threshold: IdentityThreshold
        let channels: ChannelListings
    }

    var body: some View {
        LoadedScreen("Settings") { [client = env.client] in
            async let threshold = SettingsAPI.identityThreshold(client)
            async let channels = SettingsAPI.channelListings(client)
            return try await Values(threshold: threshold, channels: channels)
        } content: { values, reload in
            ScreenScroll {
                SectionCard(title: "Identity check threshold", detail: "A bid, offer or accepted counter at or above this amount needs a verified identity. Other currencies are compared in USD.") {
                    ValueRow(label: "Current", value: values.threshold.text)
                    Button("Change…") { isEditing = true }.buttonStyle(.brand(.outline))
                }
                SectionCard(title: "Channel listings", detail: "Whether sellers can list YouTube channels.") {
                    ValueRow(label: "Current", value: values.channels.enabled ? "On" : "Off")
                    Button(values.channels.enabled ? "Turn off…" : "Turn on…") { confirmation = channelChange(to: !values.channels.enabled) }.buttonStyle(.brand(.outline))
                }
                Secondary("Every change is written to the audit log.")
            }
            .sheet(isPresented: $isEditing) { ThresholdEditor(client: env.client, current: values.threshold, reload: reload) }
            .confirmation($confirmation, reload: reload)
        }
    }

    private func channelChange(to enabled: Bool) -> Confirmation {
        Confirmation(
            title: enabled ? "Turn on channel listings" : "Turn off channel listings",
            message: enabled
                ? "Sellers will be able to add YouTube channels and publish them. Their revenue exports wait under \(AdminSection.channelReviews.title)."
                : "Nobody can add or publish a channel. Channels already live stay live.",
            button: enabled ? "Turn on" : "Turn off", isDestructive: !enabled
        ) { [client = env.client] _ in try await SettingsAPI.setChannelListings(client, enabled: enabled) }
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
