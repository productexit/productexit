import AdminCore
import ProductExitKit
import SwiftUI

/// Flagged referrals to clear or void, and the rewards to pay.
struct ReferralsView: View {
    let env: AdminEnvironment
    @State private var confirmation: Confirmation?

    private struct Page: Sendable { let flagged: [FlaggedReferral]; let rewards: [ReferralReward] }

    var body: some View {
        LoadedScreen("Referrals") { [client = env.client] in
            async let flagged = ReferralsAPI.flagged(client)
            async let rewards = ReferralsAPI.rewardsToPay(client)
            return try await Page(flagged: flagged, rewards: rewards)
        } content: { page, reload in
            ScreenScroll {
                Secondary("Check flagged referrals before they earn anything. Pay approved rewards by bank or PayPal, then record the reference.")
                heading("Ready to pay", page.rewards.count)
                if page.rewards.isEmpty { Secondary("No approved rewards waiting.") }
                ForEach(page.rewards) { reward($0) }
                heading("Flagged", page.flagged.count)
                if page.flagged.isEmpty { Secondary("Nothing waiting.") }
                ForEach(page.flagged) { flagged($0) }
            }
            .confirmation($confirmation, reload: reload)
        }
    }

    private func heading(_ title: String, _ count: Int) -> some View {
        Text("\(title) (\(count))").headingStyle().foregroundStyle(Color.peInk).accessibilityAddTraits(.isHeader)
    }

    private func reward(_ reward: ReferralReward) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            Text(reward.amount.formatted()).headingStyle(22).foregroundStyle(Color.peInk)
            FactList([Fact("To", reward.referrerName, route: .user(reward.referrerId)), Fact("For", "SLB-\(reward.dealNumber)"), Fact("Available since", reward.availableAt.day)])
            DocumentButton(title: "View W-9", filename: "W-9") { try await ReferralsAPI.taxForm(env.client, referrerID: reward.referrerId) }
            Button("Mark paid…") {
                confirmation = Confirmation(
                    title: "Mark \(reward.amount.formatted()) to \(reward.referrerName) as paid?",
                    message: "This records a payment you have already made. It doesn't send any money.", button: "Mark paid",
                    reason: .init(label: "Bank or PayPal reference", limit: 200, lines: 1)
                ) { try await ReferralsAPI.pay(env.client, rewardID: reward.id, reference: $0.reason) }
            }
            .buttonStyle(.brand)
        }
        .card(padding: 16)
    }

    private func flagged(_ referral: FlaggedReferral) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            Text(referral.referredName).font(.pe(17, .semibold)).foregroundStyle(Color.peInk)
            Secondary("\(referral.referredEmail) · \(referral.createdAt.day)")
            FactList([
                Fact("Account", referral.referredName, route: .user(referral.referredUserId)),
                Fact("Referred by", referral.referrerName, route: .user(referral.referrerId)), Fact("Why", referral.reasons.joined(separator: "\n")),
            ])
            HStack(spacing: 12) {
                Button("Void…") {
                    confirmation = Confirmation(
                        title: "Void \(referral.referrerName)'s referral of \(referral.referredName)?", message: "It never earns a reward.", button: "Void referral", isDestructive: true
                    ) { _ in try await ReferralsAPI.void(env.client, id: referral.id) }
                }
                .buttonStyle(.brand(.danger))
                Button("It's genuine…") {
                    confirmation = Confirmation(
                        title: "Clear \(referral.referrerName)'s referral of \(referral.referredName)?", message: "It can earn rewards from now on.", button: "It's genuine: clear"
                    ) { _ in try await ReferralsAPI.clear(env.client, id: referral.id) }
                }
                .buttonStyle(.brand(.outline))
            }
        }
        .card(padding: 16)
    }
}
