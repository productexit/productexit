import MarketplaceCore
import ProductExitKit
import SwiftUI

/// One negotiation from the Offers tab: every proposal, oldest first, and the buyer's answers while it is open.
struct OfferThreadView: View {
    let threadID: String
    let offers: MyOffers
    let api: OffersAPI
    @State private var coming: ComingPage?
    /// What the last action did, kept once the thread's buttons have gone.
    @State private var note: OfferNote?
    @AccessibilityFocusState private var isNoteFocused: Bool

    var body: some View {
        Group {
            if let thread = offers.thread(threadID) {
                content(thread)
            } else {
                // Gone from the list: say so rather than show a blank screen.
                MessageView(
                    title: "Offer not found", message: offers.reloadError ?? "It may have been removed. Pull to refresh the list of your offers.",
                    systemImage: "questionmark.folder", retry: offers.load
                )
            }
        }
        .background(Color.pePage.ignoresSafeArea())
        .navigationTitle("Offer")
        .navigationBarTitleDisplayMode(.inline)
        .comingNotice($coming)
    }

    private func content(_ thread: OfferThread) -> some View {
        let summary = OfferThreadSummary(thread)
        return ScrollView {
            VStack(alignment: .leading, spacing: 20) {
                if let error = offers.reloadError {
                    ProblemText("This may be out of date. \(error)")
                }
                VStack(alignment: .leading, spacing: 6) {
                    Text(summary.title).headingStyle(26).foregroundStyle(Color.peInk).accessibilityAddTraits(.isHeader)
                    Text(summary.status).font(.peSmall).foregroundStyle(Color.peTextSecondary)
                    Text(summary.amount).font(.peMono(22)).foregroundStyle(Color.peInk)
                }
                .accessibilityElement(children: .combine)
                NavigationLink(value: ListingRoute(inApp: thread.listingId)) {
                    Text("Open the listing").frame(maxWidth: .infinity)
                }
                .buttonStyle(.brand(.outline))
                if let deal = thread.dealId {
                    Button("Open your deal room") { coming = .deal(deal) }.buttonStyle(.brand)
                }
                if let note { OfferNoteView(note: note).accessibilityFocused($isNoteFocused) }
                OfferHistoryList(summary: summary)
                if thread.status == .pending {
                    OfferAnswerControls(
                        offerID: thread.id, amountCents: thread.amountCents, currency: thread.currency, awaiting: thread.awaiting,
                        counter: thread.awaiting == .buyer ? CounterSummary(thread) : nil, listingName: thread.productName,
                        assetType: thread.assetType, api: api, recheck: { await offers.standing(of: thread.threadId) }, changed: offers.load, report: show, coming: $coming
                    )
                    .id(thread.id) // a new proposal gets fresh controls
                }
            }
            .padding(20)
            .frame(maxWidth: 680, alignment: .leading)
            .frame(maxWidth: .infinity)
        }
        .refreshable { await offers.load() }
    }
}

extension OfferThreadView {
    private func show(_ note: OfferNote?) {
        self.note = note
        guard note != nil else { return }
        Task {
            try? await Task.sleep(for: .milliseconds(600))
            isNoteFocused = true
        }
    }
}

/// Every proposal, oldest first: who offered what, with what terms and note.
struct OfferHistoryList: View {
    let summary: OfferThreadSummary

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            SectionTitle("History")
            ForEach(summary.history) { step in
                VStack(alignment: .leading, spacing: 4) {
                    Text(step.line).font(.pe(15, step.isMine ? .regular : .semibold)).foregroundStyle(Color.peInk)
                    if let message = step.message { Text(message).font(.peSmall).foregroundStyle(Color.peTextSecondary) }
                    if let terms = step.termsNote { Text(terms).font(.peSmall).foregroundStyle(Color.peTextSecondary) }
                }
                .fixedSize(horizontal: false, vertical: true)
                .padding(.leading, 12)
                .overlay(alignment: .leading) { Rectangle().fill(Color.peBorderStrong).frame(width: 2) }
                .accessibilityElement(children: .combine)
            }
            if let due = summary.due { Text(due).font(.peSmall).foregroundStyle(Color.peTextMuted) }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .card()
    }
}

/// What the buyer can do with their pending offer, the same on the listing and in the Offers tab: withdraw it, and when
/// the seller countered, accept, counter back or decline, each asked first with the amount in words.
struct OfferAnswerControls: View {
    @State private var response: OfferResponse
    @State private var asking: OfferResponse.Action?
    @State private var isCountering = false
    @State private var fees: FeeTerms?
    @State private var isReadingFees = false
    @Environment(SessionModel.self) private var session

    private let counter: CounterSummary?
    private let listingName: String
    /// The listing's own, where its page is what shows these. Nil in the offers list.
    private let minInspectionDays: Int?
    private let assetType: String?
    private let report: (OfferNote?) -> Void
    private let api: OffersAPI
    private let recheck: OfferRecheck
    private let changed: OfferChanged
    @Binding private var coming: ComingPage?

    init(
        offerID: String, amountCents: Int64, currency: String, awaiting: OfferSide, counter: CounterSummary?, listingName: String,
        minInspectionDays: Int? = nil, assetType: String? = nil, api: OffersAPI, recheck: @escaping OfferRecheck, changed: @escaping OfferChanged,
        report: @escaping (OfferNote?) -> Void, coming: Binding<ComingPage?>
    ) {
        _response = State(initialValue: OfferResponse(
            offerID: offerID, amountCents: amountCents, currency: currency, awaiting: awaiting, api: api, recheck: recheck, changed: changed
        ))
        self.counter = counter
        self.listingName = listingName
        self.minInspectionDays = minInspectionDays
        self.assetType = assetType
        self.report = report
        self.api = api
        self.recheck = recheck
        self.changed = changed
        _coming = coming
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            if let counter, response.isTheirMove, response.done == nil {
                CounterCard(counter: counter, fees: fees.flatMap { $0.summary(priceCents: response.amountCents, currency: response.currency) }) {
                    isReadingFees = true
                }
            }
            // What happened goes to the screen's note, which outlasts these buttons.
            if let missing = response.requirements { RequirementsFailure(requirements: missing) }
            if response.isUnconfirmed {
                SubmitButton(title: "Check again", isWorking: response.working != nil, action: checkAgain)
            }
            ForEach(response.actions, id: \.self) { action in
                button(action)
                if action == .accept, response.canCounter {
                    Button("Counter back") { report(nil); isCountering = true }.buttonStyle(.brand(.outline))
                }
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .task { if response.isTheirMove, fees == nil { fees = try? await api.feeTerms() } }
        .confirmationDialog(
            asking.map { response.confirmation($0).title } ?? "", isPresented: Binding(get: { asking != nil }, set: { if !$0 { asking = nil } }),
            titleVisibility: .visible, presenting: asking
        ) { action in
            Button(response.confirmation(action).button, role: action == .accept ? nil : .destructive) { run(action) }
            Button("Not now", role: .cancel) {}
        } message: { action in
            Text(response.confirmation(action).message)
        }
        .sheet(isPresented: $isCountering) {
            CounterSheet(form: CounterForm(
                offerID: response.offerID, currentCents: response.amountCents, currency: response.currency,
                minInspectionDays: minInspectionDays ?? FeeTerms.shortestInspection(fees?.minInspectionDays, assetType: assetType),
                api: api, recheck: recheck, changed: changed
            ), listingName: listingName, report: report)
        }
        .sheet(isPresented: $isReadingFees) {
            NavigationStack {
                LegalDocumentView(client: session.client, kind: .fees)
                    .navigationTitle("Fees")
                    .toolbar { ToolbarItem(placement: .cancellationAction) { Button("Done") { isReadingFees = false } } }
            }
        }
    }

    @ViewBuilder
    private func button(_ action: OfferResponse.Action) -> some View {
        let isWorking = response.working == action
        switch action {
        case .accept:
            SubmitButton(title: response.title(action), isWorking: isWorking) { report(nil); asking = action }
        case .decline:
            Button(response.title(action)) { report(nil); asking = action }
                .buttonStyle(.brand(.outline))
                .accessibilityValue(isWorking ? "In progress" : "")
        case .withdraw:
            LinkButton(isWorking ? "Withdrawing…" : response.title(action)) { report(nil); asking = action }
        }
    }

    private func run(_ action: OfferResponse.Action) {
        Task {
            let worked = await response.run(action)
            if worked, let result = response.result {
                report(OfferNote(text: result, isProblem: false))
                if let path = response.dealPath { coming = ComingPage(path: path) }
            } else if let notice = response.notice {
                report(OfferNote(text: notice, isProblem: true))
            } else {
                announce(response.requirements?.message)
            }
        }
    }

    private func checkAgain() {
        Task {
            await response.checkAgain()
            if let result = response.result {
                report(OfferNote(text: result, isProblem: false))
                if let path = response.dealPath { coming = ComingPage(path: path) }
            } else if let notice = response.notice {
                report(OfferNote(text: notice, isProblem: true))
            }
        }
    }
}

/// The seller's counter-offer: price, terms, note, when it lapses, and the fees on that price.
private struct CounterCard: View {
    let counter: CounterSummary
    let fees: FeeSummary?
    let readFees: () -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            Text(counter.title).font(.pe(17, .semibold)).foregroundStyle(Color.peInk)
            if let terms = counter.terms { Text(terms).foregroundStyle(Color.peInk) }
            if let message = counter.message { Text(message).foregroundStyle(Color.peInk) }
            if let note = counter.termsNote { Text(note).foregroundStyle(Color.peInk) }
            if let answerBy = counter.answerBy { Text(answerBy).font(.peSmall).foregroundStyle(Color.peTextSecondary) }
            if let fees {
                VStack(alignment: .leading, spacing: 4) {
                    Text("Fees").font(.pe(14, .semibold)).foregroundStyle(Color.peTextSecondary)
                    ForEach(fees.lines, id: \.self) { Text("• \($0)").font(.peSmall).foregroundStyle(Color.peTextSecondary) }
                }
                .accessibilityElement(children: .combine)
                .padding(.top, 6)
                LinkButton("Full fee terms", action: readFees)
            }
        }
        .fixedSize(horizontal: false, vertical: true)
        .padding(16)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Color.brandTint, in: .rect(cornerRadius: 14))
    }
}
