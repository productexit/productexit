import MarketplaceCore
import ProductExitKit
import SwiftUI

/// The slot for making an offer, bidding, signing the NDA, asking the seller and watching. What it holds comes from the
/// server (`ListingSections.ActionArea`); the screens that act add their buttons here.
struct ListingActions: View {
    let area: ListingSections.ActionArea
    @Binding var coming: ComingPage?
    /// Opens `AskSellerSheet`.
    var message: () -> Void = {}

    var body: some View {
        VStack(alignment: .leading, spacing: 16) {
            if let nda = area.nda { NDACard(nda: nda) }
            if !area.requirements.isEmpty {
                Callout(text: "The seller asks buyers for: \(area.requirements.joined(separator: ", ")).", systemImage: "person.badge.shield.checkmark", tone: .neutral)
            }
            offer
            if area.canMessage {
                Button(action: message) { Label("Message the seller", systemImage: "bubble.left") }
                    .buttonStyle(.brand(.outline))
            }
        }
    }

    @ViewBuilder
    private var offer: some View {
        switch area.offer {
        case .yourDeal(let dealID):
            VStack(alignment: .leading, spacing: 12) {
                Text("You have a deal in progress on this listing.").foregroundStyle(Color.peInk)
                Button("Open your deal room") { coming = .deal(dealID) }.buttonStyle(.brand)
            }
            .card()
        case .yourListing(let productID):
            VStack(alignment: .leading, spacing: 12) {
                Text("This is your listing. Review offers and edit it in Studio.").foregroundStyle(Color.peInk)
                Button("Open Studio") { coming = .studio(productID: productID) }.buttonStyle(.brand(.outline))
            }
            .card()
        case .underOffer(let text):
            Callout(text: text, systemImage: "hourglass", tone: .orange)
        case .closed(let text):
            Callout(text: text, systemImage: "flag.checkered", tone: .neutral)
        case .bidding(let minimum, let standing):
            VStack(alignment: .leading, spacing: 6) {
                if let standing { Text(standing).font(.pe(16, .semibold)).foregroundStyle(Color.peInk) }
                Text(minimum).font(.peSmall).foregroundStyle(Color.peTextSecondary)
            }
            .accessibilityElement(children: .combine)
        case .pendingOffer(let offer):
            Callout(text: offer.text, systemImage: "paperplane", tone: .brand)
        case .offers:
            EmptyView()
        }
    }
}

struct NDACard: View {
    let nda: ListingSections.NDANotice

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            Label(nda.title, systemImage: "lock")
                .font(.pe(17, .semibold))
                .foregroundStyle(Color.peInk)
                .accessibilityAddTraits(.isHeader)
            Text(nda.message).font(.peBody).foregroundStyle(Color.peTextSecondary).fixedSize(horizontal: false, vertical: true)
            if !nda.unlocked || nda.isSeller {
                FlowLayout(spacing: 6) {
                    ForEach(nda.hidden, id: \.self) { Badge($0, tone: .neutral, systemImage: "lock") }
                }
                .accessibilityElement(children: .ignore)
                .accessibilityLabel("Hidden until the NDA is approved: \(nda.hidden.joined(separator: ", "))")
            }
            NDAActions(nda: nda)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .card()
    }
}
