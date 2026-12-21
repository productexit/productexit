import MarketplaceCore
import ProductExitKit
import SwiftUI

/// What the bidding panel needs from the page: the listing as last read, and a way to read it again (`view=0`).
struct AuctionPanelContext {
    let listing: ListingDetail
    /// Reads the listing again and returns it, or nil when that failed.
    let reload: @MainActor () async -> ListingDetail?
}

extension EnvironmentValues {
    /// Set by `ListingPage` around its sections, for the action area's bidding case.
    @Entry var auctionPanel: AuctionPanelContext?
}

/// Bidding on a live auction, in the listing's action area: time left (the page's only countdown while bidding), how
/// the viewer's bid stands, the bid field with the server's minimum, the terms to acknowledge, a confirmation, and the
/// website's notes. The price card above has the current bid, the bid count and the reserve; the bid history below has
/// the last 20 bids by alias.
struct AuctionPanel: View {
    @Environment(\.auctionPanel) private var context
    @Environment(SessionModel.self) private var session

    var body: some View {
        if let context {
            AuctionBidForm(listing: context.listing, api: BidsAPI(client: session.client), reload: context.reload)
        }
    }
}

private struct AuctionBidForm: View {
    @Environment(PushRegistration.self) private var push
    let listing: ListingDetail
    @State private var bidding: Bidding
    @State private var isReadingTerms = false
    /// The standing their own bid left, which its outcome already announced.
    @State private var ownBidStanding: String??
    @FocusState private var isAmountFocused: Bool
    @AccessibilityFocusState private var spoken: Spoken?
    @Environment(SessionModel.self) private var session
    @Environment(SignInPrompt.self) private var signInPrompt
    @Environment(\.scenePhase) private var scenePhase

    private enum Spoken: Hashable { case clock, amount, acknowledgement, result }

    init(listing: ListingDetail, api: BidsAPI, reload: @escaping @MainActor () async -> ListingDetail?) {
        self.listing = listing
        _bidding = State(initialValue: Bidding(listing: listing, api: api, reload: reload))
    }

    var body: some View {
        // One clock for the countdown and the form: the form goes in the second the box says the auction ended.
        TimelineView(.periodic(from: .now, by: 1)) { context in
            let live = bidding.isLive(at: context.date)
            VStack(alignment: .leading, spacing: 16) {
                countdown(at: context.date)
                if live { form }
                // Outside the form, so a last-second bid's outcome stays when the form goes.
                outcome
            }
            .onChange(of: live) {
                if !live {
                    spoken = .clock // what had focus is gone
                    announce(bidding.endAnnouncement(at: context.date))
                }
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .card()
        // Only while the page is on screen and the app is active; it also stops by itself when the server says the
        // auction is closed.
        .task(id: scenePhase == .active) {
            guard scenePhase == .active else { return }
            await bidding.poll()
        }
        .onChange(of: listing) { bidding.update(listing) }
        .onChange(of: session.user?.id) { bidding.personChanged() }
        // As the website's role="status": VoiceOver hears when they're outbid, or lead again.
        // Not while their own bid's outcome is said, nor at the end, which says it with the end.
        .onChange(of: bidding.standing) { _, standing in
            if bidding.isPlacing || standing == ownBidStanding {
                ownBidStanding = nil
                return
            }
            if bidding.isLive { announce(standing) }
        }
        .confirmationDialog(
            bidding.confirming?.title ?? "", isPresented: isConfirming, titleVisibility: .visible, presenting: bidding.confirming
        ) { confirmation in
            // The amount they were shown, whatever the field or the minimum says by now.
            Button("Place bid") { place(confirmation.amountCents) }
            Button("Cancel", role: .cancel) {}
        } message: { confirmation in
            Text(confirmation.message)
        }
        .sheet(isPresented: $isReadingTerms) {
            NavigationStack {
                LegalDocumentView(client: session.client, kind: .terms)
                    .toolbar {
                        ToolbarItem(placement: .confirmationAction) { Button("Done") { isReadingTerms = false } }
                    }
            }
        }
        .asksBeforeLeaving(!bidding.amountText.isEmpty)
    }

    @ViewBuilder
    private var form: some View {
        if let standing = bidding.standing {
            Callout(text: standing, systemImage: bidding.viewerStatus == .leading ? "crown" : "arrow.up.circle", tone: bidding.viewerStatus == .leading ? .brand : .orange)
        }
        amountField
        acknowledgement
        SubmitButton(title: "Place bid", isWorking: bidding.isPlacing) {
            signInPrompt.require { review() }
        }
        Text(Bidding.notes)
            .font(.peSmall)
            .foregroundStyle(Color.peTextMuted)
            .fixedSize(horizontal: false, vertical: true)
    }

    /// What came of their bid, and why it was refused.
    @ViewBuilder
    private var outcome: some View {
        if let result = bidding.result {
            SuccessLabel(result).accessibilityFocused($spoken, equals: .result)
        }
        if let notice = bidding.formError { NoticeView(text: notice) }
        if let requirements = bidding.requirements { RequirementsFailure(requirements: requirements) }
    }

    // MARK: Parts

    private func countdown(at date: Date) -> some View {
        VStack(alignment: .leading, spacing: 4) {
            if let clock = bidding.clock(at: date), !clock.hasEnded {
                Text("Time left").font(.peSmall).foregroundStyle(Color.peTextMuted)
                Text(clock.text).font(.peMono(24, relativeTo: .title2)).foregroundStyle(Color.peInk)
                if let ends = bidding.ends { Text(ends).font(.peSmall).foregroundStyle(Color.peTextMuted) }
            } else {
                Text(bidding.endedText(at: date)).font(.pe(16, .semibold)).foregroundStyle(Color.peInk)
            }
        }
        .padding(16)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Color.peInset, in: .rect(cornerRadius: 12))
        // The words change once a minute at most, however often the digits do.
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(spokenCountdown(at: date))
        .accessibilityFocused($spoken, equals: .clock)
    }

    private func spokenCountdown(at date: Date) -> String {
        guard let clock = bidding.clock(at: date), !clock.hasEnded else {
            return bidding.endedText(at: date)
        }
        return ["Time left: \(clock.spoken).", bidding.ends.map { "\($0)." }].compactMap(\.self).joined(separator: " ")
    }

    private var amountField: some View {
        LabeledField("Your bid", hint: bidding.minimumText, problem: bidding.fieldError) {
            HStack(spacing: 6) {
                Text(bidding.currencySymbol).foregroundStyle(Color.peTextMuted).accessibilityHidden(true)
                TextField(bidding.placeholder, text: $bidding.amountText)
                    .keyboardType(.numberPad)
                    .font(.peMono(17, relativeTo: .body))
                    .focused($isAmountFocused)
                    .accessibilityLabel(forField: "Your bid, in \(listing.currency)", problem: bidding.fieldError)
                    .accessibilityHint("\(bidding.minimumText). Leave it empty to bid the minimum.")
                    .accessibilityFocused($spoken, equals: .amount)
            }
        }
        .toolbar {
            if isAmountFocused {
                ToolbarItemGroup(placement: .keyboard) {
                    Spacer()
                    Button("Done") { isAmountFocused = false }
                }
            }
        }
    }

    private var acknowledgement: some View {
        VStack(alignment: .leading, spacing: 0) {
            Toggle(isOn: $bidding.acknowledged) {
                Text(Bidding.acknowledgement).foregroundStyle(Color.peInk).fixedSize(horizontal: false, vertical: true)
            }
            .frame(minHeight: 44)
            .accessibilityLabel(forField: Bidding.acknowledgement, problem: bidding.acknowledgementError)
            .accessibilityFocused($spoken, equals: .acknowledgement)
            if let problem = bidding.acknowledgementError { ProblemText(problem).accessibilityHidden(true) }
            LinkButton("Read the Terms") { isReadingTerms = true }
        }
    }

    // MARK: Actions

    private var isConfirming: Binding<Bool> {
        Binding(get: { bidding.confirming != nil }, set: { if !$0 { bidding.cancelReview() } })
    }

    private func review() {
        guard !bidding.review() else { return }
        if bidding.fieldError != nil {
            isAmountFocused = true
            spoken = .amount
        } else if bidding.acknowledgementError != nil {
            spoken = .acknowledgement
        }
        announce(bidding.fieldError ?? bidding.acknowledgementError)
    }

    private func place(_ cents: Int64) {
        isAmountFocused = false
        Task {
            await bidding.place(amountCents: cents)
            ownBidStanding = .some(bidding.standing)
            if bidding.result != nil {
                spoken = .result
                announce(bidding.result)
                await push.offerAfterAction()
            } else if bidding.fieldError != nil {
                spoken = .amount
                announce(bidding.fieldError)
            } else {
                announce(bidding.formError ?? bidding.requirements?.message)
            }
        }
    }
}
