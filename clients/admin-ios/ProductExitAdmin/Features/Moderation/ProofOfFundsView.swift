import AdminCore
import ProductExitKit
import SwiftUI

/// Statements buyers uploaded. Set a tier from one, or reject it.
struct ProofOfFundsView: View {
    let env: AdminEnvironment

    var body: some View {
        LoadedList(
            "Proof of funds",
            filters: [
                .init(value: ProofStatus?.some(.pending), title: "Pending"), .init(value: .some(.verified), title: "Verified"),
                .init(value: .some(.rejected), title: "Rejected"), .init(value: .some(.expired), title: "Expired"), .init(value: nil, title: "All"),
            ],
            initial: .some(.pending), empty: { _ in "Nothing in this queue" },
            load: { [client = env.client] in try await ProofsAPI.list(client, status: $0) }
        ) {
            Secondary("Set a tier from the statement, or reject it. The file is removed 30 days after you decide.")
        } row: { proof, reload in
            ProofCard(client: env.client, proof: proof, reload: reload)
        }
    }
}

private struct ProofCard: View {
    let client: APIClient
    let proof: ProofOfFunds
    let reload: Reload
    @State private var isVerifying = false
    @State private var confirmation: Confirmation?

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            NavigationLink(value: AdminRoute.user(proof.userId)) {
                VStack(alignment: .leading, spacing: 2) {
                    Text(proof.displayName).font(.pe(17, .semibold)).foregroundStyle(Color.brand)
                    Text(proof.email).font(.peSmall).foregroundStyle(Color.peTextSecondary)
                }
            }
            FlowLayout {
                Badge(proof.status.rawValue.capitalized, tone: proof.status == .verified ? .green : proof.status == .pending ? .amber : .neutral)
                Badge(proof.method == .document ? "Statement" : "Plaid")
                if proof.tier != .none { Badge(proof.tier.label, tone: .brand) }
            }
            Secondary("Sent \(proof.createdAt.day)" + (proof.expiresAt.map { " · expires \($0.day)" } ?? ""))
            if !proof.rejectionReason.isEmpty { Secondary("Rejected: \(proof.rejectionReason)") }
            if proof.status == .pending {
                if proof.hasDocument {
                    DocumentButton(title: "View statement", filename: proof.filename.isEmpty ? "statement.pdf" : proof.filename) {
                        try await ProofsAPI.document(client, id: proof.id)
                    }
                }
                HStack(spacing: 12) {
                    Button("Reject…") {
                        confirmation = Confirmation(
                            title: "Reject \(proof.displayName)'s proof of funds", message: "They see the reason.", button: "Reject", isDestructive: true,
                            reason: .init(label: "Reason", limit: 500, lines: 2)
                        ) { try await ProofsAPI.reject(client, id: proof.id, reason: $0.reason) }
                    }
                    .buttonStyle(.brand(.danger))
                    Button("Verify…") { isVerifying = true }.buttonStyle(.brand)
                }
            }
        }
        .card(padding: 16)
        .confirmation($confirmation, reload: reload)
        .sheet(isPresented: $isVerifying) { VerifyProofEditor(client: client, proof: proof, reload: reload) }
    }
}

private struct VerifyProofEditor: View {
    let client: APIClient
    let proof: ProofOfFunds
    let reload: Reload
    @State private var tier = ProofTier.under50k

    var body: some View {
        EditorScreen(
            title: "Verify funds", saveTitle: "Verify", isDirty: false, savesUnchanged: true,
            save: { try await ProofsAPI.verify(client, id: proof.id, tier: tier) }, reload: reload
        ) {
            Text(proof.displayName).headingStyle().foregroundStyle(Color.peInk)
            Choices(label: "The tier the statement supports", options: ProofTier.allCases.map { .init(value: $0, title: $0.label) }, selection: $tier)
        }
    }
}
