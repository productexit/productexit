import MarketplaceCore
import ProductExitKit
import SwiftUI

/// A listing's own page, laid out like the website's in one column. Works signed out; who is signed in changes
/// what it says they can do, so it is read again when they change.
struct ListingPage: View {
    @Environment(SessionModel.self) private var session
    @Environment(SignInPrompt.self) private var signInPrompt
    @Environment(\.apiBaseURL) private var site
    @Environment(\.dismiss) private var dismiss
    @State private var page: ListingPageModel
    @State private var coming: ComingPage?
    @State private var isReporting = false

    private let api: ListingDetailAPI
    private let settings: NotificationSettings

    init(route: ListingRoute, api: ListingDetailAPI, settings: NotificationSettings) {
        self.api = api
        self.settings = settings
        _page = State(initialValue: ListingPageModel { counted in
            try await api.load(
                idOrPath: route.ref, currency: settings.displayCurrency ?? Locale.current.currency?.identifier, counted: counted
            )
        })
    }

    var body: some View {
        content
            .background(Color.pePage.ignoresSafeArea())
            .navigationBarTitleDisplayMode(.inline)
            .toolbar(.visible, for: .navigationBar)
            .task { await page.loadIfNeeded() }
            .onChange(of: session.user?.id) { Task { await page.personChanged() } }
            .onChange(of: settings.displayCurrency) { Task { await page.reload() } }
            .onChange(of: page.state) { old, new in
                // The page was replaced by a message: VoiceOver should start again from the top.
                if case .loaded = old, !(new.isLoaded) { AccessibilityNotification.ScreenChanged().post() }
            }
            .comingNotice($coming)
    }

    @ViewBuilder
    private var content: some View {
        switch page.state {
        case .loading:
            ProgressView("Loading")
                .frame(maxWidth: .infinity, maxHeight: .infinity)
        case .failed(let message):
            MessageView(title: "Couldn't load this listing", message: message, systemImage: "exclamationmark.triangle", retry: page.reload)
        case .missing(let message):
            ScrollView {
                MessageCard(
                    title: "Listing not found", message: "\(message) \(ListingPageModel.missingExplanation)",
                    systemImage: "questionmark.folder", actionTitle: "Back to the marketplace"
                ) { dismiss() }
                .frame(maxWidth: 560)
                .padding(20)
                .frame(maxWidth: .infinity)
            }
            .refreshable { await page.reload() }
        case .loaded(let listing):
            loaded(listing)
        }
    }

    private func loaded(_ listing: ListingDetail) -> some View {
        let shown = ListingSections(listing)
        return ScrollView {
            VStack(alignment: .leading, spacing: 20) {
                if let error = page.reloadError {
                    Label("Couldn't refresh. \(error)", systemImage: "exclamationmark.triangle")
                        .font(.peSmall)
                        .foregroundStyle(Color.peDanger)
                }
                ForEach(shown.sections) { section in
                    ListingSectionView(section: section, listing: listing, api: api, coming: $coming)
                }
            }
            .padding(20)
            .frame(maxWidth: 680)
            .frame(maxWidth: .infinity)
        }
        .refreshable { await page.reload() }
        .navigationTitle(shown.title)
        .toolbar {
            ToolbarItem(placement: .primaryAction) {
                Menu {
                    if let url = URL(string: shown.path, relativeTo: site)?.absoluteURL {
                        ShareLink(item: url, subject: Text(shown.title)) { Label("Share", systemImage: "square.and.arrow.up") }
                    }
                    if shown.canReport {
                        Button { signInPrompt.require { isReporting = true } } label: {
                            Label("Report this listing", systemImage: "flag")
                        }
                    }
                } label: {
                    Label("More", systemImage: "ellipsis.circle")
                }
            }
        }
        .sheet(isPresented: $isReporting) {
            ReportListingSheet(form: ListingReportForm(api: api, listingID: listing.id))
        }
    }
}

private extension ListingPageModel.State {
    var isLoaded: Bool { if case .loaded = self { true } else { false } }
}

/// One section of the page.
private struct ListingSectionView: View {
    let section: ListingSections.Section
    let listing: ListingDetail
    let api: ListingDetailAPI
    @Binding var coming: ComingPage?

    var body: some View {
        switch section {
        case .header(let header): ListingHeader(header: header)
        case .earlyAccess(let text): Callout(text: text, systemImage: "clock", tone: .amber)
        case .price(let price): PriceCard(price: price)
        case .actions(let area): ListingActions(area: area, coming: $coming)
        case .gallery(let gallery): Gallery(gallery: gallery, name: listing.name)
        case .metrics(let grid): MetricsGridView(grid: grid)
        case .saasMetrics(let figures): SaaSMetricsView(figures: figures)
        case .traffic(let traffic): TrafficView(traffic: traffic)
        case .disclaimer(let text): Text(text).font(.peSmall).foregroundStyle(Color.peTextMuted).fixedSize(horizontal: false, vertical: true)
        case .bidHistory(let history): BidHistoryView(history: history)
        case .mrr(let chart): MRRChartView(chart: chart, export: { MetricsExport(api: api, listing: listing) })
        case .about(let about): AboutSection(about: about)
        case .links(let links): LinksSection(links: links)
        case .inclusions(let items): InclusionsSection(items: items)
        case .tech(let tech): TechSection(tech: tech)
        case .code(let code): CodeSection(code: code)
        case .terms(let terms): TermsCard(terms: terms)
        case .verification(let verification): VerificationCard(verification: verification)
        case .seller(let seller): SellerCard(seller: seller) { coming = .profile(seller.id) }
        }
    }
}

/// A card's heading.
struct SectionTitle: View {
    private let text: String

    init(_ text: String) { self.text = text }

    var body: some View {
        Text(text).headingStyle(22).foregroundStyle(Color.peInk).accessibilityAddTraits(.isHeader)
    }
}

/// Side by side, or one above the other at the largest text sizes.
struct AdaptiveRow<Content: View>: View {
    var spacing: CGFloat = 12
    @ViewBuilder let content: Content
    @Environment(\.dynamicTypeSize) private var typeSize

    var body: some View {
        let layout = typeSize.isAccessibilitySize
            ? AnyLayout(VStackLayout(alignment: .leading, spacing: 4)) : AnyLayout(HStackLayout(alignment: .firstTextBaseline, spacing: spacing))
        layout { content }
    }
}

/// A line saying where figures come from: brand while the source is connected, plain once it stopped.
struct SourceLine: View {
    let text: String
    let isCurrent: Bool

    var body: some View {
        Label {
            Text(text).fixedSize(horizontal: false, vertical: true)
        } icon: {
            Image(systemName: isCurrent ? "checkmark.shield" : "clock.arrow.circlepath").accessibilityHidden(true)
        }
        .font(.pe(14, .medium, relativeTo: .subheadline))
        .foregroundStyle(isCurrent ? Color.brand : Color.peTextSecondary)
    }
}

// MARK: Header and price

private struct ListingHeader: View {
    let header: ListingSections.Header

    var body: some View {
        VStack(alignment: .leading, spacing: 14) {
            ProductLogo(name: header.title, logoPath: header.logoPath, size: 64)
            Text(header.title)
                .displayStyle(36)
                .foregroundStyle(Color.peInk)
                .fixedSize(horizontal: false, vertical: true)
                .accessibilityAddTraits(.isHeader)
            FlowLayout(spacing: 8) {
                Text(header.category)
                    .font(.peMono(12, relativeTo: .caption))
                    .foregroundStyle(Color.peTextMuted)
                    .padding(.vertical, 3)
                if let stage = header.stageLabel { Badge(stage, tone: header.stage == .postRevenue ? .brand : .orange) }
                ForEach(header.badges, id: \.self) { Badge($0.label, tone: $0.tone, systemImage: $0.systemImage) }
            }
            Text(header.tagline)
                .font(.pe(18))
                .lineSpacing(4)
                .foregroundStyle(Color.peTextSecondary)
                .fixedSize(horizontal: false, vertical: true)
            Text(header.subtitle).font(.peSmall).foregroundStyle(Color.peTextMuted)
            // The watch heart comes with the watchlist, for `header.canWatch`.
        }
    }
}

private extension ListingSections.Badge {
    var tone: Badge.Tone {
        switch self {
        case .auction: .ink
        case .plan: .brand
        case .nda: .orange
        case .earlyAccess: .amber
        case .verifiedRevenue, .codeScanned: .green
        case .unverifiedDomain: .neutral
        }
    }

    var systemImage: String? {
        switch self {
        case .auction, .plan, .earlyAccess, .unverifiedDomain: nil
        case .nda: "lock"
        case .verifiedRevenue: "checkmark.seal"
        case .codeScanned: "checkmark.shield"
        }
    }
}

private struct PriceCard: View {
    let price: ListingSections.Price

    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            Text(price.label).font(.peSmall).foregroundStyle(Color.peTextMuted)
            Text(price.amount).displayStyle(40).foregroundStyle(Color.peInk).minimumScaleFactor(0.6)
            if let approximate = price.approximate {
                Text(approximate)
                    .font(.peMono(14, relativeTo: .subheadline))
                    .foregroundStyle(Color.peTextSecondary)
                    .accessibilityLabel(approximate.replacing("≈", with: "About"))
            }
            if let multiple = price.multiple {
                Text(multiple)
                    .font(.peMono(14, relativeTo: .subheadline))
                    .foregroundStyle(Color.peTextSecondary)
                    .accessibilityLabel(multiple.replacing("≈", with: "About").replacing("×", with: " times"))
            }
            TimelineView(.periodic(from: .now, by: 30)) { context in
                if let status = price.auctionStatus(now: context.date) {
                    Text(status)
                        .font(.peSmall)
                        .foregroundStyle(Color.peTextSecondary)
                        .padding(.top, 6)
                        .accessibilityLabel(price.auctionStatus(now: context.date, spoken: true) ?? status)
                }
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .card(padding: 24)
        .accessibilityElement(children: .combine)
    }
}

// MARK: What the visitor can do

/// The slot for making an offer, bidding, signing the NDA, asking the seller and watching. What it holds comes from the
/// server (`ListingSections.ActionArea`); the screens that act add their buttons here.
private struct ListingActions: View {
    let area: ListingSections.ActionArea
    @Binding var coming: ComingPage?

    var body: some View {
        VStack(alignment: .leading, spacing: 16) {
            if let nda = area.nda { NDACard(nda: nda) }
            if !area.requirements.isEmpty {
                Callout(text: "The seller asks buyers for: \(area.requirements.joined(separator: ", ")).", systemImage: "person.badge.shield.checkmark", tone: .neutral)
            }
            offer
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

private struct NDACard: View {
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
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .card()
    }
}

/// A sentence on a tinted background.
struct Callout: View {
    let text: String
    let systemImage: String
    let tone: Badge.Tone

    var body: some View {
        Label {
            Text(text).fixedSize(horizontal: false, vertical: true)
        } icon: {
            Image(systemName: systemImage).accessibilityHidden(true)
        }
        .font(.peBody)
        .foregroundStyle(Color.peInk)
        .padding(16)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(tint, in: .rect(cornerRadius: 14))
    }

    private var tint: Color {
        switch tone {
        case .amber: Color.yellow.opacity(0.16)
        case .orange: Color.orange.opacity(0.12)
        case .brand: .brandTint
        case .green: Color.green.opacity(0.12)
        case .ink, .neutral: .peInset
        }
    }
}

// MARK: Bids, terms and checks

private struct BidHistoryView: View {
    let history: ListingSections.BidHistory

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            SectionTitle("Bid history")
            if history.bids.isEmpty {
                Text(history.empty).foregroundStyle(Color.peTextSecondary)
            }
            ForEach(Array(history.bids.enumerated()), id: \.offset) { index, bid in
                if index > 0 { Hairline() }
                AdaptiveRow {
                    VStack(alignment: .leading, spacing: 2) {
                        Text(bid.bidder).font(.pe(16, bid.bidder == "You" ? .semibold : .regular)).foregroundStyle(Color.peInk)
                        Text(bid.when).font(.peSmall).foregroundStyle(Color.peTextMuted)
                    }
                    Spacer(minLength: 12)
                    Text(bid.amount).font(.peMono(16)).foregroundStyle(Color.peInk)
                }
                .accessibilityElement(children: .combine)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .card()
    }
}

private struct TermsCard: View {
    let terms: ListingSections.Terms

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            SectionTitle("Escrow and handover")
            Text(terms.escrow).foregroundStyle(Color.peInk).fixedSize(horizontal: false, vertical: true)
            if let handover = terms.handover {
                Text(handover).font(.peSmall).foregroundStyle(Color.peTextSecondary).fixedSize(horizontal: false, vertical: true)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .card()
    }
}

private struct VerificationCard: View {
    let verification: ListingSections.Verification

    var body: some View {
        VStack(alignment: .leading, spacing: 14) {
            SectionTitle("Verification")
            if verification.checks.isEmpty {
                Text(verification.empty).foregroundStyle(Color.peTextSecondary).fixedSize(horizontal: false, vertical: true)
            }
            ForEach(verification.checks) { check in
                Label {
                    VStack(alignment: .leading, spacing: 2) {
                        Text(check.title).font(.pe(16, .semibold)).foregroundStyle(Color.peInk)
                        if !check.detail.isEmpty { Text(check.detail).font(.peSmall).foregroundStyle(Color.peTextMuted) }
                    }
                } icon: {
                    Image(systemName: "checkmark.circle.fill").foregroundStyle(Color.peSuccess).accessibilityHidden(true)
                }
                .accessibilityElement(children: .combine)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .card()
    }
}
