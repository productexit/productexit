import AdminCore
import Foundation
import Testing

struct AdminSectionTests {
    private func sections(_ groups: [(group: AdminGroup, sections: [AdminSection])]) -> [AdminSection] { groups.flatMap(\.sections) }

    @Test func supportSeesOnlyWhatItMayOpen() {
        let visible = AdminSection.visible(to: .support)
        #expect(Set(sections(visible)) == [.listings, .disputes, .messageReports, .reviewReports, .dueDiligence, .boosts, .social])
        #expect(visible.map(\.group) == [.moderation, .people, .billing, .content])
    }

    @Test func adminSeesEverySectionOnce() {
        let all = sections(AdminSection.visible(to: .admin))
        #expect(all.count == 25)
        #expect(Set(all) == Set(AdminSection.allCases))
    }

    @Test func othersSeeNothing() {
        #expect(AdminSection.visible(to: .user).isEmpty)
    }
}

@MainActor
struct PinnedSectionsTests {
    private func defaults() -> UserDefaults { UserDefaults(suiteName: UUID().uuidString)! }

    @Test func pinsAreKept() {
        let defaults = defaults()
        let pins = PinnedSections(defaults: defaults)
        pins.toggle(.audit)
        pins.toggle(.kpis)
        pins.toggle(.audit)
        #expect(PinnedSections(defaults: defaults).sections == [.kpis])
    }

    @Test func ignoresNamesItDoesNotKnow() {
        let defaults = defaults()
        defaults.set(["gone", "kpis"], forKey: PinnedSections.key)
        #expect(PinnedSections(defaults: defaults).sections == [.kpis])
    }

    @Test func hidesPinsTheRoleMayNotOpen() {
        let pins = PinnedSections(defaults: defaults())
        pins.toggle(.kpis)
        pins.toggle(.boosts)
        #expect(pins.visible(to: .support) == [.boosts])
        #expect(pins.visible(to: .admin) == [.kpis, .boosts])
    }
}

struct FilterTests {
    @Test func listingFilterAsksTheServer() {
        let filter = ListingFilter(status: .pendingReview, flagged: true)
        #expect(filter.query(text: "app", cursor: "c").map { "\($0.name)=\($0.value ?? "")" } == ["status=pending_review", "q=app", "flagged=true", "cursor=c"])
        #expect(ListingFilter().query(text: "", cursor: nil).isEmpty)
    }

    /// The chosen days are included whole, in the person's own time zone.
    @Test func auditDaysBecomeInstants() throws {
        var calendar = Calendar(identifier: .gregorian)
        calendar.timeZone = TimeZone(identifier: "America/Denver")!
        let day = try #require(calendar.date(from: DateComponents(year: 2026, month: 12, day: 5, hour: 15)))
        var filter = AuditFilter(actorID: " a ", entity: "user", from: day, to: day)
        filter.action = " "
        #expect(filter.query(cursor: nil, calendar: calendar).map { "\($0.name)=\($0.value ?? "")" } == [
            "limit=50", "actorId=a", "entity=user", "from=2026-12-05T07:00:00Z", "to=2026-12-06T07:00:00Z",
        ])
    }
}
