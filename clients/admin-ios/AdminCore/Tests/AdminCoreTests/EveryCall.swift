import AdminCore
import Foundation
import ProductExitKit

/// Makes every call the app can make, against a server that only listens.
enum EveryCall {
    static let id = "3f2a8b1c-0000-4000-8000-0000000000bb"

    static func record() async throws -> Set<String> {
        let api = FakeAPI()
        let c = api.client
        // Answers are empty, so reads fail to decode. Only what was asked matters.
        func call(_ work: () async throws -> Void) async { try? await work() }
        let listing: StaffListingDetail = try decode("""
        {"id":"\(id)","name":"","sellerId":"","sellerName":"","status":"draft","listingType":"auction","askingPriceCents":1,"currency":"USD","publishedAt":null,"submittedAt":null,
         "createdAt":"2026-12-01T10:00:00Z","verifications":[],"publicAt":null,"promotion":null,"tagline":"","description":"","category":"","websiteUrl":"","saleReason":"","mrrCents":null,
         "removedAt":null,"removalReason":"","reviewNote":"","sellerCreatedAt":"2026-12-01T10:00:00Z","canAct":true,"flags":[],"offers":[],"deals":[],"signatures":[],"history":[]}
        """)
        let product: BillingProduct = try decode(#"{"key":"k","name":"N","description":"","kind":"one_time","amountCents":1,"currency":"usd","interval":"","active":true,"synced":true,"metadata":{}}"#)
        let group: IntegrationGroup = try decode(#"{"id":"g","label":"","help":"","settings":[]}"#)

        await call { _ = try await c.get(StaffQueues.path, as: StaffQueues.self) }
        await call { _ = try await InboxAPI.load(c, role: .admin) }
        await call { _ = try await StaffListingsAPI.page(c, text: "", cursor: nil) }
        await call { _ = try await ListingActionsAPI.detail(c, id: id) }
        await call { try await ListingActionsAPI.approve(c, listing) }
        await call { try await ListingActionsAPI.requestChanges(c, id: id, note: "") }
        await call { try await ListingActionsAPI.remove(c, id: id, RemoveListing(reason: "", notifySeller: true, force: false, platformFault: false)) }
        await call { try await ListingActionsAPI.restore(c, id: id) }
        await call { try await ListingActionsAPI.setPromotion(c, id: id, PromotionInput(rule: .untilSold, days: 0, lastDay: .now, note: "", endsEarlyAccess: false)) }
        await call { try await ListingActionsAPI.endPromotion(c, id: id) }
        await call { try await ListingActionsAPI.showToEveryone(c, id: id) }
        await call { try await ListingActionsAPI.resolveFlag(c, id: id, .dismissed) }
        await call { _ = try await DisputesAPI.page(c, status: .open, cursor: nil) }
        await call { _ = try await DisputesAPI.detail(c, id: id) }
        await call { try await DisputesAPI.addNote(c, id: id, body: "", visibility: .internal) }
        await call { try await DisputesAPI.resolve(c, id: id, outcome: .resume, note: "") }
        await call { _ = try await DisputesAPI.document(c, disputeID: id, documentID: id, party: "buyer") }
        await call { _ = try await MessageReportsAPI.list(c, status: .open) }
        await call { try await MessageReportsAPI.resolve(c, id: id, .dismiss) }
        await call { _ = try await ReviewReportsAPI.list(c, status: .open) }
        await call { try await ReviewReportsAPI.dismiss(c, id: id) }
        await call { try await ReviewReportsAPI.hide(c, id: id, reason: "") }
        await call { try await ReviewReportsAPI.unhide(c, id: id) }
        await call { _ = try await ProofsAPI.list(c, status: nil) }
        await call { _ = try await ProofsAPI.document(c, id: id) }
        await call { try await ProofsAPI.verify(c, id: id, tier: .over1m) }
        await call { _ = try await ChannelReviewsAPI.list(c, status: .pending) }
        await call { _ = try await ChannelReviewsAPI.file(c, reviewID: id, fileID: id) }
        await call { try await ChannelReviewsAPI.approve(c, id: id) }
        await call { _ = try await StaffUsersAPI.page(c, text: "", cursor: nil) }
        await call { _ = try await StaffUsersAPI.detail(c, id: id) }
        await call { try await StaffUsersAPI.setRole(c, id: id, .user) }
        await call { _ = try await StaffUsersAPI.suspend(c, id: id, reason: "") }
        await call { _ = try await StaffUsersAPI.reinstate(c, id: id) }
        await call { try await StaffUsersAPI.clearEmailSuppression(c, id: id) }
        await call { try await StaffUsersAPI.setReferralReward(c, id: id, basisPoints: nil) }
        await call { try await StaffUsersAPI.setSuccessFeeWaiver(c, id: id, true) }
        await call { _ = try await ManagedSalesAPI.leads(c, status: nil) }
        await call { try await ManagedSalesAPI.setStatus(c, id: id, .won) }
        await call { try await ManagedSalesAPI.setTerms(c, listingID: id, feeBasisPoints: nil, brokerID: nil) }
        await call { _ = try await ManagedSalesAPI.brokerView(c, listingID: id) }
        await call { _ = try await DueDiligenceAPI.list(c, status: nil) }
        await call { try await DueDiligenceAPI.assign(c, id: id, assigneeID: id) }
        await call { _ = try await ValuationLeadsAPI.page(c, cursor: nil) }
        await call { _ = try await NewsletterAPI.overview(c) }
        await call { _ = try await WeeklyEmailsAPI.overview(c) }
        await call { try await WeeklyEmailsAPI.setSchedule(c, .digest, enabled: true, weekday: 1, hour: 9) }
        await call { try await WeeklyEmailsAPI.queue(c, .digest, at: .now) }
        await call { _ = try await WeeklyEmailsAPI.sendTest(c, .digest) }
        await call { try await WeeklyEmailsAPI.cancel(c, id: id) }
        await call { _ = try await WaitlistAPI.status(c) }
        await call { try await WaitlistAPI.setEnabled(c, true) }
        await call { _ = try await WaitlistAPI.csv(c) }
        await call { _ = try await ReferralsAPI.flagged(c) }
        await call { _ = try await ReferralsAPI.rewardsToPay(c) }
        await call { try await ReferralsAPI.clear(c, id: id) }
        await call { try await ReferralsAPI.void(c, id: id) }
        await call { try await ReferralsAPI.pay(c, rewardID: id, reference: "") }
        await call { _ = try await ReferralsAPI.taxForm(c, referrerID: id) }
        await call { _ = try await KPIsAPI.load(c, window: .week) }
        await call { _ = try await BillingReportAPI.load(c, boostDays: 30) }
        await call { try await StaffTasksAPI.complete(c, id: id, note: "") }
        await call { _ = try await CatalogAPI.list(c) }
        await call { try await CatalogAPI.save(c, key: id, ProductDraft(editing: product)) }
        await call { _ = try await EntitlementsAPI.list(c, userID: id) }
        await call { try await EntitlementsAPI.grant(c, userID: id, product: product, listingProductID: nil) }
        await call { try await EntitlementsAPI.revoke(c, id: id) }
        await call { _ = try await BoostsAPI.list(c, tab: .done) }
        await call { _ = try await BoostsAPI.detail(c, id: id) }
        await call { _ = try await BoostsAPI.creative(c, path: "/api/v1/admin/boosts/\(id)/creatives/\(id)") }
        for action in [
            BoostAction.approve(version: 1), .requestChanges(note: ""), .editCopy(headline: "", primaryText: ""), .reject(reason: ""), .launch(startsAt: nil, campaignID: ""),
            .stats([], lifetimeReach: nil), .statsCSV("", lifetimeReach: nil), .pause(reason: .staff, note: ""), .resume, .end(note: ""), .sync, .retry,
        ] { await call { try await BoostsAPI.perform(c, id: id, action) } }
        await call { _ = try await SocialAPI.list(c, status: nil) }
        await call { try await SocialAPI.retry(c, id: id) }
        await call { try await SocialAPI.delete(c, id: id) }
        await call { try await CategoriesAPI.save(c, category: id, intro: "x") }
        await call { _ = try await StoriesAPI.list(c) }
        var story = StoryDraft()
        story.deal = id
        story.headline = "H"
        await call { [story] in try await StoriesAPI.create(c, story) }
        await call { try await StoriesAPI.setPublished(c, id: id, true) }
        await call { _ = try await EmailsAPI.templates(c) }
        await call { try await EmailsAPI.save(c, key: id, subject: "", body: "") }
        await call { try await EmailsAPI.reset(c, key: id) }
        await call { _ = try await EmailsAPI.preview(c, key: id, subject: "", body: "") }
        await call { _ = try await EmailsAPI.sendTest(c, key: id, subject: "", body: "") }
        await call { _ = try await EmailsAPI.deliveries(c, template: nil) }
        await call { _ = try await EmailsAPI.requeue(c, .one(id)) }
        await call { _ = try await LegalAPI.list(c) }
        await call { try await LegalAPI.saveDraft(c, LegalEdit(kind: .terms, documents: [])) }
        await call { try await LegalAPI.publish(c, id: id) }
        await call { try await LegalAPI.discard(c, id: id) }
        await call { _ = try await SettingsAPI.identityThreshold(c) }
        await call { try await SettingsAPI.setIdentityThreshold(c, cents: 0) }
        await call { _ = try await SettingsAPI.channelListings(c) }
        await call { try await SettingsAPI.setChannelListings(c, enabled: true) }
        await call { _ = try await IntegrationsAPI.list(c) }
        await call { try await IntegrationsAPI.save(c, IntegrationEdits(group)) }
        await call { _ = try await IntegrationsAPI.metaAds(c) }
        await call { _ = try await APIKeysAPI.list(c) }
        await call { _ = try await APIKeysAPI.issue(c, name: "", owner: "", rateLimit: 1) }
        await call { try await APIKeysAPI.revoke(c, id: id) }
        await call { _ = try await AuditAPI.page(c, filter: AuditFilter(), cursor: nil) }
        return Set(api.sent.map { "\($0.method) /api/v1\($0.path.replacingOccurrences(of: id, with: "{}").replacingOccurrences(of: "/\(WeeklyEmailKind.digest.rawValue)/", with: "/{}/"))" })
    }
}
