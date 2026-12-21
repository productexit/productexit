import MarketplaceCore
import ProductExitKit
import SwiftUI

/// Reports one message to Product Exit, with a reason and, if they like, a few words.
struct ReportMessageSheet: View {
    @State private var form: MessageReportForm
    private let preview: String
    private let reported: () -> Void
    @State private var isAsking = false
    @Environment(\.dismiss) private var dismiss
    @AccessibilityFocusState private var isOnProblem: Bool

    /// - Parameters:
    ///   - preview: the message, in a line, so they know which one.
    ///   - reported: the server has it. The sheet closes itself.
    init(form: MessageReportForm, preview: String, reported: @escaping () -> Void) {
        _form = State(initialValue: form)
        self.preview = preview
        self.reported = reported
    }

    var body: some View {
        NavigationStack {
            FormScreen {
                Text("Our team will review it. The other person isn't told who reported them.")
                    .foregroundStyle(Color.peTextSecondary)
                    .fixedSize(horizontal: false, vertical: true)
                if !preview.isEmpty {
                    Text(preview)
                        .font(.peSmall)
                        .foregroundStyle(Color.peTextSecondary)
                        .padding(12)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .background(Color.peInset, in: .rect(cornerRadius: 10))
                        .accessibilityLabel("The message: \(preview)")
                }
                reason
                details
                if let problem = form.problem {
                    NoticeView(text: problem).accessibilityFocused($isOnProblem)
                }
                SubmitButton(title: "Report message", isWorking: form.isWorking, action: submit)
            }
            .navigationTitle("Report this message")
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Cancel") { if form.hasChanges { isAsking = true } else { dismiss() } }
                        .confirmationDialog("Discard this report?", isPresented: $isAsking, titleVisibility: .visible) {
                            Button("Discard", role: .destructive) { dismiss() }
                            Button("Keep editing", role: .cancel) {}
                        }
                }
            }
        }
        .interactiveDismissDisabled(form.hasChanges || form.isWorking)
    }

    private var reason: some View {
        VStack(alignment: .leading, spacing: 6) {
            Text("Reason").font(.pe(15, .semibold))
            Picker("Reason", selection: $form.reason) {
                Text("Choose a reason").tag(ReportReason?.none)
                ForEach(ReportReason.allCases) { Text($0.label).tag(ReportReason?.some($0)) }
            }
            .pickerStyle(.menu)
            .frame(minHeight: 44)
            .accessibilityLabel(forField: "Reason", problem: form.reasonProblem)
            if let problem = form.reasonProblem { ProblemText(problem) }
        }
    }

    private var details: some View {
        VStack(alignment: .leading, spacing: 6) {
            Text("Details (optional)").font(.pe(15, .semibold))
            TextEditor(text: $form.details)
                .font(.peBody)
                .frame(minHeight: 100)
                .scrollContentBackground(.hidden)
                .padding(6)
                .background(Color.peSurface, in: .rect(cornerRadius: 10))
                .overlay {
                    RoundedRectangle(cornerRadius: 10).strokeBorder(form.detailsProblem == nil ? Color.peBorderStrong : Color.peDanger)
                }
                .accessibilityLabel(forField: "Details", problem: form.detailsProblem)
            if let problem = form.detailsProblem {
                ProblemText(problem)
            } else {
                Text("\(max(0, MessageReportForm.maxDetails - form.details.unicodeScalars.count)) characters left")
                    .font(.peCaption)
                    .foregroundStyle(Color.peTextMuted)
            }
        }
    }

    private func submit() {
        Task {
            if await form.submit() {
                announce("Reported. Our team will review it.")
                reported()
                dismiss()
            } else if form.problem != nil {
                isOnProblem = true
            } else {
                announce(form.reasonProblem ?? form.detailsProblem)
            }
        }
    }
}
