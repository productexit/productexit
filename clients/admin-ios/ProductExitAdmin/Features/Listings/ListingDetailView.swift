import AdminCore
import ProductExitKit
import SwiftUI

/// One listing as staff see it: stored fields, flags, history, and the controls.
struct ListingDetailView: View {
    let env: AdminEnvironment
    let id: String

    var body: some View {
        LoadedScreen("Listing") { [client = env.client, id] in
            try await ListingActionsAPI.detail(client, id: id)
        } content: { listing, reload in
            ListingDetailContent(env: env, listing: listing, reload: reload)
        }
    }
}

private struct ListingDetailContent: View {
    let env: AdminEnvironment
    let listing: StaffListingDetail
    let reload: Reload
    @State private var confirmation: Confirmation?
    @State private var isPromoting = false
    @State private var isSettingTerms = false

    private var client: APIClient { env.client }

    var body: some View {
        ScreenScroll {
            header
            notes
            if !listing.flags.isEmpty { flags }
            promotion
            SectionCard(title: "Managed sale", detail: "For a listing a Product Exit broker sells. Every broker view is logged.") {
                if listing.canAct { Button("Fee and broker…") { isSettingTerms = true }.buttonStyle(.brand(.outline)) }
                NavigationLink("View as broker", value: AdminRoute.managedListing(listing.id)).buttonStyle(.brand(.outline))
            }
            SectionCard(title: "Listing as stored") {
                FactList([
                    Fact("Category", listing.category),
                    Fact("Website", listing.websiteUrl, url: URL(string: listing.websiteUrl)),
                    Fact("Description", listing.description),
                    Fact("Reason for sale", listing.saleReason),
                    Fact("Verified", listing.verifications.isEmpty ? "Nothing verified" : listing.verifications.joined(separator: ", ")),
                    Fact("Listing id", listing.id, isCode: true, canCopy: true),
                ])
            }
            SectionCard(title: "Offers (\(listing.offers.count))") {
                lines(listing.offers.map { ("\($0.buyerName): \(listing.money($0.amountCents).short)", "\($0.status) · \($0.createdAt.moment)") })
            }
            SectionCard(title: "Deals (\(listing.deals.count))") {
                lines(listing.deals.map { ("#\($0.reference) · \($0.buyerName) · \(listing.money($0.amountCents).short)", "\($0.status.spaced) · \($0.createdAt.moment)") })
            }
            SectionCard(title: "NDA signatures (\(listing.signatures.count))") {
                lines(listing.signatures.map { ($0.signerName, "\($0.status) · \($0.signedAt.moment)") })
            }
            SectionCard(title: "History") {
                lines(listing.history.map { ($0.action, "\($0.actorName) · \($0.createdAt.moment)") }, empty: "No recorded changes.")
                if env.isAdmin {
                    NavigationLink("Search the audit log", value: AdminRoute.audit(AuditFilter(entity: "listing", entityID: listing.id)))
                        .buttonStyle(.brand(.outline))
                }
            }
            if !listing.canAct { Secondary("Support can read listings but only admins can act on them.") }
        }
        .actionBar(listing.availableActions.map(item))
        .confirmation($confirmation, reload: reload)
        .sheet(isPresented: $isPromoting) { PromotionEditor(client: client, listing: listing, reload: reload) }
        .sheet(isPresented: $isSettingTerms) { ManagedTermsEditor(client: client, listingID: listing.id, name: listing.name, reload: reload) }
    }

    private var header: some View {
        VStack(alignment: .leading, spacing: 10) {
            Text(listing.name).headingStyle(26).foregroundStyle(Color.peInk).accessibilityAddTraits(.isHeader)
            if !listing.tagline.isEmpty { Text(listing.tagline).font(.peBody).foregroundStyle(Color.peTextSecondary) }
            FlowLayout {
                ListingStatusBadge(status: listing.status)
                if listing.listingType == .auction { Badge("Auction") }
                if !listing.openFlags.isEmpty { Badge("\(listing.openFlags.count) open flag\(listing.openFlags.count == 1 ? "" : "s")", tone: .orange, systemImage: "flag.fill") }
            }
            FactList([
                Fact(listing.listingType == .auction ? "Starting bid" : "Asking price", listing.price.short),
                Fact("MRR", listing.mrr?.short ?? "Not stated"),
                Fact("Seller", "\(listing.sellerName), joined \(listing.sellerCreatedAt.day)", route: env.isAdmin ? .user(listing.sellerId) : nil),
            ])
        }
        .card()
    }

    @ViewBuilder private var notes: some View {
        if listing.status == .removed, !listing.removalReason.isEmpty {
            Notice(listing.removalReason, title: "Removed \(listing.removedAt?.day ?? "")", tone: .danger)
        }
        if listing.status == .draft, !listing.reviewNote.isEmpty {
            Notice(listing.reviewNote, title: "Changes requested", tone: .warning)
        }
    }

    private var flags: some View {
        SectionCard(title: "Flags (\(listing.openFlags.count) open)") {
            ForEach(listing.flags) { flag in
                if flag != listing.flags.first { Hairline() }
                VStack(alignment: .leading, spacing: 6) {
                    Text(flag.reason.label).font(.pe(16, .semibold)).foregroundStyle(Color.peInk)
                    Secondary("\(flag.origin) · \(flag.createdAt.moment)")
                    if !flag.detail.isEmpty { Prose(flag.detail) }
                    if flag.status != .open {
                        Secondary("\(flag.status.rawValue.capitalized) \(flag.resolvedAt?.moment ?? "")")
                    } else if listing.canAct {
                        HStack(alignment: .top, spacing: 12) {
                            ActionButton("Dismiss", reload: reload) { try await ListingActionsAPI.resolveFlag(client, id: flag.id, .dismissed) }
                            ActionButton("Mark actioned", reload: reload) { try await ListingActionsAPI.resolveFlag(client, id: flag.id, .actioned) }
                        }
                    }
                }
            }
        }
    }

    private var promotion: some View {
        SectionCard(title: "Featured promotion", detail: "Shows once the listing is published and public. Deals opened while it runs carry no success fee.") {
            if let promotion = listing.promotion {
                if promotion.active {
                    Notice(promotion.note, title: "Featured and success fee waived \(promotion.until)", tone: .good)
                    Secondary("Set by \(promotion.createdByName) on \(promotion.createdAt.day)")
                } else {
                    Secondary("Last promotion ended \(promotion.endedAt?.day ?? promotion.lastDay ?? promotion.createdAt.day) (\(promotion.endedWhy))")
                }
            }
            if listing.isInEarlyAccess(), let publicAt = listing.publicAt {
                Secondary("In early access until \(publicAt.day). It joins the featured strip once public.")
                if listing.canAct {
                    Button("End early access now") {
                        confirmation = Confirmation(
                            title: "End early access for \(listing.name)?", message: "Everyone can see it at once, not only Pro buyers.",
                            button: "Show to everyone"
                        ) { _ in try await ListingActionsAPI.showToEveryone(client, id: listing.id) }
                    }
                    .buttonStyle(.brand(.outline))
                }
            }
            if listing.canPromote {
                Button(listing.promotion?.active == true ? "Replace promotion…" : "Feature this listing…") { isPromoting = true }
                    .buttonStyle(.brand(.outline))
            }
            if listing.canAct, listing.promotion?.active == true {
                Button("End promotion") {
                    confirmation = Confirmation(
                        title: "End the promotion of \(listing.name)?",
                        message: "It leaves the featured strip, and deals opened from now on carry the success fee. Open deals keep the fee they have.",
                        button: "End promotion", isDestructive: true
                    ) { _ in try await ListingActionsAPI.endPromotion(client, id: listing.id) }
                }
                .buttonStyle(.brand(.danger))
            }
        }
    }

    @ViewBuilder private func lines(_ rows: [(String, String)], empty: String = "None.") -> some View {
        if rows.isEmpty { Secondary(empty) }
        ForEach(Array(rows.enumerated()), id: \.offset) { _, row in
            VStack(alignment: .leading, spacing: 2) {
                Text(row.0).font(.peBody).foregroundStyle(Color.peInk)
                Secondary(row.1)
            }
            .accessibilityElement(children: .combine)
        }
    }

    private func item(_ action: ListingAction) -> ActionItem {
        switch action {
        case .approve:
            ActionItem("Approve and publish", "checkmark.circle") {
                confirmation = Confirmation(
                    title: "Publish \(listing.name)?", message: "It goes live on the marketplace, and the seller is told.", button: "Approve and publish"
                ) { _ in try await ListingActionsAPI.approve(client, listing) }
            }
        case .requestChanges:
            ActionItem("Request changes…", "arrow.uturn.backward") {
                confirmation = Confirmation(
                    title: "Request changes to \(listing.name)", message: "It goes back to draft, and the seller is emailed what you write.",
                    button: "Send back to draft", reason: .init(label: "What should the seller change?", limit: 2000, lines: 5)
                ) { try await ListingActionsAPI.requestChanges(client, id: listing.id, note: $0.reason) }
            }
        case .remove:
            ActionItem("Remove from marketplace…", "trash", isDestructive: true) {
                var options = [
                    Confirmation.Option(id: "notify", label: "Email the seller the reason", isOn: true),
                    Confirmation.Option(id: "fault", label: "This is our fault. Flag any paid listing plan for a refund."),
                ]
                if listing.status == .underOffer {
                    options.append(.init(id: "force", label: "This listing is under offer. Removing it cancels a deal that is still waiting for signatures.", isRequired: true))
                }
                confirmation = Confirmation(
                    title: "Remove \(listing.name)",
                    message: "Pending offers are declined and their buyers emailed. The listing disappears from the marketplace at once.",
                    button: "Remove listing", isDestructive: true, reason: .init(label: "Reason", limit: 2000, lines: 4), options: options
                ) {
                    try await ListingActionsAPI.remove(client, id: listing.id, RemoveListing(
                        reason: $0.reason, notifySeller: $0.isOn("notify"), force: $0.isOn("force"), platformFault: $0.isOn("fault")
                    ))
                }
            }
        case .restore:
            ActionItem("Restore to draft", "arrow.uturn.up") {
                confirmation = Confirmation(
                    title: "Restore \(listing.name)?", message: "It goes back to the seller as a draft. It isn't live until they publish it again.", button: "Restore to draft"
                ) { _ in try await ListingActionsAPI.restore(client, id: listing.id) }
            }
        }
    }
}

extension String {
    /// "awaiting_funding" as "awaiting funding".
    var spaced: String { replacingOccurrences(of: "_", with: " ") }
}
