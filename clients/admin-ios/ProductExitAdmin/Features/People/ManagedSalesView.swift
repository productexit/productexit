import AdminCore
import ProductExitKit
import SwiftUI

/// Enquiries from sellers above the threshold.
struct ManagedSalesView: View {
    let env: AdminEnvironment

    var body: some View {
        LoadedList(
            "Managed sale inquiries",
            filters: [.init(value: LeadStatus?.none, title: "All")] + LeadStatus.allCases.map { .init(value: $0, title: $0.title) },
            initial: LeadStatus?.none, empty: { _ in "No inquiries" },
            load: { [client = env.client] in try await ManagedSalesAPI.leads(client, status: $0) }
        ) {
            Secondary("Set the agreed fee and broker on the listing.")
        } row: { lead, reload in
            LeadCard(client: env.client, lead: lead, reload: reload)
        }
    }
}

private struct LeadCard: View {
    let client: APIClient
    let lead: ManagedLead
    let reload: Reload
    @State private var isSettingTerms = false
    @State private var runner = ActionRunner()

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            Text(lead.name).font(.pe(17, .semibold)).foregroundStyle(Color.peInk)
            Secondary("Asking \(lead.askingPrice)")
            if let url = URL(string: "mailto:\(lead.sellerEmail)") { Link("\(lead.sellerName) · \(lead.sellerEmail)", destination: url).font(.peSmall) }
            Secondary(lead.createdAt.day)
            if !lead.message.isEmpty { Prose(lead.message) }
            HStack {
                Text("Status").font(.peBody).foregroundStyle(Color.peTextSecondary)
                Spacer()
                Menu {
                    ForEach(LeadStatus.allCases) { status in
                        Button { set(status) } label: { if status == lead.status { Label(status.title, systemImage: "checkmark") } else { Text(status.title) } }
                    }
                } label: {
                    Label(runner.isRunning ? "Saving…" : lead.status.title, systemImage: "chevron.up.chevron.down").font(.pe(16, .semibold)).frame(minHeight: 44)
                }
                .accessibilityLabel("Status: \(lead.status.title)")
            }
            if let error = runner.error { ErrorText(error) }
            if !lead.listingId.isEmpty {
                Button("Fee and broker…") { isSettingTerms = true }.buttonStyle(.brand(.outline))
                NavigationLink("Open listing", value: AdminRoute.listing(lead.listingId)).buttonStyle(.brand(.outline))
            }
        }
        .card(padding: 16)
        .sheet(isPresented: $isSettingTerms) { ManagedTermsEditor(client: client, listingID: lead.listingId, name: lead.name, reload: reload) }
    }

    private func set(_ status: LeadStatus) {
        guard status != lead.status else { return }
        Task { await runner.run(reload: reload) { try await ManagedSalesAPI.setStatus(client, id: lead.id, status) } }
    }
}

struct ManagedTermsEditor: View {
    let client: APIClient
    let listingID: String
    let name: String
    let reload: Reload
    @State private var fee = ""
    @State private var brokerID: String?

    private var basisPoints: Int? { FormParsing.basisPoints(fee, max: 1000) }

    var body: some View {
        EditorScreen(
            title: "Fee and broker", isDirty: !fee.isEmpty || brokerID != nil, savesUnchanged: true, canSave: fee.isEmpty || basisPoints != nil,
            save: { try await ManagedSalesAPI.setTerms(client, listingID: listingID, feeBasisPoints: basisPoints, brokerID: brokerID) }, reload: reload
        ) {
            Text(name).headingStyle().foregroundStyle(Color.peInk)
            Notice("This replaces both the fee and the broker. The app can't show the ones set now.", tone: .warning)
            InputField(label: "Managed fee (%)", text: $fee, prompt: "Use the plan's fee", help: "From 0 to 10, such as 3.5. Leave it blank to use the plan's fee.", keyboard: .decimalPad)
            StaffPicker(client: client, label: "Broker", none: "No broker", selection: $brokerID)
            Secondary("The broker is a staff member who can read this listing's inquiries. Every view is logged.")
        }
    }
}

/// The broker's view of a managed listing: the seller's Studio and the buyer inquiries.
struct ManagedListingView: View {
    let env: AdminEnvironment
    let id: String

    var body: some View {
        LoadedScreen("Broker view", refreshesOnReturn: false) { [client = env.client, id] in
            try await ManagedSalesAPI.brokerView(client, listingID: id)
        } content: { view, _ in
            ScreenScroll {
                VStack(alignment: .leading, spacing: 10) {
                    Text(view.studio.name).headingStyle(24).foregroundStyle(Color.peInk).accessibilityAddTraits(.isHeader)
                    if !view.studio.tagline.isEmpty { Secondary(view.studio.tagline) }
                    ListingStatusBadge(status: view.listing.status)
                    FactList([
                        Fact("Seller", view.listing.sellerName), Fact("Asking price", view.askingPrice.short),
                        Fact("MRR", view.mrr?.short ?? "Not stated"), Fact("Stage", view.studio.stage.spaced.capitalizedFirst), Fact("Readiness", view.readinessText),
                    ])
                }
                .card()
                Notice(view.inquiries.count == 1 ? "1 conversation. This view is logged." : "\(view.inquiries.count) conversations. This view is logged.")
                ForEach(view.inquiries) { inquiry in
                    SectionCard(title: inquiry.buyerName, detail: inquiry.lastMessageAt.moment) {
                        ForEach(Array(inquiry.messages.enumerated()), id: \.offset) { _, message in
                            VStack(alignment: .leading, spacing: 2) {
                                Secondary("\(message.senderName) · \(message.createdAt.moment)")
                                Prose(message.body)
                            }
                        }
                    }
                }
            }
        }
    }
}
