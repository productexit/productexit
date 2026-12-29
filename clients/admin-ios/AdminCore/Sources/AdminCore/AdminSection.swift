import ProductExitKit

/// The web portal's groups, in its order.
public enum AdminGroup: CaseIterable, Identifiable, Sendable {
    case overview, moderation, people, billing, content, platform

    public var id: Self { self }

    public var title: String {
        switch self {
        case .overview: "Overview"
        case .moderation: "Moderation"
        case .people: "People"
        case .billing: "Billing"
        case .content: "Content"
        case .platform: "Platform"
        }
    }

    public var sections: [AdminSection] {
        switch self {
        case .overview: [.kpis]
        case .moderation: [.listings, .disputes, .messageReports, .reviewReports, .proofOfFunds, .channelReviews]
        case .people: [.accounts, .managedSales, .dueDiligence, .valuationLeads, .newsletter, .waitlist, .referrals]
        case .billing: [.revenue, .catalog, .boosts]
        case .content: [.emails, .legal, .successStories, .categories, .social]
        case .platform: [.settings, .integrations, .apiKeys, .audit]
        }
    }
}

/// A section of the admin portal, with the names and hints of the web's `features/admin/nav.ts`.
public enum AdminSection: String, CaseIterable, Identifiable, Sendable {
    case kpis
    case listings, disputes, messageReports, reviewReports, proofOfFunds, channelReviews
    case accounts, managedSales, dueDiligence, valuationLeads, newsletter, waitlist, referrals
    case revenue, catalog, boosts
    case emails, legal, successStories, categories, social
    case settings, integrations, apiKeys, audit

    public var id: Self { self }

    private var info: (title: String, hint: String, image: String, isAdminOnly: Bool) {
        switch self {
        case .kpis: ("KPIs", "Signups, GMV, revenue, queues", "chart.bar", true)
        case .listings: ("Listings", "Review, flag, take down", "storefront", false)
        case .disputes: ("Disputes", "Issues raised on deals", "exclamationmark.bubble", false)
        case .messageReports: ("Message reports", "Reported messages", "envelope.badge", false)
        case .reviewReports: ("Review reports", "Reported reviews", "star.bubble", false)
        case .proofOfFunds: ("Proof of funds", "Check buyer statements", "banknote", true)
        case .channelReviews: ("Channel revenue reviews", "Check sellers' revenue exports", "play.rectangle", true)
        case .accounts: ("Accounts", "Look up, suspend, grant roles", "person.2", true)
        case .managedSales: ("Managed sale inquiries", "Seller enquiries, fees and brokers", "briefcase", true)
        case .dueDiligence: ("Assisted due diligence", "Reviewer assignments", "doc.text.magnifyingglass", false)
        case .valuationLeads: ("Valuation leads", "Calculator sign-ups", "function", true)
        case .newsletter: ("Weekly emails", "Digest and seller reports: times, tests and signups", "newspaper", true)
        case .waitlist: ("Waitlist", "Launch mode and signups", "hourglass", true)
        case .referrals: ("Referrals", "Flagged referrals and payouts", "person.line.dotted.person", true)
        case .revenue: ("Revenue", "Purchases, refunds, review calls", "dollarsign.circle", true)
        case .catalog: ("Catalog and entitlements", "Plans, prices, grants", "tag", true)
        case .boosts: ("Boosts", "Review, launch and report paid ads", "megaphone", false)
        case .emails: ("Email", "Templates and deliveries", "envelope", true)
        case .legal: ("Legal documents", "Terms, privacy, fees", "doc.plaintext", true)
        case .successStories: ("Success stories", "Write up consented sales", "quote.bubble", true)
        case .categories: ("Category pages", "Landing-page intros", "square.grid.2x2", true)
        case .social: ("Social posts", "New listings on Facebook and X", "bubble.left.and.bubble.right", false)
        case .settings: ("Settings", "Identity checks, channel listings", "gearshape", true)
        case .integrations: ("Integrations", "Stripe, Checkr, Escrow.com, Turnstile, email", "puzzlepiece.extension", true)
        case .apiKeys: ("API keys", "Partner access to listings", "key", true)
        case .audit: ("Audit log", "Money, roles, and other changes", "list.bullet.rectangle", true)
        }
    }

    public var title: String { info.title }
    /// One line on what you do there.
    public var hint: String { info.hint }
    public var systemImage: String { info.image }
    public var isAdminOnly: Bool { info.isAdminOnly }

    /// The queue whose count is this section's badge.
    public var queue: StaffQueue? {
        switch self {
        case .listings: .pendingReview
        case .disputes: .openDisputes
        case .messageReports: .openReports
        case .reviewReports: .openReviewReports
        case .boosts: .boostsToReview
        default: nil
        }
    }

    /// The server decides; this only keeps dead ends out of the menus.
    public func isVisible(to role: PlatformRole) -> Bool { role == .admin || (role == .support && !isAdminOnly) }

    /// What this person may open. Empty groups are dropped.
    public static func visible(to role: PlatformRole) -> [(group: AdminGroup, sections: [AdminSection])] {
        AdminGroup.allCases
            .map { (group: $0, sections: $0.sections.filter { $0.isVisible(to: role) }) }
            .filter { !$0.sections.isEmpty }
    }
}
