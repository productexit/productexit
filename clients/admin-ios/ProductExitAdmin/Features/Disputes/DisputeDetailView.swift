import AdminCore
import ProductExitKit
import SwiftUI

/// One dispute with the deal room beside it, read-only, plus notes and the resolution.
struct DisputeDetailView: View {
    let env: AdminEnvironment
    let id: String

    var body: some View {
        // The server logs every view, so coming back to this screen isn't a new one.
        LoadedScreen("Dispute", refreshesOnReturn: false) { [client = env.client, id] in
            try await DisputesAPI.detail(client, id: id)
        } content: { dispute, reload in
            DisputeContent(env: env, detail: dispute, reload: reload)
        }
    }
}

private struct DisputeContent: View {
    let env: AdminEnvironment
    let detail: DisputeDetail
    let reload: Reload
    @State private var sheet: Sheet?

    private enum Sheet: Identifiable { case note, resolve; var id: Self { self } }
    private var dispute: Dispute { detail.summary }

    var body: some View {
        ScreenScroll {
            VStack(alignment: .leading, spacing: 10) {
                Text(dispute.listingName).headingStyle(26).foregroundStyle(Color.peInk).accessibilityAddTraits(.isHeader)
                FlowLayout {
                    Badge(dispute.status == .open ? "Open" : "Resolved", tone: dispute.status == .open ? .orange : .green)
                    Badge(DealStatus.label(detail.deal.status))
                }
                FactList([
                    Fact("Deal", "#\(dispute.dealReference) · \(dispute.amount.short)"),
                    Fact("Opened", "by \(dispute.openedByName), \(dispute.createdAt.moment)"),
                    Fact("Listing", dispute.listingName, route: .listing(dispute.listingId)),
                ])
            }
            .card()
            Notice("Read-only view of the deal room. Every view is logged. Disputes can't move escrow money: Escrow.com holds the funds and its own process decides them.")
            SectionCard(title: "The issue") {
                Prose(dispute.reason)
                if dispute.status == .resolved {
                    Notice(dispute.resolutionNote, title: "Resolved \(dispute.resolvedAt?.day ?? ""): \(dispute.outcome?.label.lowercased() ?? "closed")", tone: .good)
                }
            }
            party("Buyer", detail.buyerCheck)
            party("Seller", detail.sellerCheck)
            escrow
            SectionCard(title: "Agreements") {
                if detail.deal.agreements.isEmpty { Secondary("None.") }
                ForEach(Array(detail.deal.agreements.enumerated()), id: \.offset) { _, agreement in
                    line(agreement.label(supportDays: detail.deal.supportDays),
                         "Buyer \(signed(agreement.buyerSignedAt)), seller \(signed(agreement.sellerSignedAt))")
                }
            }
            SectionCard(title: "Handover items") {
                if detail.deal.items.isEmpty { Secondary("None.") }
                ForEach(detail.deal.items) { item in
                    let sent = item.sentAt.map { "Sent \($0.moment)" } ?? "Not sent"
                    line(item.title, sent + (item.confirmedAt.map { ", confirmed \($0.moment)" } ?? (item.sentAt == nil ? "" : ", not confirmed")))
                }
            }
            if !detail.documents.isEmpty { documents }
            notes
            SectionCard(title: "Deal activity", detail: "Newest first.") {
                ForEach(detail.deal.activity) { entry in
                    VStack(alignment: .leading, spacing: 2) {
                        Text("\(entry.author) · \(entry.createdAt.moment)").font(.peCaption).foregroundStyle(Color.peTextMuted)
                        Text(entry.text(currency: detail.deal.currency, supportDays: detail.deal.supportDays))
                            .font(.peBody).foregroundStyle(Color.peInk).textSelection(.enabled)
                    }
                    .accessibilityElement(children: .combine)
                }
            }
        }
        .actionBar(actions)
        .sheet(item: $sheet) {
            switch $0 {
            case .note: DisputeNoteEditor(client: env.client, id: dispute.id, reload: reload)
            case .resolve: ResolveDisputeEditor(client: env.client, detail: detail, reload: reload)
            }
        }
    }

    private var actions: [ActionItem] {
        let note = ActionItem("Add a note…", "square.and.pencil") { sheet = .note }
        return detail.canResolve ? [ActionItem("Resolve dispute…", "checkmark.seal") { sheet = .resolve }, note] : [note]
    }

    private func party(_ title: String, _ party: DisputeDetail.PartyCheck) -> some View {
        SectionCard(title: title) {
            FactList([
                Fact("Name", party.displayName, route: env.isAdmin ? .user(party.id) : nil),
                Fact("Identity", party.kycStatus.spaced.capitalizedFirst), Fact("Background check", party.backgroundCheckStatus.spaced.capitalizedFirst),
            ])
        }
    }

    private var escrow: some View {
        SectionCard(title: "Escrow") {
            if let escrow = detail.deal.escrow {
                FactList([
                    Fact("Escrow.com transaction", escrow.transactionId, url: URL(string: escrow.url)),
                    Fact("Status", escrow.status.spaced.capitalizedFirst),
                    Fact("Agreed", "Buyer \(escrow.buyerAgreed ? "agreed" : "not agreed"), seller \(escrow.sellerAgreed ? "agreed" : "not agreed")"),
                ])
            } else {
                Secondary("No escrow transaction yet.")
            }
        }
    }

    private var documents: some View {
        SectionCard(title: "Signed documents", detail: "Each download is written to the audit log.") {
            ForEach(Array(detail.documents.enumerated()), id: \.offset) { _, document in
                line(document.title, "The \(document.role)'s copy · signed \(document.signedAt.day)")
                if document.isReady {
                    DocumentButton(title: "Open the \(document.role)'s copy", filename: document.filename) {
                        try await DisputesAPI.document(env.client, disputeID: dispute.id, documentID: document.id, party: document.role)
                    }
                } else {
                    Secondary("Preparing the PDF…")
                }
            }
        }
    }

    private var notes: some View {
        SectionCard(title: "Notes") {
            if detail.notes.isEmpty { Secondary("No notes yet.") }
            ForEach(detail.notes) { note in
                VStack(alignment: .leading, spacing: 6) {
                    Secondary("\(note.authorName) · \(note.createdAt.moment)")
                    Badge(note.visibility == .internal ? "Internal" : "Visible to both parties", tone: note.visibility == .internal ? .neutral : .brand)
                    Prose(note.body)
                }
            }
        }
    }

    private func signed(_ date: Date?) -> String { date.map { "signed \($0.moment)" } ?? "unsigned" }

    private func line(_ title: String, _ detail: String) -> some View {
        VStack(alignment: .leading, spacing: 2) {
            Text(title).font(.peBody).foregroundStyle(Color.peInk)
            Secondary(detail)
        }
        .accessibilityElement(children: .combine)
    }
}

private struct DisputeNoteEditor: View {
    let client: APIClient
    let id: String
    let reload: Reload
    @State private var text = ""
    @State private var visibility = DisputeDetail.Visibility.internal

    private var body_: String { text.trimmingCharacters(in: .whitespacesAndNewlines) }

    var body: some View {
        EditorScreen(
            title: "Add a note", saveTitle: visibility == .parties ? "Send" : "Add", isDirty: !body_.isEmpty, canSave: text.count <= 4000,
            save: { try await DisputesAPI.addNote(client, id: id, body: body_, visibility: visibility) }, reload: reload
        ) {
            InputField(label: "Note", text: $text, limit: 4000, lines: 5)
            Choices(label: "Who can see it", options: [
                .init(value: .internal, title: "Internal only"),
                .init(value: .parties, title: "Send to both parties", detail: "It appears in the deal room as “Product Exit support” and is emailed to the buyer and the seller."),
            ], selection: $visibility)
        }
    }
}

private struct ResolveDisputeEditor: View {
    let client: APIClient
    let detail: DisputeDetail
    let reload: Reload
    private let options: ResolveOptions
    @State private var outcome: DisputeOutcome
    @State private var note = ""

    init(client: APIClient, detail: DisputeDetail, reload: @escaping Reload) {
        self.client = client
        self.detail = detail
        self.reload = reload
        options = ResolveOptions(detail)
        _outcome = State(initialValue: options.initial)
    }

    private var text: String { note.trimmingCharacters(in: .whitespacesAndNewlines) }

    var body: some View {
        EditorScreen(
            title: "Resolve dispute", saveTitle: "Resolve", isDirty: !text.isEmpty, canSave: note.count <= 4000,
            save: { try await DisputesAPI.resolve(client, id: detail.summary.id, outcome: outcome, note: text) }, reload: reload
        ) {
            Text(detail.summary.listingName).headingStyle().foregroundStyle(Color.peInk)
            if options.dealHasEnded {
                Notice("This deal has already ended (\(DealStatus.label(detail.summary.dealStatus).lowercased())). This closes the dispute and leaves the deal and its listing as they are.")
            } else {
                Choices(label: "Outcome", options: [
                    .init(value: .resume, title: "Resume the deal", detail: "Where it was (\(detail.summary.statusBeforeDispute.map(DealStatus.label)?.lowercased() ?? "unknown"))."),
                    .init(value: .cancel, title: "Cancel the deal",
                          detail: "Puts the listing back on the market, unless the seller is suspended. " + (detail.funded ? "Not available: money is, or may be, held by Escrow.com." : "Only before funding."),
                          isEnabled: options.allowed.contains(.cancel)),
                    .init(value: .referToEscrow, title: "Refer to Escrow.com",
                          detail: "The deal stays paused until Escrow.com releases or refunds the payment." + (detail.funded ? "" : " Nothing is held yet."),
                          isEnabled: options.allowed.contains(.referToEscrow)),
                ], selection: $outcome)
            }
            InputField(label: "Note, emailed to both parties", text: $note, limit: 4000, lines: 5)
        }
    }
}

extension String {
    var capitalizedFirst: String { prefix(1).uppercased() + dropFirst() }
}
