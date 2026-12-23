import MarketplaceCore
import ProductExitKit
import SwiftUI

/// A YouTube channel for sale: its facts, what our team reviewed, the seller's notes, and how it changes hands.
struct ChannelSection: View {
    let channel: ListingSections.Channel
    @State private var leaving: ListingSections.Links.Destination?

    var body: some View {
        VStack(alignment: .leading, spacing: 14) {
            SectionTitle("The channel")
            if let link = channel.link {
                Button { leaving = link } label: {
                    Label(link.label, systemImage: "arrow.up.right")
                        .font(.pe(15, .medium))
                        .foregroundStyle(Color.peInk)
                        .padding(.horizontal, 14)
                        .frame(minHeight: 44)
                        .overlay { Capsule().strokeBorder(Color.peBorder) }
                        .contentShape(.capsule)
                }
                .buttonStyle(.plain)
                .accessibilityHint("Opens \(link.host) in Safari, after asking")
            }
            ForEach(Array(channel.facts.enumerated()), id: \.element.id) { index, fact in
                if index > 0 { Hairline() }
                AdaptiveRow {
                    Text(fact.label).font(.peSmall).foregroundStyle(Color.peTextMuted)
                    Spacer(minLength: 12)
                    Text(fact.value).font(.pe(16)).foregroundStyle(Color.peInk).fixedSize(horizontal: false, vertical: true)
                }
                .accessibilityElement(children: .combine)
            }
            if let review = channel.review { part(review.title, review.explanation) }
            if let notes = channel.contentNotes { part("Content notes from the seller", notes) }
            part("How the channel transfers", channel.transfer)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .card()
        .asksBeforeOpening($leaving)
    }

    private func part(_ title: String, _ text: String) -> some View {
        VStack(alignment: .leading, spacing: 4) {
            Text(title)
                .font(.pe(16, .semibold))
                .foregroundStyle(Color.peInk)
                .fixedSize(horizontal: false, vertical: true)
                .accessibilityAddTraits(.isHeader)
            Text(text).font(.peSmall).foregroundStyle(Color.peTextSecondary).fixedSize(horizontal: false, vertical: true)
        }
        .padding(.top, 6)
    }
}
