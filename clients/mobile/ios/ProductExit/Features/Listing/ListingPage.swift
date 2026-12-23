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
    @Environment(\.scenePhase) private var scenePhase
    @Environment(Watchlist.self) private var watchlist
    @State private var page: ListingPageModel
    @State private var coming: ComingPage?
    @State private var profileID: String?
    @State private var isReporting = false
    /// Counted for sections that refresh with the page (the data room).
    @State private var refreshes = 0
    @State private var isAsking = false
    /// Held, so its fee terms are asked once.
    @State private var offers: OffersAPI?
    /// What the last offer action did, kept over the action area once the reload has replaced its buttons.
    @State private var offerNote: OfferNote?
    @AccessibilityFocusState private var isOfferNoteFocused: Bool

    private let api: ListingDetailAPI
    private let settings: NotificationSettings

    init(route: ListingRoute, api: ListingDetailAPI, settings: NotificationSettings) {
        self.api = api
        self.settings = settings
        // Counted once while the app runs, as the website counts once per tab.
        _page = State(initialValue: ListingPageModel(visitKey: route.shortID, visits: .shared) { counted in
            try await api.load(
                route: route, currency: settings.displayCurrency ?? Locale.current.currency?.identifier, counted: counted
            )
        })
    }

    var body: some View {
        content
            .background(Color.pePage.ignoresSafeArea())
            .navigationBarTitleDisplayMode(.inline)
            .toolbar(.visible, for: .navigationBar)
            .task {
                if offers == nil { offers = OffersAPI(client: session.client) }
                await page.loadIfNeeded()
            }
            .onChange(of: session.user?.id) {
                offerNote = nil
                Task { await page.personChanged() }
            }
            .onChange(of: settings.displayCurrency) { Task { await page.reload() } }
            .onChange(of: scenePhase) {
                // It may have changed while the app was away. Not a new visit.
                if scenePhase == .active, page.listing != nil { Task { await refresh() } }
            }
            .onChange(of: page.state) { old, new in
                // The page was replaced by a message: VoiceOver should start again from the top.
                if case .loaded = old, !(new.isLoaded) { AccessibilityNotification.ScreenChanged().post() }
            }
            .onChange(of: page.state, initial: true) {
                // Each load says whether they watch it; the heart keeps that until they tap it.
                if case .loaded(let listing) = page.state { watchlist.heard(listingID: listing.id, watching: listing.viewer?.watching == true) }
            }
            .comingNotice($coming)
            .navigationDestination(item: $profileID) { ProfileRoute(userID: $0) }
            .environment(\.reloadListing, ReloadListing { [page] in await page.reload() })
            .environment(\.listingRefreshes, refreshes)
    }

    /// Pull to refresh and back to the foreground: the page and what refreshes with it.
    private func refresh() async {
        refreshes += 1
        await page.reload()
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
                    title: "Listing not found", message: ListingPageModel.missingText(message),
                    systemImage: "questionmark.folder", actionTitle: "Back to the marketplace"
                ) { dismiss() }
                .frame(maxWidth: 560)
                .padding(20)
                .frame(maxWidth: .infinity)
            }
            .refreshable { await refresh() }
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
                if shown.isLive {
                    // Bidding goes the moment the auction ends.
                    TimelineView(.periodic(from: .now, by: 30)) { context in
                        sections(ListingSections(listing, now: context.date), listing: listing)
                    }
                } else {
                    sections(shown, listing: listing)
                }
            }
            .padding(20)
            .frame(maxWidth: 680)
            .frame(maxWidth: .infinity)
            .environment(\.auctionPanel, AuctionPanelContext(listing: listing) { [page] in await page.reloaded() })
        }
        .refreshable { await refresh() }
        .environment(\.offerContext, offers.map { offers in
            OfferContext(
                listing: listing, api: offers,
                // The page's own re-read: nil when it failed, so a stale page is never taken for an answer.
                recheck: { [page] in await page.reloaded().map { OfferStanding($0.viewer) } },
                reload: page.reload, report: showOfferNote
            )
        })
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
        .sheet(isPresented: $isAsking) {
            AskSellerSheet(listingID: listing.id, listingName: shown.title, sellerName: listing.seller.displayName, settings: settings)
        }
    }

    /// Shows what an offer action did, and moves VoiceOver there: the buttons it was on may have gone with the reload.
    private func showOfferNote(_ note: OfferNote?) {
        offerNote = note
        guard note != nil else { return }
        Task {
            try? await Task.sleep(for: .milliseconds(600))
            isOfferNoteFocused = true
        }
    }

    private func sections(_ shown: ListingSections, listing: ListingDetail) -> some View {
        VStack(alignment: .leading, spacing: 20) {
            ForEach(shown.sections) { section in
                if section.id == "actions", let offerNote {
                    OfferNoteView(note: offerNote).accessibilityFocused($isOfferNoteFocused)
                }
                ListingSectionView(section: section, listing: listing, api: api, coming: $coming, openProfile: { profileID = $0 }) {
                    signInPrompt.require { isAsking = true }
                }
            }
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
    var openProfile: (String) -> Void = { _ in }
    var message: () -> Void = {}

    var body: some View {
        switch section {
        case .header(let header): ListingHeader(header: header, listingID: listing.id)
        case .earlyAccess(let text): Callout(text: text, systemImage: "clock", tone: .amber)
        case .price(let price): PriceCard(price: price)
        case .actions(let area): ListingActions(area: area, coming: $coming, message: message)
        case .dataRoom(let listingID): ListingDataRoomSection(listingID: listingID, listing: listing)
        case .gallery(let gallery): Gallery(gallery: gallery, name: listing.name)
        case .metrics(let grid): MetricsGridView(grid: grid)
        case .channel(let channel): ChannelSection(channel: channel)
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
        case .seller(let seller): SellerCard(seller: seller) { openProfile(seller.id) }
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
    let listingID: String

    var body: some View {
        VStack(alignment: .leading, spacing: 14) {
            HStack(alignment: .top) {
                ProductLogo(name: header.title, logoPath: header.logoPath, size: 64)
                Spacer(minLength: 12)
                if header.canWatch { WatchHeart(listingID: listingID, name: header.title) }
            }
            Text(header.title)
                .displayStyle(36)
                .foregroundStyle(Color.peInk)
                .fixedSize(horizontal: false, vertical: true)
                .accessibilityAddTraits(.isHeader)
            FlowLayout(spacing: 8) {
                Text([header.type, header.category].compactMap(\.self).joined(separator: " · "))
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
                VStack(alignment: .leading, spacing: 2) {
                    if let status = price.auctionStatus(now: context.date) {
                        Text(status)
                            .font(.peSmall)
                            .foregroundStyle(Color.peTextSecondary)
                            .accessibilityLabel(price.auctionStatus(now: context.date, spoken: true) ?? status)
                    }
                    if let ends = price.ends(now: context.date) {
                        Text(ends).font(.peSmall).foregroundStyle(Color.peTextMuted)
                    }
                }
                .padding(.top, 6)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .card(padding: 24)
        .accessibilityElement(children: .combine)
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
