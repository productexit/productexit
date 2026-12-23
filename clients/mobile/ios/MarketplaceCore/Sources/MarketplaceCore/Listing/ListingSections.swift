import Foundation
import ProductExitKit

/// What a listing's page shows, in order. Follows the web's `listing-page.tsx`, in one column: the price and what
/// the visitor can do come right after the header, where the website has them in its side column.
///
/// A section is left out when there is nothing to put in it, which is also how a section the NDA hides goes: the
/// server sends it empty, and nothing here decides what an NDA covers.
public struct ListingSections: Sendable {
    public enum Section: Hashable, Sendable, Identifiable {
        case header(Header)
        case earlyAccess(String)
        case price(Price)
        /// The slot for what the visitor can do. Later screens add their buttons to it.
        case actions(ActionArea)
        /// The files the seller shares with this buyer, for a signed-in visitor who isn't the seller. The room itself
        /// may still turn out to have nothing for them (DataRoom.swift).
        case dataRoom(listingID: String)
        case gallery(Gallery)
        case metrics(MetricsGrid)
        case channel(Channel)
        case saasMetrics([SaaSFigure])
        case traffic(Traffic)
        case disclaimer(String)
        case bidHistory(BidHistory)
        case mrr(MRRChart)
        case about(About)
        case links(Links)
        case inclusions([String])
        case tech(Tech)
        case code(Code)
        case terms(Terms)
        case verification(Verification)
        case seller(SellerCard)

        public var id: String {
            switch self {
            case .header: "header"
            case .earlyAccess: "earlyAccess"
            case .price: "price"
            case .actions: "actions"
            case .dataRoom: "dataRoom"
            case .gallery: "gallery"
            case .metrics: "metrics"
            case .channel: "channel"
            case .saasMetrics: "saasMetrics"
            case .traffic: "traffic"
            case .disclaimer: "disclaimer"
            case .bidHistory: "bidHistory"
            case .mrr: "mrr"
            case .about: "about"
            case .links: "links"
            case .inclusions: "inclusions"
            case .tech: "tech"
            case .code: "code"
            case .terms: "terms"
            case .verification: "verification"
            case .seller: "seller"
            }
        }
    }

    public let sections: [Section]
    /// The name, or "A software business in …" ("A YouTube channel in …") while the NDA hides it.
    public let title: String
    /// The listing's address on the website, to share.
    public let path: String
    /// Anyone but the seller can report it.
    public let canReport: Bool
    /// The server says the auction is taking bids: the page redraws on a clock and the bidding panel reads it again.
    public let isLive: Bool

    private let detail: ListingDetail
    private let format: Format

    /// - Parameter now: for "listed 6 days ago" and whether an auction is still on.
    public init(_ detail: ListingDetail, now: Date = .now, locale: Locale = .current, timeZone: TimeZone = .current) {
        self.detail = detail
        format = Format(currency: detail.currency, locale: locale, timeZone: timeZone)
        title = Self.title(of: detail, format: format)
        path = detail.path
        canReport = detail.viewer?.isSeller != true
        // As the server says, whatever this phone's clock says: see `ActionArea`.
        isLive = detail.status == .published && detail.auction?.open == true
        sections = Self.sections(detail, title: title, now: now, format: format)
    }

    /// The listing's name as the page shows it.
    static func title(of detail: ListingDetail, format: Format) -> String {
        guard let nda = detail.nda, !nda.unlocked, nda.hidden.contains(.identity) else { return detail.name }
        if detail.type == .socialChannel { return "A YouTube channel in \(format.category(detail.category).lowercased())" }
        return "A software business in \(format.category(detail.category).lowercased())"
    }

    private static func sections(_ d: ListingDetail, title: String, now: Date, format: Format) -> [Section] {
        var list: [Section] = [.header(Header(d, title: title, now: now, format: format))]
        if let until = d.earlyAccessUntil {
            list.append(.earlyAccess(
                "Early access. This listing opens to everyone on \(format.dateTime(until)). "
                    + "Until then it's shown to Pro buyers and people the seller shares it with."
            ))
        }
        let area = ActionArea(d, now: now, format: format)
        // While bidding, the panel's "Time left" is the only countdown.
        list.append(.price(Price(d, format: format, showsClock: !area.isBidding)))
        list.append(.actions(area))
        if let viewer = d.viewer, !viewer.isSeller { list.append(.dataRoom(listingID: d.id)) }
        if let gallery = Gallery(d) { list.append(.gallery(gallery)) }
        list.append(.metrics(MetricsGrid(d, now: now, format: format)))
        // A channel has no subscriptions, tech or code, and its revenue is never MRR.
        let isChannel = d.type == .socialChannel
        if isChannel, let channel = d.channel { list.append(.channel(Channel(channel, format: format))) }
        let saas = isChannel ? [] : d.saasMetrics.compactMap { SaaSFigure($0, format: format) }
        if !saas.isEmpty { list.append(.saasMetrics(saas)) }
        if let traffic = d.traffic.flatMap({ Traffic($0, now: now, format: format) }) { list.append(.traffic(traffic)) }
        list.append(.disclaimer(
            isChannel ? "Figures are provided by the seller. Do your own due diligence."
                : "Figures are provided by the seller. Badges mark what Product Exit has verified. Do your own due diligence."
        ))
        if let auction = d.auction { list.append(.bidHistory(BidHistory(auction, now: now, format: format))) }
        if !isChannel, let chart = MRRChart(d, now: now, format: format) { list.append(.mrr(chart)) }
        if !d.description.isEmpty || !d.saleReason.isEmpty { list.append(.about(About(d))) }
        if let links = Links(d) { list.append(.links(links)) }
        if !d.inclusions.isEmpty { list.append(.inclusions(d.inclusions)) }
        if !isChannel, let tech = Tech(d, format: format) { list.append(.tech(tech)) }
        if !isChannel, let code = d.tech.code { list.append(.code(Code(code, format: format))) }
        list.append(.terms(Terms(d)))
        list.append(.verification(Verification(d)))
        list.append(.seller(SellerCard(d, format: format)))
        return list
    }

    // MARK: Header

    public struct Header: Hashable, Sendable {
        public let title: String
        public let category: String
        /// "Mobile app". Nil for a web app and for a type this app doesn't know.
        public let type: String?
        public let stage: ListingStage
        public let stageLabel: String?
        public let badges: [Badge]
        public let tagline: String
        /// "Subscription billing · listed 6 days ago.", or "Listed 6 days ago." for a channel.
        public let subtitle: String
        public let logoPath: String
        /// The heart, for anyone but the seller.
        public let canWatch: Bool

        init(_ d: ListingDetail, title: String, now: Date, format: Format) {
            self.title = title
            category = format.category(d.category)
            type = d.type.listingLabel
            let isChannel = d.type == .socialChannel
            stage = d.stage
            stageLabel = d.stage.label
            var badges: [Badge] = []
            if d.auction != nil { badges.append(.auction) }
            switch d.plan {
            case .plus: badges.append(.plan("Plus"))
            case .premium: badges.append(.plan("Premium"))
            case .basic, .unknown: break
            }
            if d.nda != nil { badges.append(.nda) }
            if d.earlyAccessUntil != nil { badges.append(.earlyAccess) }
            if !isChannel, d.passed(.revenue) { badges.append(.verifiedRevenue) }
            if !isChannel, d.passed(.codeScan) { badges.append(.codeScanned) }
            if !isChannel, d.domainUnverified { badges.append(.unverifiedDomain) }
            self.badges = badges
            tagline = d.tagline
            let billing = isChannel ? nil : d.billingModel.label
            let listed = "listed \(Format.timeAgo(d.publishedAt, now: now))"
            subtitle = (billing.map { "\($0) billing · \(listed)" } ?? listed.prefix(1).uppercased() + listed.dropFirst()) + "."
            logoPath = d.logoUrl
            canWatch = d.viewer?.isSeller != true
        }
    }

    public enum Badge: Hashable, Sendable {
        case auction, plan(String), nda, earlyAccess, verifiedRevenue, codeScanned, unverifiedDomain

        public var label: String {
            switch self {
            case .auction: "Auction"
            case .plan(let name): name
            case .nda: "NDA"
            case .earlyAccess: "Early access"
            case .verifiedRevenue: "Verified revenue"
            case .codeScanned: "Code scan passed"
            case .unverifiedDomain: "Unverified domain"
            }
        }
    }

    // MARK: Price

    public struct Price: Hashable, Sendable {
        /// "Asking price", "Current bid" or "Starting bid".
        public let label: String
        /// In the listing's own currency.
        public let amount: String
        /// "≈ €59,000", only when the visitor's currency is another.
        public let approximate: String?
        /// "≈ 2.5× annualized revenue".
        public let multiple: String?
        let auction: AuctionDetail?
        let locale: Locale
        let format: Format
        /// Time left and the end date. Off while the bidding panel shows them.
        let showsClock: Bool

        init(_ d: ListingDetail, format: Format, showsClock: Bool = true) {
            self.showsClock = showsClock
            let cents: Int64
            if let auction = d.auction {
                label = auction.currentBidCents == nil ? "Starting bid" : "Current bid"
                cents = auction.currentBidCents ?? auction.startingBidCents
            } else {
                label = "Asking price"
                cents = d.askingPriceCents
            }
            amount = format.money(cents)
            if let shown = d.displayPriceCents, let currency = d.displayCurrency, !currency.isEmpty, currency != d.currency {
                approximate = Money(cents: shown, currency: currency).formattedApproximate(locale: format.locale)
            } else {
                approximate = nil
            }
            if d.type != .socialChannel, let mrr = d.metrics.mrrCents, mrr > 0 {
                let times = Double(cents) / Double(mrr * 12)
                multiple = "≈ \(times.formatted(.number.precision(.fractionLength(1)).locale(format.locale)))× annualized revenue"
            } else {
                multiple = nil
            }
            auction = d.auction
            locale = format.locale
            self.format = format
        }

        /// "Ends December 23, 2026 at 9:24 AM", beside the countdown while the auction runs.
        public func ends(now: Date) -> String? {
            guard showsClock, let auction, auction.open, let end = auction.endsAt, end > now else { return nil }
            return "Ends \(format.dateTime(end))"
        }

        /// "3 bids · 2d 4h left · Reserve not met". Nil when it isn't an auction.
        /// - Parameter spoken: full words, for VoiceOver.
        public func auctionStatus(now: Date, spoken: Bool = false) -> String? {
            guard let auction else { return nil }
            var parts = [auction.bidCount == 1 ? "1 bid" : "\(auction.bidCount.formatted(.number.locale(locale))) bids"]
            if showsClock, let endsAt = auction.endsAt { parts.append(AuctionCountdown.timeLeft(until: endsAt, now: now, spoken: spoken)) }
            parts.append(auction.reserveMet ? "Reserve met" : "Reserve not met")
            return parts.joined(separator: spoken ? ", " : " · ")
        }
    }

    // MARK: Gallery

    public struct Gallery: Hashable, Sendable {
        public let video: Video?
        /// Paths on the API host.
        public let images: [ListingDetail.Image]

        public struct Video: Hashable, Sendable {
            /// "Watch on YouTube".
            public let title: String
            /// The provider's own page, which opens in Safari.
            public let url: URL
        }

        init?(_ d: ListingDetail) {
            video = d.video.flatMap(Self.video)
            images = d.images
            if video == nil, images.isEmpty { return nil }
        }

        /// Only the three providers the server accepts, on their own sites.
        static func video(_ video: ListingDetail.Video) -> Video? {
            let (name, hosts): (String, [String]) = switch video.provider {
            case .youtube: ("YouTube", ["youtube.com", "youtu.be", "youtube-nocookie.com"])
            case .vimeo: ("Vimeo", ["vimeo.com"])
            case .loom: ("Loom", ["loom.com"])
            case .unknown: ("", [])
            }
            guard let url = URL(string: video.url), WebPage.isAllowed(url, hosts: hosts) else { return nil }
            return Video(title: "Watch on \(name)", url: url)
        }
    }
}

// MARK: Plumbing

extension ListingDetail {
    func passed(_ kind: Verification.Kind) -> Bool {
        verifications.contains { $0.kind == kind && $0.status == .passed }
    }
}

/// How the page writes numbers, money and dates.
struct Format: Hashable, Sendable {
    let currency: String
    let locale: Locale
    let timeZone: TimeZone

    func money(_ cents: Int64) -> String { Money(cents: cents, currency: currency).formatted(trimZeroFraction: true, locale: locale) }
    func count(_ value: some BinaryInteger) -> String { Int64(value).formatted(.number.locale(locale)) }
    /// Basis points as a percentage, to one decimal at most, as the web's `percentFromBps`.
    func percent(_ bps: Int) -> String {
        (Double(bps) / 10_000).formatted(.percent.precision(.fractionLength(0...1)).locale(locale))
    }

    /// "food_and_beverage" is "Food & beverage", as on the cards.
    func category(_ raw: String) -> String { CategoryName.label(raw) }

    func longDate(_ date: Date) -> String {
        date.formatted(Date.FormatStyle(date: .long, time: .omitted, locale: locale, timeZone: timeZone))
    }

    func dateTime(_ date: Date) -> String {
        date.formatted(Date.FormatStyle(date: .long, time: .shortened, locale: locale, timeZone: timeZone))
    }

    /// Months are whole months in UTC on the server: "January 2026".
    func month(_ date: Date) -> String {
        date.formatted(Date.FormatStyle(locale: locale, timeZone: .gmt).month(.wide).year())
    }

    /// "Jan".
    func monthShort(_ date: Date) -> String {
        date.formatted(Date.FormatStyle(locale: locale, timeZone: .gmt).month(.abbreviated))
    }

    /// `2026-01-01`, as UTC midnight.
    static func monthDate(_ period: String) -> Date? {
        try? Date("\(period)T00:00:00Z", strategy: Date.ISO8601FormatStyle())
    }

    /// The web's `timeAgo`: "just now", "5 min ago", "3 h ago", "6 days ago".
    static func timeAgo(_ date: Date, now: Date) -> String {
        let minutes = max(0, Int((now.timeIntervalSince(date) / 60).rounded()))
        if minutes < 1 { return "just now" }
        if minutes < 60 { return "\(minutes) min ago" }
        let hours = Int((Double(minutes) / 60).rounded())
        if hours < 24 { return "\(hours) h ago" }
        let days = Int((Double(hours) / 24).rounded())
        return "\(days) \(days == 1 ? "day" : "days") ago"
    }

    static func sourceName(_ source: RevenueSource) -> String? {
        switch source {
        case .stripe: "Stripe"
        case .paddle: "Paddle"
        case .lemonSqueezy: "Lemon Squeezy"
        case .dodoPayments: "Dodo Payments"
        case .selfReported, .unset, .unknown: nil
        }
    }
}
