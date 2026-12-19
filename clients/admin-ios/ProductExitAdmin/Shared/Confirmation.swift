import AdminCore
import ProductExitKit
import SwiftUI

/// Something to ask before doing: what it is, what follows, and what it needs to know.
struct Confirmation: Identifiable {
    struct Reason {
        var label: String
        var limit: Int
        var isRequired = true
        var lines = 3
    }

    struct Option: Identifiable {
        let id: String
        let label: String
        var isOn = false
        /// The change can't be sent until this is ticked.
        var isRequired = false
    }

    struct Answer {
        let reason: String
        let options: [String: Bool]
        func isOn(_ id: String) -> Bool { options[id] ?? false }
    }

    let id = UUID()
    var title: String
    var message: String
    var button: String
    var isDestructive = false
    var reason: Reason?
    var options: [Option] = []
    let perform: @MainActor (Answer) async throws -> Void
}

extension View {
    /// Asks, sends, and reloads. Stays open with the reason when it fails.
    func confirmation(_ confirmation: Binding<Confirmation?>, reload: @escaping Reload) -> some View {
        sheet(item: confirmation) { ConfirmSheet(confirmation: $0, reload: reload) }
    }
}

private struct ConfirmSheet: View {
    let confirmation: Confirmation
    let reload: Reload
    @State private var runner = ActionRunner()
    @State private var text = ""
    @State private var options: [String: Bool]
    @State private var isAskingToDiscard = false
    @Environment(\.dismiss) private var dismiss
    @Environment(ChangeLog.self) private var changes

    init(confirmation: Confirmation, reload: @escaping Reload) {
        self.confirmation = confirmation
        self.reload = reload
        _options = State(initialValue: Dictionary(uniqueKeysWithValues: confirmation.options.map { ($0.id, $0.isOn) }))
    }

    private var reason: String { text.trimmingCharacters(in: .whitespacesAndNewlines) }
    private var isReady: Bool {
        if let field = confirmation.reason, (field.isRequired && reason.isEmpty) || text.count > field.limit { return false }
        return confirmation.options.allSatisfy { !$0.isRequired || options[$0.id] == true }
    }

    var body: some View {
        NavigationStack {
            ScreenScroll {
                Text(confirmation.title).headingStyle(22).foregroundStyle(Color.peInk).accessibilityAddTraits(.isHeader)
                if !confirmation.message.isEmpty {
                    Text(confirmation.message).font(.peBody).foregroundStyle(Color.peTextSecondary).fixedSize(horizontal: false, vertical: true)
                }
                if let field = confirmation.reason {
                    InputField(label: field.label, text: $text, limit: field.limit, lines: field.lines)
                }
                ForEach(confirmation.options) { option in
                    Toggle(option.label, isOn: Binding { options[option.id] ?? false } set: { options[option.id] = $0 })
                        .font(.peBody)
                        .tint(.brandFill)
                }
                if let error = runner.error { ErrorText(error) }
                Button(runner.isRunning ? "Working…" : confirmation.button, action: send)
                    .buttonStyle(.brand(confirmation.isDestructive ? .danger : .primary))
                    .disabled(!isReady)
            }
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Cancel") { if reason.isEmpty { dismiss() } else { isAskingToDiscard = true } }.disabled(runner.isRunning)
                }
            }
            .discardDialog(isPresented: $isAskingToDiscard, discard: dismiss.callAsFunction)
        }
        .presentationDetents(confirmation.reason == nil && confirmation.options.isEmpty ? [.medium, .large] : [.large])
        .interactiveDismissDisabled(runner.isRunning || !reason.isEmpty)
    }

    private func send() {
        Task {
            let answer = Confirmation.Answer(reason: reason, options: options)
            if await runner.run(reload: reload, { try await confirmation.perform(answer) }) {
                changes.record()
                dismiss()
            }
        }
    }
}

extension View {
    func discardDialog(isPresented: Binding<Bool>, discard: @escaping () -> Void) -> some View {
        confirmationDialog("Discard your changes?", isPresented: isPresented, titleVisibility: .visible) {
            Button("Discard", role: .destructive, action: discard)
            Button("Keep editing", role: .cancel) {}
        }
    }
}

/// A form in a sheet. What was typed survives a failed save, and closing asks first.
struct EditorScreen<Content: View>: View {
    let title: String
    var saveTitle = "Save"
    let isDirty: Bool
    /// For a form whose starting values are already worth sending.
    var savesUnchanged = false
    var canSave = true
    let save: @MainActor () async throws -> Void
    var reload: Reload = {}
    @ViewBuilder let content: Content
    @State private var runner = ActionRunner()
    @State private var isAskingToDiscard = false
    @Environment(\.dismiss) private var dismiss
    @Environment(ChangeLog.self) private var changes

    var body: some View {
        NavigationStack {
            ScreenScroll {
                if let error = runner.error { ErrorText(error) }
                content
            }
            .screenTitle(title)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Cancel") { if isDirty { isAskingToDiscard = true } else { dismiss() } }.disabled(runner.isRunning)
                }
                ToolbarItem(placement: .confirmationAction) {
                    if runner.isRunning { ProgressView() } else {
                        Button(saveTitle, action: send).disabled(!canSave || !(isDirty || savesUnchanged))
                    }
                }
            }
            .discardDialog(isPresented: $isAskingToDiscard, discard: dismiss.callAsFunction)
        }
        .interactiveDismissDisabled(isDirty || runner.isRunning)
    }

    private func send() {
        Task {
            if await runner.run(reload: reload, save) {
                changes.record()
                dismiss()
            }
        }
    }
}

/// A button for a change that needs no confirmation. Its error shows under it.
struct ActionButton: View {
    let title: String
    var kind = BrandButtonStyle.Kind.outline
    let reload: Reload
    let perform: @MainActor () async throws -> Void
    @State private var runner = ActionRunner()
    @Environment(ChangeLog.self) private var changes

    init(_ title: String, kind: BrandButtonStyle.Kind = .outline, reload: @escaping Reload = {}, perform: @escaping @MainActor () async throws -> Void) {
        self.title = title
        self.kind = kind
        self.reload = reload
        self.perform = perform
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            Button(runner.isRunning ? "Working…" : title) {
                Task { if await runner.run(reload: reload, perform) { changes.record() } }
            }
            .buttonStyle(.brand(kind))
            if let error = runner.error { ErrorText(error) }
        }
    }
}

/// Something in a detail screen's action bar. It usually sets a `Confirmation`.
struct ActionItem: Identifiable {
    let title: String
    let systemImage: String
    var isDestructive = false
    let run: () -> Void
    var id: String { title }

    init(_ title: String, _ systemImage: String, isDestructive: Bool = false, run: @escaping () -> Void) {
        self.title = title
        self.systemImage = systemImage
        self.isDestructive = isDestructive
        self.run = run
    }
}

extension View {
    /// The main action fixed at the bottom, the rest in a menu beside it.
    func actionBar(_ items: [ActionItem]) -> some View {
        safeAreaInset(edge: .bottom, spacing: 0) {
            if let first = items.first {
                VStack(spacing: 0) {
                    Hairline()
                    HStack(spacing: 12) {
                        Button(first.title, action: first.run).buttonStyle(.brand(first.isDestructive ? .danger : .primary))
                        if items.count > 1 {
                            Menu {
                                ForEach(items.dropFirst()) { item in
                                    Button(item.title, systemImage: item.systemImage, role: item.isDestructive ? .destructive : nil, action: item.run)
                                }
                            } label: {
                                Image(systemName: "ellipsis").font(.title3).foregroundStyle(Color.peInk)
                                    .frame(width: 50, height: 50)
                                    .background(Color.peSurface, in: .rect(cornerRadius: 10))
                                    .overlay { RoundedRectangle(cornerRadius: 10).strokeBorder(Color.peBorderStrong) }
                            }
                            .accessibilityLabel("More actions")
                        }
                    }
                    .frame(maxWidth: 720)
                    .padding(.horizontal, 20)
                    .padding(.vertical, 12)
                }
                .background(Color.peSurface.ignoresSafeArea(edges: .bottom))
            }
        }
    }
}
