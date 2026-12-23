import AdminCore
import ProductExitKit
import SwiftUI

/// Revenue exports from sellers of social channels. Approve or decline what they claim.
struct ChannelReviewsView: View {
    let env: AdminEnvironment
    var focusID: String?

    var body: some View {
        LoadedList(
            AdminSection.channelReviews.title,
            filters: [
                .init(value: ChannelReviewStatus.pending, title: "Pending"), .init(value: .approved, title: "Approved"), .init(value: .declined, title: "Declined"),
            ],
            initial: .pending, focusID: focusID, empty: { _ in "Nothing in this queue" },
            load: { [client = env.client] in try await ChannelReviewsAPI.list(client, status: $0) }
        ) {
            Secondary("Compare the exports with what the seller claims. Approving marks the revenue as reviewed by staff. It isn't verified revenue.")
        } row: { review, actions in
            ChannelReviewCard(client: env.client, review: review, actions: actions)
        }
    }
}

private struct ChannelReviewCard: View {
    let client: APIClient
    let review: ChannelReview
    let actions: ListActions

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            Text(review.productName).font(.pe(17, .semibold)).foregroundStyle(Color.peInk).accessibilityAddTraits(.isHeader)
            Badge(review.status.label, tone: review.status == .approved ? .green : review.status == .pending ? .amber : .neutral)
            if let claims = review.otherClaims { Notice(claims, title: "Claimed more than once", tone: .danger) }
            FactList([
                Fact("Seller", "\(review.sellerName) · \(review.sellerEmail)", route: .user(review.sellerId)),
                Fact("Channel", review.channelUrl, url: review.channelLink),
                Fact("Claimed monthly revenue", review.claimedRevenue.short),
                Fact("Period", review.period),
                Fact("Sent", review.submittedAt.moment),
            ] + (review.decidedAt.map { [Fact("Decided", $0.moment)] } ?? []))
            if !review.reason.isEmpty { Secondary("Declined: \(review.reason)") }
            if review.files.isEmpty { Secondary("No files") }
            ForEach(review.files) { file in
                DocumentButton(title: "\(file.fileName) (\(file.sizeBytes.formatted(.byteCount(style: .file))))", filename: file.fileName) {
                    try await ChannelReviewsAPI.file(client, reviewID: review.id, fileID: file.id)
                }
            }
            if review.status == .pending {
                HStack(spacing: 12) {
                    Button("Decline…", action: decline).buttonStyle(.brand(.danger))
                    Button("Approve…", action: approve).buttonStyle(.brand)
                }
            }
        }
        .card(padding: 16)
    }

    private func decline() {
        actions.confirm(Confirmation(
            title: "Decline the revenue review of \(review.productName)", message: "The seller sees the reason.", button: "Decline", isDestructive: true,
            reason: .init(label: "Reason", limit: 1000)
        ) { try await ChannelReviewsAPI.decline(client, id: review.id, reason: $0.reason) })
    }

    private func approve() {
        let effect = "This marks \(review.claimedRevenue.short) a month as reviewed by staff, not as verified revenue. The seller is told."
        actions.confirm(Confirmation(
            title: "Approve the revenue review of \(review.productName)", message: [review.otherClaims, effect].compactMap(\.self).joined(separator: "\n\n"), button: "Approve"
        ) { _ in try await ChannelReviewsAPI.approve(client, id: review.id) })
    }
}
