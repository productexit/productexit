import Foundation
import ProductExitKit
import Testing
@testable import MarketplaceCore

/// The API's `ListingChannel`, with some fields replaced.
func channelJSON(_ changes: [String: Any] = [:]) -> [String: Any] {
    let json: [String: Any] = [
        "platform": "youtube", "channelUrl": "https://www.youtube.com/@quietkitchens", "niche": "Cooking for one",
        "subscribers": 128_000, "monthlyViews": 940_500, "monetized": true, "brandAccount": true, "activeStrikes": 0,
        "contentNotes": "Music is licensed from Epidemic Sound.", "monthlyRevenueCents": 215_000,
        "monthlyProfitCents": 160_050, "revenueReviewedAt": "2026-12-10T18:00:00.123456Z",
    ]
    return json.merging(changes) { $1 }
}

/// What the server sends in place of a channel's hidden fields.
private var everythingHidden: [String: Any] { [
    "channelUrl": NSNull(), "subscribers": NSNull(), "monthlyViews": NSNull(), "contentNotes": NSNull(),
    "monthlyRevenueCents": NSNull(), "monthlyProfitCents": NSNull(), "revenueReviewedAt": NSNull(),
] }

private let us = Locale(identifier: "en_US")
private let denver = TimeZone(identifier: "America/Denver")!

private func card(_ changes: [String: Any]) throws -> ListingPresentation { ListingPresentation(try listing(changes), locale: us) }

/// Briefwell, which has every section, sold as something else.
private func page(_ changes: [String: Any]) throws -> ListingSections {
    ListingSections(try detail("fixed-buyer") { $0.merge(changes) { $1 } }, now: captured, locale: us, timeZone: denver)
}

private func channel(in page: ListingSections) -> ListingSections.Channel? {
    page.sections.lazy.compactMap { if case .channel(let v) = $0 { v } else { nil } }.first
}

@Suite struct AssetTypeTests {
    @Test func theTypesAreTheContracts() throws {
        let contract = try String(contentsOf: repository.appending(path: "server/api/openapi.yaml"), encoding: .utf8)
        let types = try #require(contract.firstMatch(of: /\ \ \ \ AssetType:\n      type: string\n      description: [^\n]*\n      enum: \[([^\]]*)\]/)).1
        #expect(types.split(separator: ", ").map(String.init) == AssetType.all.map(\.rawValue))
        #expect(AssetType.all.map(\.label) == [
            "Web app", "Mobile app", "Browser extension", "API", "Company", "YouTube channel", "Other software",
        ])
        #expect(AssetType.unknown.label == nil && AssetType.label("podcast_network") == "Podcast network")
    }

    /// From a server deployed before types, on cards and on the listing's page.
    @Test func aServerThatDoesNotSayTheTypeStillWorks() throws {
        let old = try listing()
        #expect(old.type == .unknown && old.channel == nil)
        #expect(try card([:]).type == nil && card([:]).metrics.first?.label == "MRR")
        let oldPage = try detail("fixed-buyer")
        #expect(oldPage.type == .unknown && oldPage.channel == nil)
        #expect(try page([:]).header?.type == nil)
        let watched = try APIJSON.decoder().decode(WatchedListing.self, from: Data(summaryJSON(listingA).utf8))
        #expect(watched.listing.type == .unknown)
    }

    @Test func theTypeIsShownUnlessItIsAWebAppOrUnknown() throws {
        #expect(try card(["assetType": "web_app", "channel": NSNull()]).type == nil)
        #expect(try card(["assetType": "hologram"]).type == nil)
        #expect(try card(["assetType": "mobile_app", "channel": NSNull()]).type == "Mobile app")
        #expect(try page(["assetType": "company", "channel": NSNull()]).header?.type == "Company")
        #expect(try page(["assetType": "web_app"]).header?.type == nil)
        // Only the label changes for software.
        #expect(try page(["assetType": "api", "channel": NSNull()]).ids == page([:]).ids)
    }
}

@Suite struct ChannelTests {
    @Test func aCardShowsItsAudienceAndRevenueAndNothingOfSoftware() throws {
        let shown = try card([
            "assetType": "social_channel", "channel": channelJSON(), "revenueVerified": true, "codeScanPassed": true,
            "domainUnverified": true, "ndaRequired": true,
        ])
        #expect(shown.type == "YouTube channel")
        #expect(shown.metrics == [
            .init(label: "Subscribers", value: "128,000"), .init(label: "Monthly views", value: "940,500"),
            .init(label: "Monthly revenue", value: "$2,150"),
        ])
        #expect(shown.badges == [.nda])
        #expect(shown.techStack.isEmpty)
    }

    @Test func aCardSaysWhatTheNDAHidesAsForOtherListings() throws {
        let shown = try card(["assetType": "social_channel", "channel": channelJSON(everythingHidden)])
        #expect(shown.metrics.map(\.label) == ["Subscribers", "Monthly views", "Monthly revenue"])
        #expect(shown.metrics.allSatisfy { $0.value == nil })
    }

    @Test func itsPageHasTheChannelInPlaceOfSaaSTechAndCode() throws {
        let page = try page(["assetType": "social_channel", "channel": channelJSON(), "domainUnverified": true])
        #expect(page.ids.contains("channel"))
        #expect(Set(page.ids).isDisjoint(with: ["saasMetrics", "mrr", "tech", "code"]))
        #expect(page.header?.type == "YouTube channel" && page.header?.badges == [])
        #expect(page.header?.subtitle == "Listed 7 days ago.")
        #expect(page.price?.multiple == nil)
        #expect(page.metrics?.verifiedBy == nil)
        #expect(page.metrics?.figures.dropLast() == [
            .init(label: "Subscribers", value: "128,000", selfReported: true),
            .init(label: "Monthly views", value: "940,500", selfReported: true),
            .init(label: "Monthly revenue", value: "$2,150", selfReported: true),
            .init(label: "Monthly profit", value: "$1,600.50", selfReported: true),
        ])
        for section in page.sections {
            if case .about(let about) = section { #expect(about.title == "About the channel") }
            if case .verification(let checks) = section { #expect(!checks.checks.contains { $0.title == "Revenue verified" }) }
        }
    }

    @Test func theFactsTheReviewAndTheTransfer() throws {
        let shown = try #require(channel(in: page(["assetType": "social_channel", "channel": channelJSON()])))
        #expect(shown.link?.url.absoluteString == "https://www.youtube.com/@quietkitchens")
        #expect(shown.facts.map { "\($0.label): \($0.value)" } == [
            "Niche: Cooking for one", "Monetization: In the YouTube Partner Program", "Active strikes: None", "Brand Account: Yes",
        ])
        #expect(shown.review?.title == "Revenue reviewed by our team on December 10, 2026")
        #expect(shown.review?.explanation.contains("isn't a guarantee") == true)
        #expect(shown.contentNotes == "Music is licensed from Epidemic Sound.")
        for part in ["primary owner of its Brand Account", "7 days", "AdSense account doesn't transfer"] {
            #expect(shown.transfer.contains(part))
        }
        let words = shown.facts.map(\.value) + [shown.review?.title, shown.review?.explanation, shown.transfer].compactMap { $0 }
        #expect(!words.contains { $0.localizedCaseInsensitiveContains("verified") || $0.contains("MRR") })

        let other = try #require(channel(in: page(["assetType": "social_channel", "channel": channelJSON([
            "monetized": false, "brandAccount": false, "activeStrikes": 2, "contentNotes": " ", "revenueReviewedAt": NSNull(),
        ])])))
        #expect(other.facts.dropFirst().map(\.value) == ["Not monetized by YouTube", "2", "No"])
        #expect(other.review == nil && other.contentNotes == nil)
        #expect(other.transfer.hasPrefix("This channel isn't on a Brand Account yet"))
    }

    @Test func whatTheNDAHidesIsLeftOut() throws {
        let page = try page([
            "assetType": "social_channel", "channel": channelJSON(everythingHidden), "category": "education",
            "nda": ["kind": "builtin", "hidden": ["identity", "financials", "traction", "description"], "unlocked": false, "status": "none"],
        ])
        #expect(page.title == "A YouTube channel in education")
        #expect(page.metrics?.figures.map(\.label) == ["Age"])
        let shown = try #require(channel(in: page))
        #expect(shown.link == nil && shown.review == nil && shown.contentNotes == nil && shown.facts.count == 4)
    }

    /// The seller typed the address: it opens only on YouTube.
    @Test(arguments: ["https://youtube.com.evil.test/@a", "http://www.youtube.com/@a", "javascript:alert(1)", ""])
    func anAddressElsewhereIsNotALink(address: String) throws {
        let page = try page(["assetType": "social_channel", "channel": channelJSON(["channelUrl": address])])
        #expect(channel(in: page)?.link == nil)
    }
}

@MainActor
@Suite struct AssetTypeFilterTests {
    private var filter: ListingFilter {
        var filter = ListingFilter(category: "education")
        filter.assetTypes = ["mobile_app", "social_channel"]
        return filter
    }

    @Test func eachTypeIsSentAndHasAChip() {
        #expect(filter.query.filter { $0.name == "assetType" }.map(\.value) == ["mobile_app", "social_channel"])
        #expect(filter.chips == [.category("education"), .assetType("mobile_app"), .assetType("social_channel")])
        #expect(filter.label(for: .assetType("social_channel")) == "YouTube channel")
        #expect(filter.removing(.assetType("mobile_app")).assetTypes == ["social_channel"])
        #expect(filter.cleared().assetTypes.isEmpty)
        #expect(filter.searchName() == "Education · Mobile app · YouTube channel")
    }

    /// Dropping one would turn "podcast networks" into "everything".
    @Test func aSavedSearchKeepsATypeTheAppDoesNotKnow() throws {
        let saved = try APIJSON.decoder().decode(SavedSearchQuery.self, from: Data(#"{"assetType":["podcast_network"]}"#.utf8))
        let opened = ListingFilter(saved: saved)
        #expect(opened.query.contains(URLQueryItem(name: "assetType", value: "podcast_network")))
        #expect(opened.isFiltered && opened.label(for: opened.chips[0]) == "Podcast network")
        #expect(opened.savedSearchQuery == saved)
        #expect(ListingFilter(saved: filter.savedSearchQuery) == filter)
        #expect(ListingFilter().savedSearchQuery.assetType == nil)
    }

    @Test func channelsAreOfferedOnlyWhileTheyCanBeListed() async throws {
        let server = FakeServer()
        let api = ListingsAPI(client: server.session().client, preferredCurrency: nil)
        server["/api/v1/settings"] = .json(#"{"channelListingsEnabled":true}"#)
        #expect(try await api.assetTypes() == AssetType.all)
        server["/api/v1/settings"] = .json(#"{"channelListingsEnabled":false}"#)
        #expect(try await api.assetTypes() == [.webApp, .mobileApp, .browserExtension, .api, .company, .other])
        // A server that can't filter by type would ignore the choice.
        server["/api/v1/settings"] = .json(#"{"supportedCurrencies":["USD"]}"#)
        #expect(try await api.assetTypes().isEmpty)
    }

    @Test func typesAlreadyChosenStayOfferedAndAFailureKeepsTheRest() async {
        struct Offline: Error {}
        var answer: [AssetType]? = [.webApp, .mobileApp]
        let facets = FilterFacets(facets: { ListingFacets(techStacks: []) }, assetTypes: {
            guard let answer else { throw Offline() }
            return answer
        }, count: { _ in 0 })
        #expect(facets.assetTypeOptions(for: ListingFilter()).isEmpty)
        #expect(facets.assetTypeOptions(for: filter) == ["mobile_app", "social_channel"])
        await facets.loadAssetTypes()
        #expect(facets.assetTypeOptions(for: filter) == ["web_app", "mobile_app", "social_channel"])
        answer = nil
        await facets.loadAssetTypes()
        #expect(facets.assetTypes == [.webApp, .mobileApp])
    }
}
