import MarketplaceCore
import ProductExitKit
import SwiftUI

/// What the offer pieces of a listing's action area need from the page: the listing as loaded, a way to read it again
/// without counting a visit (to check an answer that was lost), and the page's own reload.
struct OfferContext {
    let listing: ListingDetail
    let api: OffersAPI
    let recheck: OfferRecheck
    let reload: OfferChanged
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
                Button("Make an offer") { signInPrompt.require { kind = .offer } }.buttonStyle(.brand)
                Button("Buy at asking price") { signInPrompt.require { kind = .askingPrice } }.buttonStyle(.brand(.outline))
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
                    listingName: ListingSections(context.listing).title, api: context.api,
                    recheck: context.recheck, changed: context.reload, coming: $coming
                )
                .id(pending.id)
            }
        }
    }
}

/// Making an offer: the amount in the listing's currency (or its asking price), how to buy it when the seller takes
/// both, a note, and the acknowledgement the website asks for.
struct OfferFormSheet: View {
    @State private var form: OfferForm
    @State private var isAskingToDiscard = false
    @State private var isReadingTerms = false
    @FocusState private var focused: OfferField?
    @Environment(\.dismiss) private var dismiss
    @Environment(SessionModel.self) private var session

    init(context: OfferContext, kind: OfferForm.Kind) {
        _form = State(initialValue: OfferForm(
            listing: context.listing, kind: kind, api: context.api,
            recheck: context.recheck, changed: context.reload
        ))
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
            LabeledField("Your offer (\(form.currency))", hint: "The asking price is \(form.askingPrice).", problem: form.problems[.amount]) {
                TextField("", text: $form.amountText)
                    .keyboardType(.decimalPad)
                    .font(.peMono(17))
                    .focused($focused, equals: .amount)
                    .accessibilityLabel(forField: "Your offer in \(form.currency)", problem: form.problems[.amount])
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
        if let missing = form.requirements { RequirementsFailure(requirements: missing) }
        if let notice = form.notice { NoticeView(text: notice) }
        if form.status == .unconfirmed {
            SubmitButton(title: "Check again", isWorking: form.isWorking) { Task { await form.checkAgain(); after() } }
        } else {
            SubmitButton(title: form.sendTitle, isWorking: form.isWorking) { Task { await form.submit(); after() } }
        }
    }

    private func after() {
        if form.status == .sent {
            dismiss()
            announce("Your offer is with the seller.") // the page now shows it
        } else {
            focused = form.problems.keys.first { $0 != .form }
            announce(form.requirements?.message ?? form.problems[.form] ?? form.problems.values.first)
        }
    }
}
