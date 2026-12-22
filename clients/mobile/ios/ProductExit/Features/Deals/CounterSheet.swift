import MarketplaceCore
import ProductExitKit
import SwiftUI

/// Countering the seller's counter-offer: a price, optionally the inspection period and post-sale support, a message,
/// terms, and how long it stays open. Asked before it is sent, with the amount in words.
struct CounterSheet: View {
    @Environment(PushRegistration.self) private var push
    @State private var form: CounterForm
    let listingName: String
    /// Where the screen behind shows what happened, once this sheet has closed.
    let report: (OfferNote?) -> Void
    @State private var isAskingToDiscard = false
    @State private var isConfirming = false
    @FocusState private var focused: OfferField?
    @AccessibilityFocusState private var isResultFocused: Bool
    @Environment(\.dismiss) private var dismiss

    init(form: CounterForm, listingName: String, report: @escaping (OfferNote?) -> Void) {
        _form = State(initialValue: form)
        self.listingName = listingName
        self.report = report
    }

    var body: some View {
        NavigationStack {
            FormScreen {
                if form.status == .sent { sent } else { fields }
            }
            .navigationTitle("Counter \(listingName)")
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    if form.status != .sent {
                        Button("Cancel") { form.hasEntries ? (isAskingToDiscard = true) : dismiss() }
                            .confirmationDialog("Discard this counter-offer?", isPresented: $isAskingToDiscard, titleVisibility: .visible) {
                                Button("Discard", role: .destructive) { dismiss() }
                                Button("Keep editing", role: .cancel) {}
                            }
                    }
                }
            }
        }
        .interactiveDismissDisabled(form.hasEntries || form.isWorking)
    }

    @ViewBuilder
    private var fields: some View {
        // As it will be read, so "1,5" showing as $15 is caught before sending.
        field("Your price (\(form.currency))", hint: [form.amountPreview, "Currently \(form.current)."].compactMap(\.self).joined(separator: " "), key: .amount) {
            TextField("", text: $form.amountText).keyboardType(.decimalPad).accessibilityHint(form.amountPreview ?? "")
        }
        field("Inspection period, days (optional)", hint: form.inspectionHint, key: .inspection) {
            TextField("", text: $form.inspectionText).keyboardType(.numberPad)
        }
        field("Post-sale support, days (optional)", hint: "0 to 365. Blank keeps the listing's own.", key: .support) {
            TextField("", text: $form.supportText).keyboardType(.numberPad)
        }
        field("Message (optional)", hint: "Up to \(CounterForm.maxText.formatted()) characters.", key: .message) {
            TextField("", text: $form.message, axis: .vertical).lineLimit(3...8)
        }
        field("Terms (optional)", hint: "Anything else this price includes.", key: .termsNote) {
            TextField("", text: $form.termsNote, axis: .vertical).lineLimit(2...6)
        }
        field("Open for (days)", hint: "1 to 30. It lapses if nobody answers in time.", key: .expiry) {
            TextField("", text: $form.expiresText).keyboardType(.numberPad)
        }
        Text("The seller can accept, decline or counter back.").font(.peSmall).foregroundStyle(Color.peTextSecondary)
        if let missing = form.requirements { RequirementsFailure(requirements: missing) }
        if let notice = form.notice { NoticeView(text: notice) }
        if form.status == .unconfirmed {
            SubmitButton(title: "Check again", isWorking: form.isWorking) { Task { await form.checkAgain(); after() } }
        } else {
            SubmitButton(title: "Send counter-offer", isWorking: form.isWorking, action: ask)
                .confirmationDialog(form.confirmation()?.title ?? "", isPresented: $isConfirming, titleVisibility: .visible) {
                    Button("Send counter-offer") { send() }
                    Button("Keep editing", role: .cancel) {}
                } message: {
                    Text(form.confirmation()?.message ?? "")
                }
        }
    }

    private func field<Field: View>(_ label: String, hint: String, key: OfferField, @ViewBuilder input: () -> Field) -> some View {
        LabeledField(label, hint: hint, problem: form.problems[key]) {
            input()
                .focused($focused, equals: key)
                .accessibilityLabel(forField: label, problem: form.problems[key])
        }
    }

    private var sent: some View {
        VStack(alignment: .leading, spacing: 16) {
            SuccessLabel("Your counter-offer is with the seller.").accessibilityFocused($isResultFocused)
            Button("Done") { dismiss() }.buttonStyle(.brand(.ink))
        }
    }

    private func ask() {
        guard !form.isWorking else { return }
        if form.confirmation() != nil {
            isConfirming = true
        } else {
            send() // marks what is wrong, and sends nothing
        }
    }

    private func send() {
        Task {
            await form.submit()
            after()
        }
    }

    private func after() {
        // Every ending goes to the screen behind too: a reload may close this sheet before it is read here.
        report(form.note.map { OfferNote(text: $0.text, isProblem: $0.isProblem) })
        if form.status == .sent {
            isResultFocused = true // the form is gone
            Task { await push.offerAfterAction() }
        } else {
            focused = form.firstProblem
            announce(form.requirements?.message ?? form.problems.values.first)
        }
    }
}
