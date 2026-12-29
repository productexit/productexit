import AdminCore
import Foundation
import ProductExitKit
import Testing

/// Reads everything the app shows from a running development server, to prove it decodes. Skipped unless
/// PE_LIVE_API, PE_LIVE_EMAIL, PE_LIVE_PASSWORD and PE_LIVE_CODE (a current two-factor code) are set. Changes nothing.
@Suite(.enabled(if: ProcessInfo.processInfo.environment["PE_LIVE_API"] != nil))
struct LiveTests {
    private final class MemoryStore: RefreshTokenStore {
        func load() throws -> String? { nil }
        func save(_ token: String) throws {}
        func delete() throws {}
    }

    private func client() async throws -> APIClient {
        let env = ProcessInfo.processInfo.environment
        let config = try APIConfiguration(baseURL: env["PE_LIVE_API"]!)
        let session = AuthSession(configuration: config, store: MemoryStore(), transport: URLSessionTransport())
        if case .mfaRequired(let challenge) = try await session.signIn(email: env["PE_LIVE_EMAIL"]!, password: env["PE_LIVE_PASSWORD"]!) {
            _ = try await session.signIn(challenge, with: .code(env["PE_LIVE_CODE"]!))
        }
        let c = APIClient(configuration: config, session: session, transport: URLSessionTransport())
        return c
    }

    @Test func everyReadDecodes() async throws {
        guard ProcessInfo.processInfo.environment["PE_LIVE_WRITE"] == nil else { return }
        let c = try await client()
        func read<T>(_ name: String, _ work: () async throws -> T) async -> T? {
            do {
                let value = try await work()
                print("read \(name): \((value as? any Collection).map { "\($0.count)" } ?? "ok")")
                return value
            } catch { Issue.record("\(name): \(error)"); return nil }
        }

        let inbox = await read("inbox") { try await InboxAPI.load(c, role: .admin) }
        #expect(inbox?.failed == [] && inbox?.needsTwoFactor == false)
        for item in await read("listings", { try await StaffListingsAPI.page(c, text: "", cursor: nil).items }) ?? [] {
            _ = await read("listing") { try await ListingActionsAPI.detail(c, id: item.id) }
        }
        for item in await read("disputes", { try await DisputesAPI.page(c, status: nil, cursor: nil).items }) ?? [] {
            _ = await read("dispute") { try await DisputesAPI.detail(c, id: item.id) }
        }
        for item in await read("accounts", { try await StaffUsersAPI.page(c, text: "", cursor: nil).items }) ?? [] {
            _ = await read("account") { try await StaffUsersAPI.detail(c, id: item.id) }
            _ = await read("entitlements") { try await EntitlementsAPI.list(c, userID: item.id) }
        }
        for tab in BoostTab.allCases {
            for item in await read("boosts", { try await BoostsAPI.list(c, tab: tab) }) ?? [] { _ = await read("boost") { try await BoostsAPI.detail(c, id: item.id) } }
        }
        for status in ReportStatus.allCases {
            _ = await read("message reports") { try await MessageReportsAPI.list(c, status: status) }
            _ = await read("review reports") { try await ReviewReportsAPI.list(c, status: status) }
        }
        _ = await read("search") { try await AdminSearch.load(c, role: .admin, text: "a").listings }
        _ = await read("staff") { try await StaffUsersAPI.staff(c) }
        _ = await read("proofs") { try await ProofsAPI.list(c, status: nil) }
        for status in [ChannelReviewStatus.pending, .approved, .declined] { _ = await read("channel reviews") { try await ChannelReviewsAPI.list(c, status: status) } }
        _ = await read("leads") { try await ManagedSalesAPI.leads(c, status: nil) }
        _ = await read("due diligence") { try await DueDiligenceAPI.list(c, status: nil) }
        _ = await read("valuation leads") { try await ValuationLeadsAPI.page(c, cursor: nil).items }
        _ = await read("newsletter") { try await NewsletterAPI.overview(c) }
        _ = await read("waitlist") { try await WaitlistAPI.status(c) }
        _ = await read("waitlist csv") { try await WaitlistAPI.csv(c) }
        _ = await read("referrals") { try await ReferralsAPI.flagged(c) }
        _ = await read("rewards") { try await ReferralsAPI.rewardsToPay(c) }
        for window in KPIWindow.allCases { _ = await read("kpis") { try await KPIsAPI.load(c, window: window) } }
        _ = await read("revenue") { try await BillingReportAPI.load(c, boostDays: 30).tasks }
        _ = await read("catalog") { try await CatalogAPI.list(c) }
        _ = await read("social") { try await SocialAPI.list(c, status: nil).posts }
        _ = await read("categories") { try await CategoriesAPI.list(c) }
        _ = await read("stories") { try await StoriesAPI.list(c) }
        _ = await read("templates") { try await EmailsAPI.templates(c).templates }
        _ = await read("deliveries") { try await EmailsAPI.deliveries(c, template: nil) }
        _ = await read("legal") { try await LegalAPI.list(c) }
        _ = await read("threshold") { try await SettingsAPI.identityThreshold(c) }
        _ = await read("channel listings") { try await SettingsAPI.channelListings(c) }
        _ = await read("integrations") { try await IntegrationsAPI.list(c).groups }
        _ = await read("meta ads") { try await IntegrationsAPI.metaAds(c) }
        _ = await read("api keys") { try await APIKeysAPI.list(c) }
        _ = await read("audit") { try await AuditAPI.page(c, filter: AuditFilter(), cursor: nil).items }
    }

    /// Every change the app can make, on a throwaway database only: it wrecks the data. Needs PE_LIVE_WRITE as well, and
    /// the rows its queries look for. A refusal of the *shape* of a request (an unknown or missing field) is the failure
    /// this looks for, so one for the state of the data is only printed.
    @Test func everyChangeIsUnderstood() async throws {
        let env = ProcessInfo.processInfo.environment
        guard env["PE_LIVE_WRITE"] != nil else { return }
        let c = try await client()
        await c.stepUp.setPrompt { (try? await c.confirmStepUp(.code(env["PE_LIVE_CODE_2"] ?? ""))) != nil }
        func act(_ name: String, _ work: () async throws -> Void) async {
            do { try await work(); print("did \(name)") } catch let error as APIError {
                if case .response(let refusal) = error, [402, 403, 404, 409, 422, 503].contains(refusal.status) { print("refused \(name): \(refusal.status) \(refusal.message)") } else { Issue.record("\(name): \(error)") }
            } catch { Issue.record("\(name): \(error)") }
        }
        let users = try await StaffUsersAPI.page(c, text: "", cursor: nil).items
        let marcus = try #require(users.first { $0.email.hasPrefix("marcus") }), me = try #require(users.first { $0.platformRole == .admin })
        let listings = try await StaffListingsAPI.page(c, text: "", cursor: nil).items
        let review = try #require(listings.first { $0.status == .pendingReview }), flagged = try #require(listings.first { $0.openFlags > 0 })
        let live = listings.filter { $0.status == .published && $0.openFlags == 0 }

        await act("approve") { try await ListingActionsAPI.approve(c, ListingActionsAPI.detail(c, id: review.id)) }
        await act("resolve flag") { try await ListingActionsAPI.resolveFlag(c, id: ListingActionsAPI.detail(c, id: flagged.id).openFlags[0].id, .dismissed) }
        for rule in PromotionRule.allCases {
            await act("promote \(rule)") { try await ListingActionsAPI.setPromotion(c, id: live[0].id, PromotionInput(rule: rule, days: 7, lastDay: .now.addingTimeInterval(864_000), note: "n", endsEarlyAccess: true)) }
        }
        await act("end promotion") { try await ListingActionsAPI.endPromotion(c, id: live[0].id) }
        await act("show to everyone") { try await ListingActionsAPI.showToEveryone(c, id: live[0].id) }
        await act("request changes") { try await ListingActionsAPI.requestChanges(c, id: live[0].id, note: "n") }
        await act("remove") { try await ListingActionsAPI.remove(c, id: live[1].id, RemoveListing(reason: "r", notifySeller: true, force: false, platformFault: true)) }
        await act("restore") { try await ListingActionsAPI.restore(c, id: live[1].id) }
        await act("managed terms") { try await ManagedSalesAPI.setTerms(c, listingID: live[2].id, feeBasisPoints: 350, brokerID: me.id) }
        await act("broker view") { _ = try await ManagedSalesAPI.brokerView(c, listingID: live[2].id) }
        await act("clear terms") { try await ManagedSalesAPI.setTerms(c, listingID: live[2].id, feeBasisPoints: nil, brokerID: nil) }
        if let dispute = try await DisputesAPI.page(c, status: .open, cursor: nil).items.first {
            await act("note") { try await DisputesAPI.addNote(c, id: dispute.id, body: "b", visibility: .parties) }
            let documents = try await DisputesAPI.detail(c, id: dispute.id).documents
            if let document = documents.first { await act("document") { _ = try await DisputesAPI.document(c, disputeID: dispute.id, documentID: document.id, party: document.role) } }
            await act("resolve dispute") { try await DisputesAPI.resolve(c, id: dispute.id, outcome: .resume, note: "n") }
        }
        if let report = try await MessageReportsAPI.list(c, status: .open).first { await act("remove message") { try await MessageReportsAPI.resolve(c, id: report.id, .removeMessage) } }
        if let report = try await ReviewReportsAPI.list(c, status: .open).first {
            await act("hide review") { try await ReviewReportsAPI.hide(c, id: report.id, reason: "r") }
            await act("unhide review") { try await ReviewReportsAPI.unhide(c, id: report.id) }
            await act("dismiss review") { try await ReviewReportsAPI.dismiss(c, id: report.id) }
        }
        if let proof = try await ProofsAPI.list(c, status: .pending).first {
            await act("proof document") { _ = try await ProofsAPI.document(c, id: proof.id) }
            await act("verify proof") { try await ProofsAPI.verify(c, id: proof.id, tier: .under50k) }
            await act("reject proof") { try await ProofsAPI.reject(c, id: proof.id, reason: "r") }
        }
        if let review = try await ChannelReviewsAPI.list(c, status: .pending).first {
            if let file = review.files.first { await act("channel file") { _ = try await ChannelReviewsAPI.file(c, reviewID: review.id, fileID: file.id) } }
            await act("approve channel") { try await ChannelReviewsAPI.approve(c, id: review.id) }
            await act("decline channel") { try await ChannelReviewsAPI.decline(c, id: review.id, reason: "r") }
        }
        await act("referral share") { try await StaffUsersAPI.setReferralReward(c, id: marcus.id, basisPoints: 1250) }
        await act("standard share") { try await StaffUsersAPI.setReferralReward(c, id: marcus.id, basisPoints: nil) }
        await act("fee waiver") { try await StaffUsersAPI.setSuccessFeeWaiver(c, id: marcus.id, true) }
        await act("clear suppression") { try await StaffUsersAPI.clearEmailSuppression(c, id: marcus.id) }
        if let request = try await DueDiligenceAPI.list(c, status: .requested).first {
            await act("assign") { try await DueDiligenceAPI.assign(c, id: request.id, assigneeID: me.id) }
            await act("deliver") { try await DueDiligenceAPI.deliver(c, id: request.id, report: ReportFile(name: "r.pdf", data: Data("%PDF-1.4\n%%EOF".utf8))) }
        }
        if let lead = try await ManagedSalesAPI.leads(c, status: nil).first { await act("lead status") { try await ManagedSalesAPI.setStatus(c, id: lead.id, .contacted) } }
        await act("waitlist") { try await WaitlistAPI.setEnabled(c, true) }
        if let referral = try await ReferralsAPI.flagged(c).first { await act("clear referral") { try await ReferralsAPI.clear(c, id: referral.id) }; await act("void referral") { try await ReferralsAPI.void(c, id: referral.id) } }
        if let reward = try await ReferralsAPI.rewardsToPay(c).first {
            await act("tax form") { _ = try await ReferralsAPI.taxForm(c, referrerID: reward.referrerId) }
            await act("pay reward") { try await ReferralsAPI.pay(c, rewardID: reward.id, reference: "PP-1") }
        }
        if let task = try await BillingReportAPI.load(c, boostDays: 7).tasks.first(where: { $0.status == .open }) { await act("task") { try await StaffTasksAPI.complete(c, id: task.id, note: "") } }
        let products = try await CatalogAPI.list(c)
        for product in products { await act("save \(product.key)") { try await CatalogAPI.save(c, key: product.key, ProductDraft(editing: product)) } }
        #expect(try await CatalogAPI.list(c).map(ProductDraft.init) == products.map(ProductDraft.init)) // Saving unchanged changes nothing.
        let pro = try #require(products.first { $0.key == "buyer_pro_monthly" })
        await act("grant") { try await EntitlementsAPI.grant(c, userID: marcus.id, product: pro, listingProductID: nil) }
        if let item = try await EntitlementsAPI.list(c, userID: marcus.id).first { await act("revoke") { try await EntitlementsAPI.revoke(c, id: item.id) } }
        if let boost = try await BoostsAPI.list(c, tab: .toReview).first {
            let detail = try await BoostsAPI.detail(c, id: boost.id)
            for path in detail.previewUrls.values { await act("ad image") { _ = try await BoostsAPI.creative(c, path: path) } }
            let day = try #require(BoostStatsDraft.Day(day: .now, impressions: "10", reach: "9", clicks: "1", spend: "1.50").parsed)
            for (name, action) in [
                ("approve", BoostAction.approve(version: detail.creative.version)),
                ("launch", .launch(startsAt: nil, campaignID: "123456")), ("pause", .pause(reason: .staff, note: "n")), ("resume", .resume), ("stats", .stats([day], lifetimeReach: 9)),
                ("csv", .statsCSV("Day,Reach,Impressions,Link clicks,Amount spent (USD)\n2026-12-18,1,2,1,1.00", lifetimeReach: nil)), ("end", .end(note: "n")),
            ] { await act("boost \(name)") { try await BoostsAPI.perform(c, id: boost.id, action) } }
        }
        if let post = try await SocialAPI.list(c, status: nil).posts.first { await act("social retry") { try await SocialAPI.retry(c, id: post.id) }; await act("social delete") { try await SocialAPI.delete(c, id: post.id) } }
        if let category = try await CategoriesAPI.list(c).first { await act("category") { try await CategoriesAPI.save(c, category: category.category, intro: category.intro + " More.") } }
        if let story = try await StoriesAPI.list(c).first { await act("publish story") { try await StoriesAPI.setPublished(c, id: story.id, true) } }
        var draft = StoryDraft()
        draft.deal = "30000000-0000-4000-8000-000000000024"
        draft.headline = "H"
        await act("draft story") { [draft] in try await StoriesAPI.create(c, draft) }
        if let template = try await EmailsAPI.templates(c).templates.first {
            await act("preview") { _ = try await EmailsAPI.preview(c, key: template.key, subject: template.subject, body: template.body) }
            await act("test email") { _ = try await EmailsAPI.sendTest(c, key: template.key, subject: template.subject, body: template.body) }
            await act("save template") { try await EmailsAPI.save(c, key: template.key, subject: template.subject + "!", body: template.body) }
            await act("reset template") { try await EmailsAPI.reset(c, key: template.key) }
        }
        if let failed = try await EmailsAPI.deliveries(c, template: nil).first(where: { $0.status == .failed }) {
            await act("requeue") { _ = try await EmailsAPI.requeue(c, .one(failed.id)) }
            await act("requeue all") { _ = try await EmailsAPI.requeue(c, .allFailed(template: failed.templateKey)) }
        }
        let cookies = LegalEdit(kind: .cookies, documents: try await LegalAPI.list(c))
        await act("legal draft") { try await LegalAPI.saveDraft(c, cookies) }
        if let saved = LegalEdit(kind: .cookies, documents: try await LegalAPI.list(c)).draft {
            await act("legal publish") { try await LegalAPI.publish(c, id: saved.id) }
            await act("legal discard") { try await LegalAPI.discard(c, id: saved.id) }
        }
        await act("threshold") { try await SettingsAPI.setIdentityThreshold(c, cents: 2_500_000) }
        await act("channel listings") { try await SettingsAPI.setChannelListings(c, enabled: true) }
        let group = try #require(try await IntegrationsAPI.list(c).groups.first)
        var edits = IntegrationEdits(group)
        edits[group.settings[0].key] = "x"
        await act("integrations") { [edits] in try await IntegrationsAPI.save(c, edits) }
        await act("issue key") { try await APIKeysAPI.revoke(c, id: APIKeysAPI.issue(c, name: "n", owner: "o", rateLimit: 5).key.id) }
        await act("role") { try await StaffUsersAPI.setRole(c, id: marcus.id, .support) }
        await act("role back") { try await StaffUsersAPI.setRole(c, id: marcus.id, .user) }
        await act("suspend") { _ = try await StaffUsersAPI.suspend(c, id: marcus.id, reason: "r") }
        await act("reinstate") { _ = try await StaffUsersAPI.reinstate(c, id: marcus.id) }
    }
}
