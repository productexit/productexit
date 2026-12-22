import MarketplaceCore
import ProductExitKit
import SwiftUI

/// Which emails they get, when, and the currency prices show in. Each change saves at once.
struct NotificationSettingsView: View {
    let settings: NotificationSettings
    @State private var isChoosingZone = false
    /// Coming back from the time zones isn't a new visit.
    @State private var hasOpened = false

    var body: some View {
        LoadableView(settings.state, retry: settings.load) { current in
            List {
                if let error = settings.reloadError { Section { ProblemText("These may be out of date. \(error)") } }
                if let notice = settings.notice {
                    Section { NoticeView(text: notice).listRowInsets(EdgeInsets()).listRowBackground(Color.clear) }
                }
                Section {
                    ForEach(EmailKind.allCases) { kind in
                        Toggle(isOn: Binding(get: { current[keyPath: kind.setting] }, set: { save(kind.setting, $0) })) {
                            VStack(alignment: .leading, spacing: 2) {
                                Text(kind.title).foregroundStyle(Color.peInk)
                                Text(kind.detail).font(.peSmall).foregroundStyle(Color.peTextSecondary)
                            }
                        }
                        .tint(.brandFill)
                    }
                } header: {
                    Text("Emails")
                } footer: {
                    Text("Always sent: your offer being accepted, an auction you won or sold, deal cancellations, refunds and disputes, and NDA decisions.")
                        .font(.peSmall)
                }
                Section {
                    Button { isChoosingZone = true } label: {
                        LabeledContent("Time zone", value: TimeZoneChoice(id: current.timezone).name)
                            .contentShape(.rect)
                    }
                    .foregroundStyle(Color.peInk)
                } footer: {
                    Text("Emails about saved searches go out at 09:00 there.").font(.peSmall)
                }
                Section {
                    Picker("Show prices in", selection: Binding(get: { current.displayCurrency }, set: { save(\.displayCurrency, $0) })) {
                        Text("Automatic").tag("")
                        ForEach(currencies(with: current.displayCurrency), id: \.self) { Text($0).tag($0) }
                    }
                } footer: {
                    Text("Other prices are converted at the day's reference rate and marked approximate.").font(.peSmall)
                }
            }
            .accountList()
            .refreshable { await settings.load() }
            .navigationDestination(isPresented: $isChoosingZone) { zones(current.timezone) }
        }
        .background(Color.pePage.ignoresSafeArea())
        .navigationTitle("Emails and currency")
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            ToolbarItem(placement: .topBarTrailing) {
                if settings.isSaving {
                    ProgressView().accessibilityLabel("Saving")
                } else if settings.isSaved {
                    Text("Saved").font(.peSmall).foregroundStyle(Color.peSuccess)
                }
            }
        }
        .onAppear {
            if !hasOpened { settings.clearMessages() }
            hasOpened = true
        }
        .task { await settings.load() }
    }

    private func zones(_ current: String) -> some View {
        SearchPicker(
            title: "Time zone", prompt: "Search cities", noMatches: "No time zone has that name. Try a large city near you.",
            selection: TimeZoneChoice(id: current), name: \.name
        ) { text in
            let found = TimeZoneChoice.matching(text)
            guard text.isEmpty else { return found.isEmpty ? [] : [.init(title: "Matches", items: found)] }
            return [
                .init(title: "This device", items: [TimeZoneChoice(id: TimeZone.current.identifier)]),
                .init(title: "All time zones", items: found),
            ]
        } select: { save(\.timezone, $0.id) }
    }

    /// The one they have stays in the list, even when the rest didn't load.
    private func currencies(with current: String) -> [String] {
        current.isEmpty || settings.currencies.contains(current) ? settings.currencies : [current] + settings.currencies
    }

    private func save<Value: Equatable>(_ setting: WritableKeyPath<AccountSettings, Value>, _ value: Value) {
        Task {
            await settings.set(setting, to: value)
            announce(settings.notice)
        }
    }
}
