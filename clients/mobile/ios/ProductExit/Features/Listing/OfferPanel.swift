import MarketplaceCore
import ProductExitKit
import SwiftUI

/// What the offer pieces of a listing's action area need from the page: the listing as loaded, the page's own re-read
/// (to check an answer that was lost; nil when it failed), its reload, and where to show what an action did.
struct OfferContext {
    let listing: ListingDetail
    let api: OffersAPI
    let recheck: OfferRecheck
    let reload: OfferChanged
    /// Shown over the action area, where it outlasts the buttons a reload removes.
    let report: (OfferNote?) -> Void
}

/// What an offer action did, or why it didn't.
struct OfferNote: Equatable {
    let text: String
    let isProblem: Bool
}

struct OfferNoteView: View {
    let note: OfferNote

    var body: some View {
        if note.isProblem { NoticeView(text: note.text) } else { SuccessLabel(note.text) }
    }
}

extension EnvironmentValues {
    @Entry var offerContext: OfferContext?
}

/// "Make an offer" and "Buy at asking price", for a listing taking offers.
struct OfferButtons: View {
    @Environment(\.offerContext) private var context
    @Environment(SignInPrompt.self) private var signInPrompt
    @State private var kind: OfferForm.Kind?

    var body: some View {
        if let context {
            VStack(spacing: 12) {
                Button("Make an offer") { signInPrompt.require { context.report(nil); kind = .offer } }.buttonStyle(.brand)
                Button("Buy at asking price") { signInPrompt.require { context.report(nil); kind = .askingPrice } }
                    .buttonStyle(.brand(.outline))
            }
            .sheet(item: $kind) { kind in
                OfferFormSheet(context: context, kind: kind)
            }
        }
    }
}

extension OfferForm.Kind: @retroactive Identifiable {
    public var id: Self { self }
}

/// Their pending offer: with the seller, or the seller's counter waiting for their answer.
struct PendingOfferCard: View {
    let offer: ListingSections.ActionArea.PendingOffer
    @Binding var coming: ComingPage?
    @Environment(\.offerContext) private var context

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            if offer.awaiting != .buyer { Callout(text: offer.text, systemImage: "paperplane", tone: .brand) }
            if let context, let pending = context.listing.viewer?.pendingOffer, pending.id == offer.id {
                OfferAnswerControls(
                    offerID: pending.id, amountCents: pending.amountCents, currency: context.listing.currency, awaiting: pending.awaiting,
                    counter: pending.awaiting == .buyer ? CounterSummary(pending, currency: context.listing.currency) : nil,
                    listingName: ListingSections(context.listing).title, minInspectionDays: context.listing.inspectionDays,
                    api: context.api, recheck: context.recheck, changed: context.reload, report: context.report, coming: $coming
                )
                .id(pending.id)
            }
        }
    }
}

/// Making an offer: the amount in the listing's currency (or its asking price), how to buy it when the seller takes
/// both, a note, and the acknowledgement the website asks for.
struct OfferFormSheet: View {
    @Environment(PushRegistration.self) private var push
    @State private var form: OfferForm
    @State private var isAskingToDiscard = false
    @State private var isReadingTerms = false
    @State private var isConfirming = false
    @State private var nudge: String?
    @State private var isEditingProfile = false
    @FocusState private var focused: OfferField?
    private let report: (OfferNote?) -> Void
    @Environment(\.dismiss) private var dismiss
    @Environment(SessionModel.self) private var session

    init(context: OfferContext, kind: OfferForm.Kind) {
        _form = State(initialValue: OfferForm(
            listing: context.listing, kind: kind, api: context.api,
            recheck: context.recheck, changed: context.reload
        ))
        report = context.report
    }

    var body: some View {
        NavigationStack {
            FormScreen { fields }
                .navigationTitle(form.title)
                .toolbar {
                    ToolbarItem(placement: .cancellationAction) {
                        Button("Cancel") { form.hasEntries ? (isAskingToDiscard = true) : dismiss() }
                            .confirmationDialog("Discard this offer?", isPresented: $isAskingToDiscard, titleVisibility: .visible) {
                                Button("Discard", role: .destructive) { dismiss() }
                                Button("Keep editing", role: .cancel) {}
                            }
                    }
                }
        }
        .interactiveDismissDisabled(form.hasEntries || form.isWorking)
        .task { if nudge == nil { nudge = (try? await BuyerAPI(client: session.client).profile()).flatMap(firstOfferNudge) } }
        .sheet(isPresented: $isEditingProfile) {
            NavigationStack {
                BuyerProfileView(session: session)
                    .toolbar { ToolbarItem(placement: .cancellationAction) { Button("Done") { isEditingProfile = false } } }
            }
        }
        .sheet(isPresented: $isReadingTerms) {
            NavigationStack {
                LegalDocumentView(client: session.client, kind: .terms)
                    .navigationTitle("Terms")
                    .toolbar { ToolbarItem(placement: .cancellationAction) { Button("Done") { isReadingTerms = false } } }
            }
        }
    }

    @ViewBuilder
    private var fields: some View {
        switch form.kind {
        case .offer:
            // As it will be read, so "1,5" showing as $15 is caught before sending.
            LabeledField(
                "Your offer (\(form.currency))", hint: [form.amountPreview, "The asking price is \(form.askingPrice)."].compactMap(\.self).joined(separator: " "),
                problem: form.problems[.amount]
            ) {
                TextField("", text: $form.amountText)
                    .keyboardType(.decimalPad)
                    .font(.peMono(17))
                    .focused($focused, equals: .amount)
                    .accessibilityLabel(forField: "Your offer in \(form.currency)", problem: form.problems[.amount])
                    .accessibilityHint(form.amountPreview ?? "") // the value stays what they typed
            }
        case .askingPrice:
            Text("Offer the full asking price of \(form.askingPrice). The seller confirms, then you both sign the agreements.")
                .foregroundStyle(Color.peInk)
                .fixedSize(horizontal: false, vertical: true)
        }
        if !form.saleTypes.isEmpty {
            VStack(alignment: .leading, spacing: 6) {
                Text("How would you like to buy it?").font(.pe(14, .medium, relativeTo: .subheadline)).foregroundStyle(Color.peTextSecondary)
                Picker("How would you like to buy it?", selection: $form.saleType) {
                    Text("Asset sale: the business's assets change hands.").tag(SaleType.asset)
                    Text("Share sale: the company itself changes hands. Starts with a letter of intent.").tag(SaleType.share)
                }
                .pickerStyle(.inline)
                .labelsHidden()
                .focused($focused, equals: .saleType)
                if let problem = form.problems[.saleType] { ProblemText(problem) }
            }
        }
        LabeledField("Note to the seller (optional)", hint: "Up to \(OfferForm.maxMessage.formatted()) characters.", problem: form.problems[.message]) {
            TextField("", text: $form.message, axis: .vertical)
                .lineLimit(3...8)
                .focused($focused, equals: .message)
                .accessibilityLabel(forField: "Note to the seller (optional)", problem: form.problems[.message])
        }
        VStack(alignment: .leading, spacing: 6) {
            Toggle(isOn: $form.acknowledged) {
                Text(OfferForm.acknowledgement).font(.peSmall).foregroundStyle(Color.peInk).fixedSize(horizontal: false, vertical: true)
            }
            .toggleStyle(.switch)
            .focused($focused, equals: .acknowledgement)
            .accessibilityHint(form.problems[.acknowledgement] ?? "")
            if let problem = form.problems[.acknowledgement] { ProblemText(problem) }
            LinkButton("Read the Terms") { isReadingTerms = true }
        }
        if let nudge {
            VStack(alignment: .leading, spacing: 4) {
                Text(nudge).font(.peSmall).foregroundStyle(Color.peInk).fixedSize(horizontal: false, vertical: true)
                LinkButton("Finish your buyer profile") { isEditingProfile = true }
            }
            .padding(12)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(Color.orange.opacity(0.12), in: .rect(cornerRadius: 10))
        }
        if let missing = form.requirements { RequirementsFailure(requirements: missing) }
        if let notice = form.notice { NoticeView(text: notice) }
        if form.status == .unconfirmed {
            SubmitButton(title: "Check again", isWorking: form.isWorking) { Task { await form.checkAgain(); after() } }
        } else {
            SubmitButton(title: form.sendTitle, isWorking: form.isWorking, action: ask)
                .confirmationDialog(form.confirmation()?.title ?? "", isPresented: $isConfirming, titleVisibility: .visible) {
                    Button(form.sendTitle) { Task { await form.submit(); after() } }
                    Button("Keep editing", role: .cancel) {}
                } message: {
                    Text(form.confirmation()?.message ?? "")
                }
        }
    }

    /// Asked first, with the amount in words. While a field is wrong, submitting marks it and sends nothing.
    private func ask() {
        guard !form.isWorking else { return }
        if form.confirmation() != nil {
            isConfirming = true
        } else {
            Task { await form.submit(); after() }
        }
    }

    private func after() {
        // Every ending goes over the page's action area too: a reload may close this sheet before it is read here.
        report(form.note.map { OfferNote(text: $0.text, isProblem: $0.isProblem) })
        if form.status == .sent {
            Task { await push.offerAfterAction() }
            dismiss()
        } else {
            focused = form.firstProblem
            announce(form.requirements?.message ?? form.problems[.form] ?? form.problems.values.first)
        }
    }
}
