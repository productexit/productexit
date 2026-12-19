import MarketplaceCore
import ProductExitKit
import SwiftUI

/// Laid out like the web's listing page, but with only what the card has.
/// The real one loads `GET /api/v1/listings/{id}`.
struct ListingDetailView: View {
    let listing: Listing

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 24) {
                VStack(alignment: .leading, spacing: 16) {
                    ProductLogo(listing: listing, size: 64)
                    Text(listing.name)
                        .displayStyle(40)
                        .foregroundStyle(Color.peInk)
                        .accessibilityAddTraits(.isHeader)
                    ListingBadges(listing: listing)
                    Text(listing.tagline)
                        .font(.pe(18))
                        .lineSpacing(4)
                        .foregroundStyle(Color.peTextSecondary)
                }
                StatGrid(metrics: ListingPresentation(listing).metrics)
                ListingPrice(listing: listing, size: 34).card(padding: 24)
                if !listing.techStack.isEmpty {
                    VStack(alignment: .leading, spacing: 12) {
                        Text("Built with").headingStyle().foregroundStyle(Color.peInk).accessibilityAddTraits(.isHeader)
                        TechTags(names: listing.techStack)
                    }
                }
                if listing.ndaRequired {
                    Label("The seller shows some details only after you sign an NDA.", systemImage: "lock")
                        .font(.peSmall)
                        .foregroundStyle(Color.peTextSecondary)
                }
                MessageCard(
                    title: "More on the website",
                    message: "The full listing, with charts, offers and messages, isn't in the app yet.",
                    systemImage: "safari"
                )
            }
            .padding(20)
            .frame(maxWidth: 680)
            .frame(maxWidth: .infinity)
        }
        .background(Color.pePage.ignoresSafeArea())
        .navigationTitle(listing.name)
        .navigationBarTitleDisplayMode(.inline)
        .toolbar(.visible, for: .navigationBar)
    }
}

/// Figures in a bordered grid, divided by hairlines.
private struct StatGrid: View {
    let metrics: [ListingPresentation.Metric]

    var body: some View {
        VStack(spacing: 0) {
            ForEach(Array(metrics.enumerated()), id: \.element.id) { index, metric in
                if index > 0 { Hairline() }
                ViewThatFits(in: .horizontal) {
                    HStack(alignment: .firstTextBaseline) {
                        label(metric)
                        Spacer(minLength: 16)
                        value(metric)
                    }
                    VStack(alignment: .leading, spacing: 6) { label(metric); value(metric) }
                        .frame(maxWidth: .infinity, alignment: .leading)
                }
                .padding(.horizontal, 20)
                .padding(.vertical, 16)
                .accessibilityElement(children: .combine)
            }
        }
        .card(padding: 0)
    }

    private func label(_ metric: ListingPresentation.Metric) -> some View {
        Text(metric.label).font(.peSmall).foregroundStyle(Color.peTextMuted)
    }

    private func value(_ metric: ListingPresentation.Metric) -> some View {
        Text(metric.value ?? "—")
            .font(.peMono(24, relativeTo: .title2))
            .foregroundStyle(Color.peInk)
            .accessibilityLabel(metric.value ?? "Not shown")
    }
}
