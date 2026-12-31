import Foundation
import ProductExitKit
import Testing
@testable import MarketplaceCore

// The fixtures are answers from `GET /api/v1/listings/{id}` on a real API with demo data
// (`.superpowers/sdd/…/devapi.sh`): Briefwell given photos, a video, Plausible traffic and a GitHub repository; Formwell
// behind an NDA that hides its identity and financials, seen signed out and by its seller; Tallymatch in early access,
// seen by a Pro buyer; an auction; one under offer; one before revenue. Sold, removed and early-access listings are a
// 404 with `not-found.json`. Nothing personal is in them: the people are demo accounts.

/// A fixture's raw text.
func fixture(_ name: String) throws -> Data {
    let url = try #require(Bundle.module.url(forResource: name, withExtension: "json", subdirectory: "Fixtures"))
    return try Data(contentsOf: url)
}

/// A captured listing, with some of its fields replaced.
func detail(_ name: String, _ change: (inout [String: Any]) -> Void = { _ in }) throws -> ListingDetail {
    var root = try #require(try JSONSerialization.jsonObject(with: fixture(name)) as? [String: Any])
    var listing = try #require(root["listing"] as? [String: Any])
    change(&listing)
    root["listing"] = listing
    return try APIJSON.decoder().decode(ListingDetailEnvelope.self, from: JSONSerialization.data(withJSONObject: root)).listing
}

/// The API's `OfferRef`, as `viewer.pendingOffer`.
func pendingOffer(_ id: String, _ amountCents: Int64, awaiting: String, message: String = "") -> [String: Any] {
    ["id": id, "amountCents": amountCents, "createdAt": "2026-12-21T09:00:00-07:00", "proposedBy": awaiting == "seller" ? "buyer" : "seller",
     "awaiting": awaiting, "message": message, "expiresAt": "2026-12-28T09:00:00-07:00", "inspectionDays": NSNull(),
     "supportDays": NSNull(), "termsNote": "", "round": awaiting == "seller" ? 1 : 2]
}

/// When the fixtures were captured.
let captured = try! Date("2026-12-21T09:30:00-07:00", strategy: .iso8601)
private let us = Locale(identifier: "en_US")
private let denver = TimeZone(identifier: "America/Denver")!

private func sections(_ name: String, now: Date = captured, _ change: (inout [String: Any]) -> Void = { _ in }) throws -> ListingSections {
    ListingSections(try detail(name, change), now: now, locale: us, timeZone: denver)
}

extension ListingSections {
    var ids: [String] { sections.map(\.id) }
    var header: Header? { sections.lazy.compactMap { if case .header(let v) = $0 { v } else { nil } }.first }
    var price: Price? { sections.lazy.compactMap { if case .price(let v) = $0 { v } else { nil } }.first }
    var actions: ActionArea? { sections.lazy.compactMap { if case .actions(let v) = $0 { v } else { nil } }.first }
    var metrics: MetricsGrid? { sections.lazy.compactMap { if case .metrics(let v) = $0 { v } else { nil } }.first }
    var mrr: MRRChart? { sections.lazy.compactMap { if case .mrr(let v) = $0 { v } else { nil } }.first }
    var traffic: Traffic? { sections.lazy.compactMap { if case .traffic(let v) = $0 { v } else { nil } }.first }
    var tech: Tech? { sections.lazy.compactMap { if case .tech(let v) = $0 { v } else { nil } }.first }
    var gallery: Gallery? { sections.lazy.compactMap { if case .gallery(let v) = $0 { v } else { nil } }.first }
    var seller: SellerCard? { sections.lazy.compactMap { if case .seller(let v) = $0 { v } else { nil } }.first }
}

@Suite struct ListingSectionsTests {
    @Test func everySectionOfTheWebPageWhenTheListingHasIt() throws {
        let page = try sections("fixed-buyer")
        #expect(page.ids == [
            "header", "price", "actions", "dataRoom", "gallery", "metrics", "saasMetrics", "traffic", "disclaimer", "mrr", "about",
            "links", "inclusions", "tech", "code", "terms", "verification", "seller",
        ])
        #expect(page.title == "Briefwell")
        #expect(page.path == "/listings/briefwell-20000104")
        #expect(page.canReport)
        let header = try #require(page.header)
        #expect(header.category == "Legal")
        #expect(header.stageLabel == "Post-revenue")
        #expect(header.badges == [.verifiedRevenue, .codeScanned])
        #expect(header.subtitle == "Subscription billing · listed 7 days ago.")
        #expect(header.canWatch)
    }

    @Test func aProductWithoutRecurringBillingSaysSo() throws {
        let free = try sections("fixed-buyer") { $0["billingModel"] = "none" }
        #expect(free.header?.subtitle == "Free, no billing · listed 7 days ago.")
        let once = try sections("fixed-buyer") { $0["billingModel"] = "one_time" }
        #expect(once.header?.subtitle == "One-time purchase · listed 7 days ago.")
    }

    @Test func auctionsAddBidsAndEarlyAccessSaysWhen() throws {
        let auction = try sections("auction-anon")
        #expect(auction.ids.contains("bidHistory"))
        #expect(auction.header?.badges.first == .auction)
        let early = try sections("early-pro")
        #expect(early.ids.prefix(3) == ["header", "earlyAccess", "price"])
        guard case .earlyAccess(let notice) = early.sections[1] else { return #expect(Bool(false)) }
        // The time has a narrow space before AM.
        #expect(notice.replacing("\u{202F}", with: " ") == "Early access. This listing opens to everyone on December 23, 2026 at 9:29 AM. "
            + "Until then it's shown to Pro buyers and people the seller shares it with.")
        #expect(early.header?.badges.contains(.earlyAccess) == true)
    }

    /// What the NDA hides arrives empty, and its sections go. Nothing here decides what it covers.
    @Test func sectionsTheServerMaskedAreLeftOut() throws {
        let page = try sections("nda-anon")
        #expect(page.title == "A software business in healthcare")
        #expect(page.ids == ["header", "price", "actions", "metrics", "disclaimer", "about", "inclusions", "tech", "terms", "verification", "seller"])
        #expect(page.metrics?.figures.map(\.label) == ["Age"])
        #expect(page.metrics?.verifiedBy == "Verified by Stripe · last synced 1 day ago") // the server says it is verified; the figures stay hidden
        #expect(page.header?.logoPath == "")
        #expect(page.header?.badges.contains(.nda) == true)
        let nda = try #require(page.actions?.nda)
        #expect(nda.title == "Some details are confidential")
        #expect(nda.hidden == ["Product name, logo and links", "Revenue and costs"])
        #expect(!nda.unlocked && !nda.isSeller)
    }

    @Test func anNDACanHideWhoTheSellerIs() throws {
        let hidden = try sections("nda-anon") { listing in
            var seller = listing["seller"] as! [String: Any]
            seller["displayName"] = "Confidential seller"
            seller["nameHidden"] = true
            listing["seller"] = seller
            var nda = listing["nda"] as! [String: Any]
            nda["hidden"] = ["seller"]
            listing["nda"] = nda
        }
        #expect(hidden.actions?.nda?.hidden == ["Seller's name and profile"])
        #expect(hidden.seller?.opensProfile == false)
        #expect(hidden.seller?.rating == "Name and reviews are shared once the seller approves your NDA.")
        #expect(try sections("nda-anon").seller?.opensProfile == true) // servers without the field
    }

    @Test func theSellerSeesEverythingAndTheirOwnStudio() throws {
        let page = try sections("nda-seller")
        #expect(page.title == "Formwell")
        #expect(!page.canReport)
        #expect(page.header?.canWatch == false)
        #expect(page.actions?.offer == .yourListing(productID: "10000000-0000-4000-8000-000000000002"))
        #expect(page.actions?.canMessage == false)
        #expect(page.actions?.nda?.title == "NDA required")
        #expect(page.metrics?.figures.first == .init(label: "Monthly recurring revenue", value: "$4,800", selfReported: false))
        // One month is not a chart.
        #expect(page.mrr == nil)
    }

    @Test func aSignerWhoIsUnlockedSeesTheName() throws {
        let page = try sections("nda-anon") { listing in
            listing["name"] = "Formwell"
            listing["nda"] = ["kind": "builtin", "hidden": ["identity", "financials"], "unlocked": true, "status": "approved"]
        }
        #expect(page.title == "Formwell")
        #expect(page.actions?.nda?.message == "You're seeing confidential details covered by the NDA you signed. Keep them to yourself.")
    }

    @Test func aPendingNDASaysWhoIsReviewingIt() throws {
        let page = try sections("nda-anon") { $0["nda"] = ["kind": "custom", "hidden": ["financials", "media", "warp"], "unlocked": false, "status": "pending"] }
        let nda = try #require(page.actions?.nda)
        #expect(page.title == "Confidential listing") // the identity isn't hidden, so the server's name stands
        #expect(nda.hidden == ["Revenue and costs", "Photos and video"])
        #expect(nda.message.hasPrefix("The seller shares these after you sign their NDA"))
        #expect(nda.message.hasSuffix("You signed the NDA and we emailed you a copy. Priya N. is reviewing your request."))
    }

    @Test func thePriceIsExactWithAnApproximationBesideIt() throws {
        let page = try sections("fixed-buyer")
        let price = try #require(page.price)
        #expect(price.label == "Asking price")
        #expect(price.amount == "$132,000")
        #expect(price.approximate == "≈ €123,283.83") // as the website writes it
        #expect(price.multiple == "≈ 2.5× annualized revenue")
        #expect(price.auctionStatus(now: captured) == nil)
        let same = try sections("fixed-buyer") { $0["displayCurrency"] = "USD" }
        #expect(same.price?.approximate == nil)
    }

    @Test func anAuctionShowsItsBidAndClock() throws {
        let page = try sections("auction-anon")
        let price = try #require(page.price)
        #expect(price.label == "Current bid")
        #expect(price.amount == "$56,000")
        // The bidding panel has the only countdown while bids are open.
        #expect(price.auctionStatus(now: captured) == "3 bids · Reserve not met")
        #expect(price.auctionStatus(now: captured, spoken: true) == "3 bids, Reserve not met")
        #expect(page.actions?.offer == .bidding(minimum: "Minimum bid $57,120", standing: nil))
        let seller = try sections("auction-anon") { $0["viewer"] = ["isSeller": true, "watching": false, "productId": "p1"] }
        #expect(seller.price?.auctionStatus(now: captured) == "3 bids · 1d 23h left · Reserve not met")
        #expect(seller.price?.auctionStatus(now: captured, spoken: true) == "3 bids, 1 day 23 hours left, Reserve not met")
        // The server decides when bidding ends, not this phone's clock: past the end it may still take bids.
        let pastTheEnd = try sections("auction-anon", now: captured.addingTimeInterval(3 * 86_400))
        #expect(pastTheEnd.actions?.offer == .bidding(minimum: "Minimum bid $57,120", standing: nil))
        let closed = try sections("auction-anon") { listing in
            var auction = listing["auction"] as! [String: Any]
            auction["open"] = false
            listing["auction"] = auction
        }
        #expect(closed.actions?.offer == .closed("This auction has ended."))
        let leading = try sections("auction-anon") { listing in
            var auction = listing["auction"] as! [String: Any]
            auction["viewerStatus"] = "leading"
            listing["auction"] = auction
        }
        #expect(leading.actions?.offer == .bidding(minimum: "Minimum bid $57,120", standing: "You're the highest bidder."))
    }

    @Test func bidHistoryNamesTheVisitorYou() throws {
        let page = try sections("auction-anon") { listing in
            var auction = listing["auction"] as! [String: Any]
            var bids = auction["bids"] as! [[String: Any]]
            bids[0]["isViewer"] = true
            auction["bids"] = bids
            listing["auction"] = auction
        }
        guard case .bidHistory(let history) = try #require(page.sections.first { $0.id == "bidHistory" }) else { return #expect(Bool(false)) }
        #expect(history.bids.map(\.bidder) == ["You", "Bidder 2", "Bidder 1"])
        #expect(history.bids.first?.when == "1 day ago")
        #expect(history.bids.first?.amount == "$56,000")
    }

    /// The slot later screens fill: what it holds comes from the server's state alone.
    @Test func theActionSlotFollowsTheServer() throws {
        let cases: [(String, (inout [String: Any]) -> Void, ListingSections.ActionArea.Offer)] = [
            ("underoffer-anon", { (_: inout [String: Any]) in }, ListingSections.ActionArea.Offer.underOffer("Under offer. A deal is in progress.")),
            ("underoffer-anon", { $0["underLoi"] = true }, .underOffer("Under LOI. The seller is in exclusive talks.")),
            ("fixed-buyer", { _ in }, .offers),
            ("fixed-buyer", { $0["status"] = "ended" }, .closed("This listing isn't taking offers.")),
            ("fixed-buyer", { $0["status"] = "relisting" }, .closed("This listing isn't taking offers.")),
            ("underoffer-anon", {
                $0["viewer"] = ["isSeller": false, "watching": false, "productId": NSNull(), "pendingOffer": NSNull(), "dealId": "d1"]
            }, .yourDeal(dealID: "d1")),
            ("fixed-buyer", {
                $0["viewer"] = ["isSeller": false, "watching": true, "productId": NSNull(), "dealId": NSNull(),
                                "pendingOffer": pendingOffer("o1", 12_000_000, awaiting: "seller")]
            }, .pendingOffer(.init(id: "o1", text: "Your offer of $120,000 is with the seller.", awaiting: .seller))),
            ("fixed-buyer", {
                $0["viewer"] = ["isSeller": false, "watching": true, "productId": NSNull(), "dealId": NSNull(),
                                "pendingOffer": pendingOffer("o2", 12_500_000, awaiting: "buyer")]
            }, .pendingOffer(.init(id: "o2", text: "The seller replied with $125,000. It's your turn to answer.", awaiting: .buyer))),
        ]
        for (name, change, offer) in cases {
            #expect(try sections(name, change).actions?.offer == offer)
        }
    }

    /// A listing that has left the market for good, as a watched one can be: no offer as if it would work.
    @Test(arguments: [("sold", ListingStatus.sold), ("withdrawn", .withdrawn), ("removed", .removed)])
    func aListingNoLongerForSaleTakesNoOffers(raw: String, status: ListingStatus) throws {
        let page = try sections("fixed-buyer") { $0["status"] = raw }
        #expect(ListingStatus(rawValue: raw) == status)
        #expect(page.actions?.offer == .closed("This listing isn't taking offers."))
    }

    @Test func buyerRequirementsAreForBuyersOnly() throws {
        let requirements: [String: Any] = ["requireIdentity": true, "requireProofOfFunds": true, "proofTier": "50k_250k"]
        #expect(try sections("fixed-buyer") { $0["buyerRequirements"] = requirements }.actions?.requirements == ["Verified identity", "Proof of funds ($50k–$250k or above)"])
        #expect(try sections("nda-seller") { $0["buyerRequirements"] = requirements }.actions?.requirements == [])
        // The notice is for buyers only.
        #expect(try sections("nda-seller") { $0["buyerRequirements"] = requirements }.actions?.buyerRequirements == nil)
        #expect(try sections("fixed-buyer") { $0["buyerRequirements"] = requirements }.actions?.buyerRequirements
            == ListingBuyerRequirements(requireIdentity: true, requireProofOfFunds: true, proofTier: .from50kTo250k))
        let nothing: [String: Any] = ["requireIdentity": false, "requireProofOfFunds": false, "proofTier": ""]
        #expect(try sections("fixed-buyer") { $0["buyerRequirements"] = nothing }.actions?.requirements == [])
        let decoded = try detail("fixed-buyer") { $0["buyerRequirements"] = requirements }
        #expect(decoded.buyerRequirements == ListingBuyerRequirements(requireIdentity: true, requireProofOfFunds: true, proofTier: .from50kTo250k))
    }

    @Test func figuresSayWhatIsVerified() throws {
        let metrics = try #require(try sections("fixed-buyer").metrics)
        #expect(metrics.figures.map(\.label) == [
            "Monthly recurring revenue", "Trailing 12-mo revenue", "Paying customers", "Monthly churn", "Monthly costs",
            "Net revenue retention", "Age",
        ])
        #expect(metrics.figures.map(\.value) == ["$4,400", "$49,489.07", "63", "1.2%", "$96", "101%", "44 mo"])
        #expect(metrics.figures.filter(\.selfReported).map(\.label) == ["Monthly costs"])
        #expect(metrics.verifiedBy == "Verified by Stripe · last synced 7 h ago")
        #expect(metrics.isCurrent)

        let unverified = try #require(try sections("fixed-buyer") { $0["verifications"] = [Any]() }.metrics)
        #expect(unverified.figures.filter(\.selfReported).map(\.label) == [
            "Monthly recurring revenue", "Trailing 12-mo revenue", "Paying customers", "Monthly churn", "Monthly costs", "Net revenue retention",
        ])
        #expect(unverified.verifiedBy == nil)
    }

    @Test func beforeRevenueTheTractionIsShown() throws {
        let page = try sections("prerevenue-anon")
        #expect(page.metrics?.figures.map(\.label) == ["Waitlist", "Stars", "Monthly costs", "Age"])
        #expect(page.metrics?.figures.allSatisfy { $0.selfReported || $0.label == "Age" } == true)
        #expect(page.mrr == nil)
        #expect(page.header?.stageLabel == "Pre-revenue")
    }

    @Test func saasMetricsCarryTheirSource() throws {
        guard case .saasMetrics(let figures) = try #require(try sections("fixed-buyer").sections.first { $0.id == "saasMetrics" })
        else { return #expect(Bool(false)) }
        #expect(figures.map(\.label) == ["MRR growth, 3 months", "MRR growth, 6 months", "Gross MRR churn", "Net revenue retention", "ARPU", "Annual profit", "Profit margin"])
        #expect(figures.map(\.value) == ["1.2%", "1.2%", "1.2%", "101%", "$69.84", "$48,337.07", "97.7%"])
        #expect(figures.map(\.sourceLabel) == ["Verified", "Verified", "Self-reported", "Self-reported", "Verified", "Partial", "Partial"])
    }

    @Test func trafficNewestFirstWithThePartialMonthMarked() throws {
        let traffic = try #require(try sections("fixed-buyer").traffic)
        #expect(traffic.verifiedBy == "Verified by Plausible · synced 2 h ago")
        #expect(traffic.months.map(\.label) == ["December 2026 (so far)", "November 2026", "October 2026", "September 2026"])
        #expect(traffic.facts.map(\.label) == ["Visitors, November 2026", "Pageviews, November 2026", "Visitors, last 4 months"])
        #expect(traffic.facts.map(\.value) == ["4,150", "11,400", "16,900"])
        #expect(traffic.months.last?.share == 1)
    }

    @Test func theMRRChartSaysWhereItWentAndWhatIsVerified() throws {
        let chart = try #require(try sections("fixed-buyer").mrr)
        #expect(chart.title == "MRR, last 12 months")
        #expect(chart.verifiedBy == "Verified by Stripe · synced 7 h ago")
        #expect(chart.points.count == 12)
        #expect(chart.points.first?.label == "Jan")
        #expect(chart.points.first?.spoken == "January 2026, $3,858.93, verified")
        #expect(chart.summary == "From $3,858.93 in January 2026 to $4,400 in December 2026, up 14%.")
        #expect(chart.verifiedMonths == "Every month is verified by the connected source.")
        #expect(chart.caveats == ["Stripe: MRR is rebuilt from subscriptions as they are now, so past plan changes are not reflected in earlier months."])
        #expect(chart.axisLabel(400_000) == "$4K")
        #expect(chart.axisLabel(0) == "$0")
        #expect(!chart.canExport)
        #expect(try sections("early-pro").mrr?.canExport == true)
    }

    @Test func mixedMonthsNameTheVerifiedOnes() throws {
        let page = try sections("fixed-buyer") { listing in
            var history = listing["mrrHistory"] as! [[String: Any]]
            for index in history.indices where index < 3 || index == 6 { history[index]["verified"] = false }
            listing["mrrHistory"] = history
        }
        #expect(page.mrr?.verifiedMonths == "Verified by the connected source: April 2026 to June 2026 and August 2026 to December 2026. "
            + "The other months are self-reported, and drawn lighter.")
        #expect(page.mrr?.points.first?.spoken == "January 2026, $3,858.93, self-reported")
    }

    @Test func aboutCutsLongTextAfterSixSentences() throws {
        let long = (1...8).map { "Sentence \($0) is here." }.joined(separator: " ")
        #expect(ListingSections.About.preview(long, sentences: 6) == (1...6).map { "Sentence \($0) is here." }.joined(separator: " "))
        #expect(ListingSections.About.preview("One. Two.", sentences: 6) == nil)
        #expect(ListingSections.About.preview("Version 1.2 is out. Really!", sentences: 1) == "Version 1.2 is out.")
    }

    @Test func linksAreWebPagesOnly() throws {
        let page = try sections("fixed-buyer") { listing in
            listing["links"] = [["label": "Docs", "url": "https://briefwell.com/docs"], ["label": "Call", "url": "tel:123"], ["label": "Bad", "url": "javascript:alert(1)"]]
            listing["socials"] = [["platform": "x", "url": "https://x.com/briefwell"], ["platform": "myspace", "url": "https://myspace.com/b"]]
        }
        guard case .links(let links) = try #require(page.sections.first { $0.id == "links" }) else { return #expect(Bool(false)) }
        #expect(links.links.map(\.label) == ["Docs"])
        #expect(links.links.first?.host == "briefwell.com")
        #expect(links.socials.map(\.label) == ["X"])
    }

    @Test func galleryVideoOpensOnlyOnItsProvider() throws {
        let gallery = try #require(try sections("fixed-buyer").gallery)
        #expect(gallery.images.count == 2)
        #expect(gallery.video == .init(title: "Watch on YouTube", url: URL(string: "https://www.youtube.com/watch?v=dQw4w9WgXcQ")!))
        let elsewhere = try sections("fixed-buyer") { $0["video"] = ["provider": "youtube", "url": "https://evil.example/watch", "embedUrl": ""] }
        #expect(elsewhere.gallery?.video == nil)
    }

    @Test func techFoldsSmallLanguagesIntoOther() throws {
        let tech = try #require(try sections("fixed-buyer").tech)
        #expect(tech.summary == "3,970 commits · 52% test coverage · code scan passed")
        #expect(tech.languages.map(\.name) == ["PHP", "Vue", "Blade", "Other"])
        #expect(tech.languages.map(\.share) == ["64%", "23%", "9%", "4%"])
        #expect(tech.services.last?.cost == "% of volume")
        #expect(tech.services.first?.cost == "$48")
        #expect(tech.stack == ["Laravel", "MySQL", "Vue"])
    }

    @Test func codeCardFromGitHub() throws {
        guard case .code(let code) = try #require(try sections("fixed-buyer").sections.first { $0.id == "code" }) else { return #expect(Bool(false)) }
        #expect(code.verified)
        #expect(code.facts.map(\.value) == ["41", "130", "December 20, 2026", "3", "2.4 years", "12", "~2,250", "Yes"])
        #expect(code.languages == "Go 66.7% · TypeScript 33.3%")
        #expect(code.repositories == "briefwell/app")
    }

    @Test func termsVerificationAndSeller() throws {
        let page = try sections("fixed-buyer")
        #expect(page.sections.contains(.terms(.init(try detail("fixed-buyer")))))
        guard case .terms(let terms) = try #require(page.sections.first { $0.id == "terms" }),
              case .verification(let checks) = try #require(page.sections.first { $0.id == "verification" })
        else { return #expect(Bool(false)) }
        #expect(terms.escrow.contains("your 7-day inspection window ends"))
        #expect(terms.handover == "Handover contract: 30 days of support and a 36-month non-compete. You and the seller both sign it when an offer is accepted.")
        #expect(checks.checks.map(\.title) == ["Revenue verified", "Traffic verified", "Code scan passed", "Seller identity verified"])
        let seller = try #require(page.seller)
        #expect(seller.name == "Diego M.")
        #expect(seller.subtitle == "Backend engineer · member since 2026")
        #expect(seller.rating == "No reviews yet")
        #expect(seller.facts.map(\.label) == ["Products sold", "Post-sale support", "Non-compete"])
        let none = try sections("fixed-buyer") { listing in
            listing["verifications"] = [Any]()
            var seller = listing["seller"] as! [String: Any]
            seller["identityVerified"] = false
            seller["ratingAverage"] = 4.5
            seller["ratingCount"] = 1
            listing["seller"] = seller
        }
        guard case .verification(let empty) = try #require(none.sections.first { $0.id == "verification" }) else { return #expect(Bool(false)) }
        #expect(empty.checks.isEmpty)
        #expect(none.seller?.rating == "4.5 (1 review)")
    }

    @Test func valuesItDoesNotKnowStillDecode() throws {
        let odd = try detail("fixed-buyer") { listing in
            listing["status"] = "paused"
            listing["billingModel"] = "barter"
            listing["plan"] = "gold"
            listing["video"] = ["provider": "tiktok", "url": "https://tiktok.com/x", "embedUrl": ""]
            listing["extra"] = 1
        }
        #expect(odd.status == .unknown && odd.billingModel == .unknown && odd.plan == .unknown && odd.video?.provider == .unknown)
        let page = ListingSections(odd, now: captured, locale: us, timeZone: denver)
        #expect(page.header?.subtitle == "Listed 7 days ago.")
        #expect(page.gallery?.video == nil)
    }
}
