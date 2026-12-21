import MarketplaceCore
import ProductExitKit
import SwiftUI

/// "Report this listing", for Product Exit's staff to look at.
struct ReportListingSheet: View {
    @State private var form: ListingReportForm
    @State private var isAskingToDiscard = false
    @FocusState private var isDetailFocused: Bool
    @AccessibilityFocusState private var isResultFocused: Bool
    @Environment(\.dismiss) private var dismiss

    init(form: ListingReportForm) {
        _form = State(initialValue: form)
    }

    var body: some View {
        NavigationStack {
            FormScreen {
                if form.isSent { sent } else { fields }
            }
            .navigationTitle("Report this listing")
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    if !form.isSent {
                        Button("Cancel") { form.hasEntries ? (isAskingToDiscard = true) : dismiss() }
                            .confirmationDialog("Discard this report?", isPresented: $isAskingToDiscard, titleVisibility: .visible) {
                                Button("Discard", role: .destructive) { dismiss() }
                                Button("Keep writing", role: .cancel) {}
                            }
                    }
                }
            }
        }
        .interactiveDismissDisabled(form.hasEntries || form.isWorking)
    }

    @ViewBuilder
    private var fields: some View {
        VStack(alignment: .leading, spacing: 6) {
            Text("What's wrong?").font(.pe(14, .medium, relativeTo: .subheadline)).foregroundStyle(Color.peTextSecondary)
                .accessibilityHidden(true)
            Picker("What's wrong?", selection: $form.reason) {
                ForEach(ListingReportReason.allCases, id: \.self) { Text($0.label).tag($0) }
            }
            .pickerStyle(.menu)
            .frame(minHeight: 44)
        }
        LabeledField(
            "Details (optional)", hint: "Up to \(ListingReportForm.maxDetail.formatted()) characters.", problem: form.problem
        ) {
            TextField("", text: $form.detail, axis: .vertical)
                .lineLimit(4...10)
                .focused($isDetailFocused)
                .accessibilityLabel(forField: "Details (optional)", problem: form.problem)
        }
        if let notice = form.notice { NoticeView(text: notice) }
        SubmitButton(title: "Send report", isWorking: form.isWorking, action: submit)
    }

    private var sent: some View {
        VStack(alignment: .leading, spacing: 16) {
            SuccessLabel("Thanks. Our team will take a look.")
                .accessibilityFocused($isResultFocused)
            Button("Done") { dismiss() }.buttonStyle(.brand(.ink))
        }
    }

    private func submit() {
        Task {
            if await form.submit() {
                isResultFocused = true // the form is gone
            } else {
                if form.problem != nil { isDetailFocused = true }
                announce(form.problem ?? form.notice)
            }
        }
    }
}
