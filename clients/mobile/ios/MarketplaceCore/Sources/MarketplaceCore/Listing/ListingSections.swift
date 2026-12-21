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
        case gallery(Gallery)
        case metrics(MetricsGrid)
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
            case .gallery: "gallery"
            case .metrics: "metrics"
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
    /// The name, or "A software business in …" while the NDA hides it.
    public let title: String
    /// The listing's address on the website, to share.
    public let path: String
    /// Anyone but the seller can report it.
    public let canReport: Bool

    private let detail: ListingDetail
    private let format: Format

    /// - Parameter now: for "listed 6 days ago" and whether an auction is still on.
    public init(_ detail: ListingDetail, now: Date = .now, locale: Locale = .current, timeZone: TimeZone = .current) {
        self.detail = detail
        format = Format(currency: detail.currency, locale: locale, timeZone: timeZone)
        title = Self.title(of: detail, format: format)
        path = detail.path
        canReport = detail.viewer?.isSeller != true
        sections = Self.sections(detail, title: title, now: now, format: format)
    }

    /// The listing's name as the page shows it.
    static func title(of detail: ListingDetail, format: Format) -> String {
        guard let nda = detail.nda, !nda.unlocked, nda.hidden.contains(.identity) else { return detail.name }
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
        list.append(.price(Price(d, format: format)))
        list.append(.actions(ActionArea(d, now: now, format: format)))
        if let gallery = Gallery(d) { list.append(.gallery(gallery)) }
        list.append(.metrics(MetricsGrid(d, now: now, format: format)))
        let saas = d.saasMetrics.compactMap { SaaSFigure($0, format: format) }
        if !saas.isEmpty { list.append(.saasMetrics(saas)) }
        if let traffic = d.traffic.flatMap({ Traffic($0, now: now, format: format) }) { list.append(.traffic(traffic)) }
        list.append(.disclaimer("Figures are provided by the seller. Badges mark what Product Exit has verified. Do your own due diligence."))
        if let auction = d.auction { list.append(.bidHistory(BidHistory(auction, now: now, format: format))) }
        if let chart = MRRChart(d, now: now, format: format) { list.append(.mrr(chart)) }
        if !d.description.isEmpty || !d.saleReason.isEmpty { list.append(.about(About(d))) }
        if let links = Links(d) { list.append(.links(links)) }
        if !d.inclusions.isEmpty { list.append(.inclusions(d.inclusions)) }
        if let tech = Tech(d, format: format) { list.append(.tech(tech)) }
        if let code = d.tech.code { list.append(.code(Code(code, format: format))) }
        list.append(.terms(Terms(d)))
        list.append(.verification(Verification(d)))
        list.append(.seller(SellerCard(d, format: format)))
        return list
    }

    // MARK: Header

    public struct Header: Hashable, Sendable {
        public let title: String
        public let category: String
        public let stage: ListingStage
        public let stageLabel: String?
        public let badges: [Badge]
        public let tagline: String
        /// "Subscription billing · listed 6 days ago."
        public let subtitle: String
        public let logoPath: String
        /// The heart, for anyone but the seller. Watching comes with the watchlist.
        public let canWatch: Bool

        init(_ d: ListingDetail, title: String, now: Date, format: Format) {
            self.title = title
            category = format.category(d.category)
            stage = d.stage
            stageLabel = switch d.stage {
            case .preRevenue: "Pre-revenue"
            case .postRevenue: "Post-revenue"
            case .unknown: nil
            }
            var badges: [Badge] = []
            if d.auction != nil { badges.append(.auction) }
            switch d.plan {
            case .plus: badges.append(.plan("Plus"))
            case .premium: badges.append(.plan("Premium"))
            case .basic, .unknown: break
            }
            if d.nda != nil { badges.append(.nda) }
            if d.earlyAccessUntil != nil { badges.append(.earlyAccess) }
            if d.passed(.revenue) { badges.append(.verifiedRevenue) }
            if d.passed(.codeScan) { badges.append(.codeScanned) }
            if d.domainUnverified { badges.append(.unverifiedDomain) }
            self.badges = badges
            tagline = d.tagline
            let billing: String? = switch d.billingModel {
            case .subscription: "Subscription"
            case .usageBased: "Usage-based"
            case .seatBased: "Seat-based"
            case .unknown: nil
            }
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

        init(_ d: ListingDetail, format: Format) {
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
            if let mrr = d.metrics.mrrCents, mrr > 0 {
                let times = Double(cents) / Double(mrr * 12)
                multiple = "≈ \(times.formatted(.number.precision(.fractionLength(1)).locale(format.locale)))× annualized revenue"
            } else {
                multiple = nil
            }
            auction = d.auction
            locale = format.locale
        }

        /// "3 bids · 2d 4h left · Reserve not met". Nil when it isn't an auction.
        /// - Parameter spoken: full words, for VoiceOver.
        public func auctionStatus(now: Date, spoken: Bool = false) -> String? {
            guard let auction else { return nil }
            var parts = [auction.bidCount == 1 ? "1 bid" : "\(auction.bidCount.formatted(.number.locale(locale))) bids"]
            if let endsAt = auction.endsAt { parts.append(AuctionClock.timeLeft(until: endsAt, now: now, spoken: spoken)) }
            parts.append(auction.reserveMet ? "Reserve met" : "Reserve not met")
            return parts.joined(separator: spoken ? ", " : " · ")
        }
    }

    // MARK: What the visitor can do

    /// Decided by the server's state alone: the listing's status, the visitor, the NDA and the auction.
    public struct ActionArea: Hashable, Sendable {
        public let nda: NDANotice?
        public let offer: Offer
        /// What a buyer must have before offering or bidding. Empty for the seller.
        public let requirements: [String]
        /// Asking the seller a question. Not for the seller.
        public let canMessage: Bool

        public enum Offer: Hashable, Sendable {
            /// Their deal on this listing is open.
            case yourDeal(dealID: String)
            /// The seller's own listing.
            case yourListing(productID: String?)
            /// Someone else's deal is in progress.
            case underOffer(String)
            /// The auction or listing is over, and it isn't theirs.
            case closed(String)
            /// Bids are open. `standing` says how theirs is doing.
            case bidding(minimum: String, standing: String?)
            /// Their offer, waiting for an answer.
            case pendingOffer(PendingOffer)
            /// Offers are open.
            case offers
        }

        public struct PendingOffer: Hashable, Sendable {
            public let id: String
            public let text: String
            public let awaiting: OfferSide
        }

        init(_ d: ListingDetail, now: Date, format: Format) {
            nda = d.nda.map { NDANotice($0, viewer: d.viewer, sellerName: d.seller.displayName) }
            let isSeller = d.viewer?.isSeller == true
            canMessage = !isSeller
            var requirements: [String] = []
            if !isSeller, d.buyerRequirements.requireIdentity { requirements.append("A verified identity") }
            if !isSeller, d.buyerRequirements.requireProofOfFunds { requirements.append("Proof of funds") }
            self.requirements = requirements
            offer = Self.offer(d, now: now, format: format)
        }

        private static func offer(_ d: ListingDetail, now: Date, format: Format) -> Offer {
            if let deal = d.viewer?.dealId { return .yourDeal(dealID: deal) }
            if d.viewer?.isSeller == true { return .yourListing(productID: d.viewer?.productId) }
            if let auction = d.auction {
                let open = auction.open && d.status == .published && (auction.endsAt.map { $0 > now } ?? true)
                guard open else {
                    if d.status == .underOffer { return .underOffer("Auction won. A deal is in progress.") }
                    return .closed(auction.viewerStatus == .leading ? "This auction has ended. Your bid was the highest." : "This auction has ended.")
                }
                let standing: String? = switch auction.viewerStatus {
                case .leading: "You're the highest bidder."
                case .outbid: "You've been outbid."
                case .notBidding, .unknown: nil
                }
                return .bidding(minimum: "Minimum bid \(format.money(auction.minNextBidCents))", standing: standing)
            }
            switch d.status {
            case .underOffer:
                return .underOffer(d.underLoi ? "Under LOI. The seller is in exclusive talks." : "Under offer. A deal is in progress.")
            case .ended, .unknown:
                return .closed("This listing isn't taking offers.")
            case .published:
                break
            }
            if let offer = d.viewer?.pendingOffer {
                let amount = format.money(offer.amountCents)
                let text = switch offer.awaiting {
                case .seller: "Your offer of \(amount) is with the seller."
                case .buyer: "The seller replied with \(amount). It's your turn to answer."
                case .unknown: "You have an open offer of \(amount)."
                }
                return .pendingOffer(PendingOffer(id: offer.id, text: text, awaiting: offer.awaiting))
            }
            return .offers
        }
    }

    /// What the NDA keeps from this visitor, in words.
    public struct NDANotice: Hashable, Sendable {
        public let title: String
        public let message: String
        /// What stays hidden, as the website lists them.
        public let hidden: [String]
        public let status: ListingDetail.NDA.Status
        /// They see everything already.
        public let unlocked: Bool
        public let isSeller: Bool

        init(_ nda: ListingDetail.NDA, viewer: ListingDetail.Viewer?, sellerName: String) {
            hidden = nda.hidden.compactMap(Self.label)
            status = nda.status
            unlocked = nda.unlocked
            isSeller = viewer?.isSeller == true
            if isSeller {
                title = "NDA required"
                message = "You see everything. Other visitors don't see these until you approve their signed NDA:"
            } else if nda.unlocked {
                title = "Confidential details"
                message = "You're seeing confidential details covered by the NDA you signed. Keep them to yourself."
            } else {
                title = "Some details are confidential"
                let whose = nda.kind == .custom ? "their" : "an"
                var text = "The seller shares these after you sign \(whose) NDA and they approve your request:"
                switch nda.status {
                case .pending: text += "\n\nYou signed the NDA and we emailed you a copy. \(sellerName) is reviewing your request."
                case .declined: text += "\n\nThe seller decided not to share these details with you."
                case .unsigned, .approved, .unknown: break
                }
                message = text
            }
        }

        static func label(_ section: NDASection) -> String? {
            switch section {
            case .identity: "Product name, logo and links"
            case .description: "Description and reason for selling"
            case .financials: "Revenue and costs"
            case .traction: "Traction numbers"
            case .media: "Photos and video"
            case .tech: "Tech stack and infrastructure"
            case .unknown: nil
            }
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

    // MARK: Figures

    public struct Figure: Hashable, Sendable, Identifiable {
        public let label: String
        public let value: String
        /// The seller typed it in: Product Exit hasn't verified it.
        public let selfReported: Bool
        public var id: String { label }
    }

    public struct MetricsGrid: Hashable, Sendable {
        public let figures: [Figure]
        /// "Verified by Stripe · last synced 2 h ago", or "Verified by Stripe until December 1, 2026".
        public let verifiedBy: String?
        /// The connector is still connected.
        public let isCurrent: Bool

        init(_ d: ListingDetail, now: Date, format: Format) {
            let m = d.metrics
            let unverified = !d.passed(.revenue)
            var figures: [Figure] = []
            func add(_ label: String, _ value: String?, selfReported: Bool) {
                if let value { figures.append(Figure(label: label, value: value, selfReported: selfReported)) }
            }
            if d.stage == .postRevenue {
                add("Monthly recurring revenue", m.mrrCents.map(format.money), selfReported: unverified)
                add("Trailing 12-mo revenue", m.trailingRevenueCents.map(format.money), selfReported: unverified)
                add("Paying customers", m.payingCustomers.map(format.count), selfReported: unverified)
                add("Monthly churn", m.churnBps.map(format.percent), selfReported: unverified)
            } else {
                var seen = Set<String>() // two signals with one label would share an id
                for signal in d.traction where seen.insert(signal.label).inserted {
                    add(signal.label, format.count(signal.value), selfReported: true)
                }
            }
            add("Monthly costs", m.monthlyCostsCents.map(format.money), selfReported: true)
            add("Net revenue retention", m.nrrBps.map(format.percent), selfReported: unverified)
            add("Age", "\(d.ageMonths) mo", selfReported: false)
            self.figures = figures

            let source = Format.sourceName(m.revenueSource)
            if let source, d.stage == .postRevenue, !unverified {
                verifiedBy = "Verified by \(source)" + (m.revenueSyncedAt.map { " · last synced \(Format.timeAgo($0, now: now))" } ?? "")
                isCurrent = true
            } else if let source, d.stage == .postRevenue, let until = m.revenueVerifiedUntil {
                verifiedBy = "Verified by \(source) until \(format.longDate(until))"
                isCurrent = false
            } else {
                verifiedBy = nil
                isCurrent = false
            }
        }
    }

    public struct SaaSFigure: Hashable, Sendable, Identifiable {
        public let label: String
        /// How it is worked out, the same on every listing.
        public let definition: String
        public let value: String
        public let source: ListingDetail.SaaSMetric.Source
        /// "Verified", "Self-reported" or "Partial".
        public let sourceLabel: String
        public let sourceHelp: String
        public var id: String { label }

        init?(_ m: ListingDetail.SaaSMetric, format: Format) {
            guard let (label, definition) = Self.definitions[m.key] else { return nil }
            self.label = label
            self.definition = definition
            value = if m.na { "n/a" } else {
                switch m.unit {
                case .bps: format.percent(Int(clamping: m.value))
                case .cents: format.money(m.value)
                case .unknown: m.value.formatted(.number.locale(format.locale))
                }
            }
            source = m.source
            (sourceLabel, sourceHelp) = switch m.source {
            case .verified: ("Verified", "Computed from the connected payment source.")
            case .selfReported: ("Self-reported", "Entered by the seller.")
            case .partial: ("Partial", "Mixes connected data with figures the seller entered, such as costs.")
            case .unknown: ("", "")
            }
        }

        /// The web's `metric-labels.ts`, which follows `internal/saasmetrics`.
        static let definitions: [SaaSMetricKey: (String, String)] = [
            .growth3m: ("MRR growth, 3 months", "Compounded monthly MRR growth over the last 3 months."),
            .growth6m: ("MRR growth, 6 months", "Compounded monthly MRR growth over the last 6 months."),
            .growth12m: ("MRR growth, 12 months", "Compounded monthly MRR growth over the last 12 months."),
            .grossChurn: ("Gross MRR churn", "Churned plus contraction MRR divided by starting MRR. Monthly, averaged over the last 3 months."),
            .nrr: ("Net revenue retention", "Starting MRR plus expansion and reactivation, minus contraction and churned MRR, divided by starting MRR. Annualised from the last 3 months."),
            .logoChurn: ("Logo churn", "Customers lost divided by customers at the start of the month. Monthly, averaged over the last 3 months."),
            .arpu: ("ARPU", "Average revenue per user: MRR divided by paying customers."),
            .ltv: ("LTV", "Lifetime value: ARPU times gross margin, divided by monthly logo churn. Not available when churn is zero."),
            .cac: ("CAC", "Customer acquisition cost: marketing spend divided by new customers over the last 3 months. Always self-reported."),
            .annualProfit: ("Annual profit", "Trailing 12-month revenue minus 12 months of the stated running costs."),
            .profitMargin: ("Profit margin", "Annual profit divided by trailing 12-month revenue."),
            .topCustomer: ("Largest customer", "The largest customer's share of MRR."),
            .top10Customers: ("Top 10 customers", "The ten largest customers' share of MRR."),
        ]
    }

    public struct Traffic: Hashable, Sendable {
        public let verifiedBy: String
        public let isCurrent: Bool
        public let facts: [Figure]
        /// Newest first, up to 12.
        public let months: [Month]

        public struct Month: Hashable, Sendable, Identifiable {
            public let label: String
            public let visitors: String
            public let pageviews: String
            /// Of the busiest month shown, for the bar.
            public let share: Double
            public var id: String { label }
        }

        init?(_ t: ListingDetail.VerifiedTraffic, now: Date, format: Format) {
            let months = Array(t.months.reversed().prefix(12))
            guard !months.isEmpty else { return nil }
            let name = t.source == .plausible ? "Plausible" : "the connected source"
            if let until = t.verifiedUntil {
                verifiedBy = "Verified by \(name) until \(format.longDate(until))"
                isCurrent = false
            } else {
                verifiedBy = "Verified by \(name)" + (t.syncedAt.map { " · synced \(Format.timeAgo($0, now: now))" } ?? "")
                isCurrent = true
            }
            let partial = t.verifiedUntil == nil // the newest month is still going
            var facts: [Figure] = []
            if let full = partial ? months.dropFirst().first : months.first {
                let month = format.month(full.period)
                facts.append(Figure(label: "Visitors, \(month)", value: format.count(full.visitors), selfReported: false))
                facts.append(Figure(label: "Pageviews, \(month)", value: format.count(full.pageviews), selfReported: false))
            }
            let total = months.reduce(Int64(0)) { $0 + $1.visitors }
            facts.append(Figure(label: "Visitors, last \(months.count) months", value: format.count(total), selfReported: false))
            self.facts = facts
            let peak = max(1, months.map(\.visitors).max() ?? 1)
            self.months = months.enumerated().map { index, m in
                Month(
                    label: format.month(m.period) + (partial && index == 0 ? " (so far)" : ""),
                    visitors: format.count(m.visitors), pageviews: format.count(m.pageviews),
                    share: Double(m.visitors) / Double(peak)
                )
            }
        }
    }

    public struct BidHistory: Hashable, Sendable {
        public let bids: [Row]
        /// When there are none.
        public let empty: String

        public struct Row: Hashable, Sendable {
            /// "You", or an alias such as "Bidder 2".
            public let bidder: String
            public let when: String
            public let amount: String
        }

        init(_ a: AuctionDetail, now: Date, format: Format) {
            bids = a.bids.map {
                Row(bidder: $0.isViewer ? "You" : $0.alias, when: Format.timeAgo($0.createdAt, now: now), amount: format.money($0.amountCents))
            }
            empty = "No bids yet. The starting bid is \(format.money(a.startingBidCents))."
        }
    }

    // MARK: MRR

    public struct MRRChart: Hashable, Sendable {
        public let title: String
        public let verifiedBy: String
        public let isCurrent: Bool
        public let points: [Point]
        /// Start, end and change, for VoiceOver and as the chart's caption.
        public let summary: String
        /// Which months a connector supplied.
        public let verifiedMonths: String
        /// Known limits of the connector's figures.
        public let caveats: [String]
        /// Pro buyers and the seller can download every month.
        public let canExport: Bool
        let currency: String
        let locale: Locale

        public struct Point: Hashable, Sendable, Identifiable {
            /// The first of the month, in UTC.
            public let month: Date
            /// "Jan".
            public let label: String
            /// "January 2026".
            public let spokenMonth: String
            public let cents: Int64
            public let amount: String
            public let verified: Bool
            public var id: Date { month }
            /// For VoiceOver: "January 2026, $3,858.93, verified".
            public var spoken: String { "\(spokenMonth), \(amount), \(verified ? "verified" : "self-reported")" }
        }

        init?(_ d: ListingDetail, now: Date, format: Format) {
            let points = d.mrrHistory.compactMap { p -> Point? in
                guard let month = Format.monthDate(p.period) else { return nil }
                return Point(
                    month: month, label: format.monthShort(month), spokenMonth: format.month(month),
                    cents: p.mrrCents, amount: format.money(p.mrrCents), verified: p.verified
                )
            }
            guard d.stage == .postRevenue, points.count >= 2, let first = points.first, let last = points.last else { return nil }
            self.points = points
            title = "MRR, last \(points.count) months"
            let m = d.metrics
            let source = Format.sourceName(m.revenueSource)
            if let source, let until = m.revenueVerifiedUntil {
                (verifiedBy, isCurrent) = ("Verified by \(source) until \(format.longDate(until))", false)
            } else if let source, let synced = m.revenueSyncedAt {
                (verifiedBy, isCurrent) = ("Verified by \(source) · synced \(Format.timeAgo(synced, now: now))", true)
            } else {
                (verifiedBy, isCurrent) = ("Self-reported", false)
            }
            var change = ""
            if first.cents > 0 {
                let ratio = Double(last.cents - first.cents) / Double(first.cents)
                let percent = abs(ratio).formatted(.percent.precision(.fractionLength(0...1)).locale(format.locale))
                change = ratio == 0 ? ", no change" : ratio > 0 ? ", up \(percent)" : ", down \(percent)"
            }
            summary = "From \(first.amount) in \(first.spokenMonth) to \(last.amount) in \(last.spokenMonth)\(change)."
            verifiedMonths = Self.verifiedMonths(points)
            caveats = d.mrrCaveats.compactMap(Self.caveat)
            canExport = d.proViewer || d.viewer?.isSeller == true
            currency = d.currency
            locale = format.locale
        }

        /// A short amount for the chart's axis: "$4K".
        public func axisLabel(_ cents: Int64) -> String {
            let amount = Decimal(sign: cents < 0 ? .minus : .plus, exponent: -Money.fractionDigits(currency), significand: Decimal(cents.magnitude))
            return amount.formatted(.currency(code: currency).notation(.compactName).precision(.significantDigits(1...3)).locale(locale))
        }

        static func verifiedMonths(_ points: [Point]) -> String {
            if points.allSatisfy(\.verified) { return "Every month is verified by the connected source." }
            if !points.contains(where: \.verified) { return "Every month is self-reported." }
            // Runs of verified months next to each other.
            var runs: [[Point]] = []
            for (index, point) in points.enumerated() where point.verified {
                if index > 0, points[index - 1].verified {
                    runs[runs.count - 1].append(point)
                } else {
                    runs.append([point])
                }
            }
            let named = runs.map { run in
                run.count == 1 ? run[0].spokenMonth : "\(run[0].spokenMonth) to \(run[run.count - 1].spokenMonth)"
            }
            return "Verified by the connected source: \(ListFormatter.localizedString(byJoining: named)). The other months are self-reported, and drawn lighter."
        }

        static func caveat(_ c: ListingDetail.MRRCaveat) -> String? {
            guard let source = Format.sourceName(c.source) else { return nil }
            let texts = c.codes.compactMap { code -> String? in
                switch code {
                case .rebuiltFromCurrentSubscriptions: "MRR is rebuilt from subscriptions as they are now, so past plan changes are not reflected in earlier months."
                case .discountsNotSubtracted: "Discounts are not subtracted, so MRR may be higher than what customers actually paid."
                case .currentVariantPrices: "MRR uses each plan variant's current price, not the price at the time."
                case .unknown: nil
                }
            }
            let text = (texts + (c.note.isEmpty ? [] : [c.note])).joined(separator: " ")
            return text.isEmpty ? nil : "\(source): \(text)"
        }
    }

    // MARK: About and links

    public struct About: Hashable, Sendable {
        public let description: String
        /// The first six sentences, when there are more.
        public let preview: String?
        /// "Read all (2 min)".
        public let readAll: String?
        public let saleReason: String

        init(_ d: ListingDetail) {
            description = d.description
            preview = Self.preview(d.description, sentences: 6)
            let words = d.description.split(whereSeparator: \.isWhitespace).count
            readAll = preview == nil ? nil : "Read all (\(max(1, Int((Double(words) / 200).rounded()))) min)"
            saleReason = d.saleReason
        }

        /// Cut after `sentences` sentences. Nil when it already fits.
        static func preview(_ text: String, sentences: Int) -> String? {
            var count = 0
            var index = text.startIndex
            while index < text.endIndex {
                let next = text.index(after: index)
                if ".!?".contains(text[index]), next == text.endIndex || (text[next].isWhitespace && !".!?".contains(text[next])) {
                    count += 1
                    if count == sentences {
                        let rest = text[next...].trimmingCharacters(in: .whitespacesAndNewlines)
                        return rest.isEmpty ? nil : String(text[..<next])
                    }
                }
                index = next
            }
            return nil
        }
    }

    public struct Links: Hashable, Sendable {
        public let socials: [Destination]
        public let links: [Destination]

        public struct Destination: Hashable, Sendable, Identifiable {
            public let label: String
            public let url: URL
            /// Shown before leaving the app.
            public let host: String
            public var id: URL { url }
        }

        init?(_ d: ListingDetail) {
            socials = d.socials.compactMap { s in
                let label: String? = switch s.platform {
                case .github: "GitHub"
                case .x: "X"
                case .instagram: "Instagram"
                case .facebook: "Facebook"
                case .tiktok: "TikTok"
                case .youtube: "YouTube"
                case .unknown: nil
                }
                return label.flatMap { Self.destination($0, s.url) }
            }
            links = d.links.compactMap { Self.destination($0.label, $0.url) }
            if socials.isEmpty, links.isEmpty { return nil }
        }

        /// Web pages only, so a seller's link can't open something else on the phone.
        static func destination(_ label: String, _ text: String) -> Destination? {
            guard let url = URL(string: text), let scheme = url.scheme?.lowercased(), scheme == "https" || scheme == "http",
                  let host = url.host(), !host.isEmpty else { return nil }
            return Destination(label: label, url: url, host: host)
        }
    }

    // MARK: Tech

    public struct Tech: Hashable, Sendable {
        /// "3,970 commits · 52% test coverage · code scan passed".
        public let summary: String?
        public let stack: [String]
        /// The three biggest, then "Other".
        public let languages: [Language]
        public let services: [Service]

        public struct Language: Hashable, Sendable, Identifiable {
            public let name: String
            public let share: String
            public let fraction: Double
            public var id: String { name }
        }

        public struct Service: Hashable, Sendable, Identifiable {
            public let layer: String
            public let service: String
            public let transfersAs: String
            public let cost: String
            public var id: String { "\(layer)-\(service)" }
        }

        init?(_ d: ListingDetail, format: Format) {
            let t = d.tech
            let parts = [
                t.commitCount.map { "\(format.count($0)) commits" },
                t.testCoverageBps.map { "\(format.percent($0)) test coverage" },
                t.codeScanPassed ? "code scan passed" : nil,
            ].compactMap { $0 }
            summary = parts.isEmpty ? nil : parts.joined(separator: " · ")
            stack = d.techStack
            languages = Self.languages(t.languages, format: format)
            services = t.services.map {
                Service(
                    layer: $0.layer, service: $0.service, transfersAs: $0.transfersAs,
                    cost: $0.monthlyCostCents.map(format.money) ?? ($0.costNote.isEmpty ? "—" : $0.costNote)
                )
            }
            if languages.isEmpty, services.isEmpty, stack.isEmpty { return nil }
        }

        static func languages(_ all: [ListingDetail.Language], format: Format) -> [Language] {
            var shown = Array(all.prefix(3))
            let other = all.dropFirst(3).reduce(0) { $0 + $1.shareBps }
            if other > 0 { shown.append(ListingDetail.Language(name: "Other", shareBps: other)) }
            return shown.map { Language(name: $0.name, share: format.percent($0.shareBps), fraction: Double($0.shareBps) / 10_000) }
        }
    }

    public struct Code: Hashable, Sendable {
        public let verified: Bool
        public let facts: [Figure]
        /// "Go 67% · TypeScript 33%".
        public let languages: String?
        public let repositories: String?
        public let note = "Read-only statistics. The source code itself is never shared through Product Exit."

        init(_ c: ListingDetail.Tech.Code, format: Format) {
            verified = c.verified
            let age = c.repoAgeMonths < 1 ? "Under a month"
                : c.repoAgeMonths < 24 ? "\(c.repoAgeMonths) \(c.repoAgeMonths == 1 ? "month" : "months")"
                : "\((Double(c.repoAgeMonths) / 12).formatted(.number.precision(.fractionLength(0...1)).locale(format.locale))) years"
            facts = [
                ("Commits, last 30 days", format.count(c.commits30d)),
                ("Commits, last 90 days", format.count(c.commits90d)),
                ("Last commit", c.lastCommitAt.map(format.longDate) ?? "—"),
                ("Contributors", format.count(c.contributors)),
                ("Repository age", age),
                ("Open issues", format.count(c.openIssues)),
                ("Lines of code (approx.)", "~\(format.count(c.approxLines))"),
                ("CI configured", c.ciConfigured ? "Yes" : "No"),
            ].map { Figure(label: $0.0, value: $0.1, selfReported: false) }
            let languages = c.languages.prefix(4).map { "\($0.name) \(format.percent($0.shareBps))" }
            self.languages = languages.isEmpty ? nil : languages.joined(separator: " · ")
            repositories = c.repoNames.isEmpty ? nil : c.repoNames.joined(separator: ", ")
        }
    }

    // MARK: Terms, checks and the seller

    public struct Terms: Hashable, Sendable {
        public let escrow: String
        public let handover: String?

        init(_ d: ListingDetail) {
            escrow = "Your payment is held in escrow. It's released to the seller only after every handover item is confirmed "
                + "and your \(d.inspectionDays)-day inspection window ends."
            let parts = [
                d.supportDays.map { $0 == 0 ? "no post-sale support" : "\($0) days of support" },
                d.nonCompeteMonths.map { $0 == 0 ? "no non-compete" : "a \($0)-month non-compete" },
            ].compactMap { $0 }
            handover = parts.isEmpty ? nil
                : "Handover contract: \(parts.joined(separator: " and ")). You and the seller both sign it when an offer is accepted."
        }
    }

    public struct Verification: Hashable, Sendable {
        public let checks: [Check]
        /// Shown when there are none.
        public let empty = "No checks completed yet. Figures are self-reported."

        public struct Check: Hashable, Sendable, Identifiable {
            public let title: String
            public let detail: String
            public var id: String { title }
        }

        init(_ d: ListingDetail) {
            var checks = d.verifications.filter { $0.status == .passed }.compactMap { v -> Check? in
                let title: String? = switch v.kind {
                case .revenue: "Revenue verified"
                case .codeScan: "Code scan passed"
                case .domain: "Domain ownership confirmed"
                case .traffic: "Traffic verified"
                case .unknown: nil
                }
                return title.map { Check(title: $0, detail: v.detail) }
            }
            if d.seller.backgroundClear { checks.append(Check(title: "Background check clear", detail: "Checked with Checkr")) }
            if d.seller.identityVerified {
                checks.append(Check(title: "Seller identity verified", detail: "Government ID and selfie, checked with Stripe Identity"))
            }
            self.checks = checks
        }
    }

    public struct SellerCard: Hashable, Sendable {
        public let id: String
        public let name: String
        /// "Backend engineer · member since 2026".
        public let subtitle: String
        /// "4.5 (3 reviews)", or "No reviews yet".
        public let rating: String
        public let identityVerified: Bool
        public let backgroundClear: Bool
        public let avatarPath: String
        public let facts: [Figure]

        init(_ d: ListingDetail, format: Format) {
            let s = d.seller
            id = s.id
            name = s.displayName
            let year = Calendar(identifier: .gregorian).component(.year, from: s.memberSince)
            subtitle = [s.headline, "member since \(year)"].filter { !$0.isEmpty }.joined(separator: " · ")
            if let average = s.ratingAverage, s.ratingCount > 0 {
                let stars = average.formatted(.number.precision(.fractionLength(1)).locale(format.locale))
                rating = "\(stars) (\(s.ratingCount) \(s.ratingCount == 1 ? "review" : "reviews"))"
            } else {
                rating = "No reviews yet"
            }
            identityVerified = s.identityVerified
            backgroundClear = s.backgroundClear
            avatarPath = s.avatarUrl
            facts = [
                ("Products sold", format.count(s.productsSold)),
                d.supportDays.map { ("Post-sale support", "\($0) days") },
                d.nonCompeteMonths.map { ("Non-compete", $0 == 0 ? "None" : "\($0) months") },
            ].compactMap { $0 }.map { Figure(label: $0.0, value: $0.1, selfReported: false) }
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
struct Format: Sendable {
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
    func category(_ raw: String) -> String {
        let words = raw.replacing("_and_", with: " & ").replacing("_", with: " ")
        return words.prefix(1).uppercased() + words.dropFirst()
    }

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
