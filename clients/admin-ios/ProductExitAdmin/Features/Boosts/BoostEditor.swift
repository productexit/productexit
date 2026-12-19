import AdminCore
import ProductExitKit
import SwiftUI
import UniformTypeIdentifiers

enum BoostSheet: Identifiable { case copy, launch, stats, pause; var id: Self { self } }

struct BoostEditor: View {
    let sheet: BoostSheet
    let boost: BoostDetail
    let perform: @MainActor (BoostAction) async throws -> Void
    let reload: Reload

    var body: some View {
        switch sheet {
        case .copy: CopyEditor(copy: boost.creative.copy, perform: perform, reload: reload)
        case .launch: LaunchEditor(perform: perform, reload: reload)
        case .stats: StatsEditor(reach: boost.reach, perform: perform, reload: reload)
        case .pause: PauseEditor(isManual: boost.fulfilment == .manual, perform: perform, reload: reload)
        }
    }
}

private struct CopyEditor: View {
    let copy: BoostCopy
    let perform: @MainActor (BoostAction) async throws -> Void
    let reload: Reload
    @State private var headline: String
    @State private var primaryText: String

    init(copy: BoostCopy, perform: @escaping @MainActor (BoostAction) async throws -> Void, reload: @escaping Reload) {
        self.copy = copy
        self.perform = perform
        self.reload = reload
        _headline = State(initialValue: copy.headline)
        _primaryText = State(initialValue: copy.primaryText)
    }

    var body: some View {
        EditorScreen(
            title: "Edit copy", isDirty: headline != copy.headline || primaryText != copy.primaryText, canSave: BoostCopy.isValid(headline: headline, primaryText: primaryText),
            save: { try await perform(.editCopy(headline: headline, primaryText: primaryText)) }, reload: reload
        ) {
            InputField(label: "Headline", text: $headline)
            count(headline, BoostCopy.headlineLimit)
            InputField(label: "Primary text", text: $primaryText, lines: 3)
            count(primaryText, BoostCopy.primaryTextLimit)
            Secondary("Plain text only. No links, email addresses or phone numbers: the ad already links to the listing. Saving clears the seller's approval.")
        }
    }

    private func count(_ text: String, _ limit: Int) -> some View {
        let length = BoostCopy.length(text)
        return Text("\(length) of \(limit) characters" + (length > limit ? ", \(length - limit) too many" : ""))
            .font(.peCaption).foregroundStyle(length > limit ? Color.peDanger : Color.peTextMuted)
    }
}

private struct LaunchEditor: View {
    let perform: @MainActor (BoostAction) async throws -> Void
    let reload: Reload
    @State private var day = Date.now
    @State private var campaignID = ""

    private var id: String { campaignID.trimmingCharacters(in: .whitespacesAndNewlines) }

    var body: some View {
        EditorScreen(
            title: "Mark launched", saveTitle: "Record", isDirty: !id.isEmpty,
            save: { try await perform(.launch(startsAt: BoostAction.launchTime(for: day), campaignID: id)) }, reload: reload
        ) {
            Notice("Only once the ad is Active in Ads Manager. A start today or earlier runs it and emails the seller.")
            DatePicker("Start date", selection: $day, displayedComponents: .date)
            InputField(label: "Meta campaign id", text: $campaignID, isCode: true, keyboard: .numberPad)
        }
    }
}

private struct PauseEditor: View {
    let isManual: Bool
    let perform: @MainActor (BoostAction) async throws -> Void
    let reload: Reload
    @State private var reason = BoostAction.PauseReason.staff
    @State private var note = ""

    private var text: String { note.trimmingCharacters(in: .whitespacesAndNewlines) }

    var body: some View {
        EditorScreen(
            title: "Pause the boost", saveTitle: "Pause", isDirty: !text.isEmpty, canSave: note.count <= 500,
            save: { try await perform(.pause(reason: reason, note: text)) }, reload: reload
        ) {
            Choices(label: "Why", options: [
                .init(value: .staff, title: "Product Exit paused it", detail: "The note is emailed to the seller."),
                .init(value: .platformRejected, title: "Meta stopped the ad", detail: "The seller gets a standard message."),
            ], selection: $reason)
            InputField(label: "Note", text: $note, limit: 500, lines: 3)
            if isManual { Secondary("Pause the campaign in Ads Manager too.") }
        }
    }
}

private struct StatsEditor: View {
    let perform: @MainActor (BoostAction) async throws -> Void
    let reload: Reload
    private let original: BoostStatsDraft
    @State private var draft: BoostStatsDraft
    @State private var usesCSV = false
    @State private var csv = ""
    @State private var isChoosingFile = false
    @State private var fileError: String?

    init(reach: Int, perform: @escaping @MainActor (BoostAction) async throws -> Void, reload: @escaping Reload) {
        self.perform = perform
        self.reload = reload
        original = BoostStatsDraft(lifetimeReach: reach)
        _draft = State(initialValue: original)
    }

    var body: some View {
        EditorScreen(
            title: "Daily stats", isDirty: draft != original || !csv.isEmpty, canSave: !usesCSV || !csv.isEmpty,
            save: {
                if usesCSV {
                    try await perform(.statsCSV(csv, lifetimeReach: draft.parseReach()))
                } else {
                    let stats = try draft.parse()
                    try await perform(.stats(stats.days, lifetimeReach: stats.lifetimeReach))
                }
            }, reload: reload
        ) {
            FilterChips(label: "How to enter stats", options: [.init(value: false, title: "Type each day"), .init(value: true, title: "From a CSV")], selection: $usesCSV)
            if usesCSV {
                Secondary("Exported from Ads Manager by day, with Reach, Impressions, Link clicks and Amount spent.")
                Button("Choose a CSV file…") { isChoosingFile = true }.buttonStyle(.brand(.outline))
                if let fileError { ErrorText(fileError) }
                InputField(label: "Or paste it here", text: $csv, lines: 6, isCode: true)
            } else {
                ForEach($draft.days) { $day in
                    VStack(alignment: .leading, spacing: 12) {
                        DatePicker("Day", selection: $day.day, in: ...Date.now, displayedComponents: .date)
                        InputField(label: "Impressions", text: $day.impressions, keyboard: .numberPad)
                        InputField(label: "Reach", text: $day.reach, keyboard: .numberPad)
                        InputField(label: "Link clicks", text: $day.clicks, keyboard: .numberPad)
                        InputField(label: "Spend ($)", text: $day.spend, keyboard: .numbersAndPunctuation)
                        if draft.days.count > 1 {
                            Button("Remove this day", role: .destructive) { draft.days.removeAll { $0.id == day.id } }.frame(minHeight: 44)
                        }
                    }
                    .card(padding: 16)
                }
                Button("Add a day") {
                    let last = draft.days.last?.day ?? .now
                    draft.days.append(.init(day: Calendar.current.date(byAdding: .day, value: -1, to: last) ?? last))
                }
                .buttonStyle(.brand(.outline))
            }
            InputField(label: "Lifetime reach", text: $draft.lifetimeReach, help: "From the campaign's total. Reach doesn't add up across days.", keyboard: .numberPad)
            Secondary("Entering a day again replaces it.")
        }
        .fileImporter(isPresented: $isChoosingFile, allowedContentTypes: [.commaSeparatedText, .plainText]) { result in
            fileError = nil
            do {
                let url = try result.get()
                let isScoped = url.startAccessingSecurityScopedResource()
                defer { if isScoped { url.stopAccessingSecurityScopedResource() } }
                csv = String(decoding: try Data(contentsOf: url), as: UTF8.self)
            } catch {
                fileError = "Couldn't read that file. Choose another."
            }
        }
    }
}
