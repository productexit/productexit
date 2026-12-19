import AdminCore
import Charts
import ProductExitKit
import SwiftUI

/// One boost: the ad, the targeting to paste into Ads Manager, results, tasks and history.
struct BoostDetailView: View {
    let env: AdminEnvironment
    let id: String

    var body: some View {
        LoadedScreen("Boost") { [client = env.client, id] in try await BoostsAPI.detail(client, id: id) } content: { boost, reload in
            BoostContent(env: env, boost: boost, reload: reload)
        }
    }
}

private struct BoostContent: View {
    let env: AdminEnvironment
    let boost: BoostDetail
    let reload: Reload
    @State private var confirmation: Confirmation?
    @State private var sheet: BoostSheet?

    private var summary: Boost { boost.summary }
    private func perform(_ action: BoostAction) async throws { try await BoostsAPI.perform(env.client, id: summary.id, action) }

    var body: some View {
        ScreenScroll {
            // What there is to decide comes first.
            let isDeciding = boost.available().contains(.approve)
            if isDeciding { ad }
            header
            if !boost.copyWarnings.isEmpty { Notice(boost.copyWarnings.joined(separator: "\n"), title: "Check the copy", tone: .warning) }
            if summary.refundFlaggedAt != nil || boost.refundIssuedAt != nil { refund }
            if let meta = boost.meta { MetaCard(boost: boost, meta: meta) }
            ForEach(boost.tasks) { TaskCard(client: env.client, task: $0, canAct: boost.canAct, linksToBoost: false) { confirmation = $0 } }
            if !isDeciding { ad }
            if summary.startsAt != nil { BoostResults(boost: boost) }
            targeting
            SectionCard(title: "History") {
                if boost.history.isEmpty { Secondary("Nothing yet.") }
                ForEach(Array(boost.history.enumerated()), id: \.offset) { _, event in
                    VStack(alignment: .leading, spacing: 2) {
                        Text(event.action).font(.peBody).foregroundStyle(Color.peInk)
                        Secondary("\(event.actorName.isEmpty ? "System" : event.actorName) · \(event.at.moment)")
                        if !event.note.isEmpty { Prose(event.note) }
                    }
                }
            }
            if !boost.canAct { Secondary("Read-only: only admins can act on boosts.") }
        }
        .actionBar(actions)
        .confirmation($confirmation, reload: reload)
        .sheet(item: $sheet) { BoostEditor(sheet: $0, boost: boost, perform: perform, reload: reload) }
    }

    private var header: some View {
        VStack(alignment: .leading, spacing: 10) {
            Text(summary.name).headingStyle(26).foregroundStyle(Color.peInk).accessibilityAddTraits(.isHeader)
            BoostStatusBadge(boost: summary)
            FactList([
                Fact("Listing", "\(summary.name) (\(boost.listingStatus.spaced))", route: .listing(summary.listingId)),
                boost.publicURL.map { Fact("Public page", $0.absoluteString, url: $0) },
                Fact("Seller", summary.sellerName, route: env.isAdmin ? .user(boost.sellerId) : nil),
                Fact("Package", "\(summary.packageName) · \(boost.durationDays) days · at least \(boost.minReach.formatted()) people"),
                Fact("Price", "\(summary.price.short) (media budget \(boost.mediaBudget.short))"),
                Fact("Seller approval", summary.sellerApprovedAt?.moment ?? "Not yet"),
                Fact("Staff approval", summary.staffApprovedAt.map { $0.moment + (boost.staffApprover.isEmpty ? "" : " by \(boost.staffApprover)") } ?? "Not yet"),
                Fact("Runs", summary.startsAt.map { "\($0.day) to \(summary.endsAt?.day ?? "…")" } ?? "Not launched"),
                Fact("Fulfilment", boost.fulfilment == .metaAPI ? "Meta Marketing API" : "By hand in Ads Manager"),
                boost.campaignID.isEmpty ? nil : Fact("Meta campaign id", boost.campaignID, isCode: true, canCopy: true),
                boost.endReason.isEmpty ? nil : Fact("Ended", "\(boost.endedAt.map { "\($0.day): " } ?? "")\(boost.endReasonText)"),
                boost.reviewNote.isEmpty ? nil : Fact("Review note", boost.reviewNote),
                boost.boostAgain.isEmpty ? nil : Fact("Would boost again", boost.boostAgain == "yes" ? "Yes" : "No"),
            ].compactMap { $0 })
        }
        .card()
    }

    private var refund: some View {
        SectionCard(title: "Refund") {
            FactList([
                Fact("Flagged", summary.refundFlaggedAt.map { "\(boost.refundFlagged.formatted()) on \($0.day)" } ?? "None"),
                Fact("Reason", boost.refundReason.spaced.capitalizedFirst),
                Fact("Issued", boost.refundIssuedAt.map { "\(boost.refundIssued.formatted()) on \($0.day)" } ?? "Not yet. Refund it in Stripe; the webhook records it here."),
            ])
        }
    }

    private var ad: some View {
        SectionCard(title: "The ad", detail: "Built only from what a visitor without an NDA sees." + (boost.creative.editedBy.isEmpty ? "" : " \(boost.creative.editedBy.capitalizedFirst) edited the text.")) {
            FactList([
                Fact("Headline", boost.creative.copy.headline, canCopy: true), Fact("Primary text", boost.creative.copy.primaryText, canCopy: true),
                Fact("Description", boost.creative.copy.description, canCopy: true),
            ])
            if boost.creative.changes.contains("Headline") { Secondary("Generated headline: \(boost.creative.generated.headline)") }
            if boost.creative.changes.contains("Primary text") { Secondary("Generated primary text: \(boost.creative.generated.primaryText)") }
            if boost.creative.changes.contains("Description") { Secondary("Generated description: \(boost.creative.generated.description)") }
            ForEach(AdFormat.allCases) { AdPreview(client: env.client, format: $0, path: boost.previewUrls[$0.rawValue], copy: boost.creative.copy) }
        }
    }

    private var targeting: some View {
        let target = boost.targeting
        return SectionCard(
            title: "Targeting for Ads Manager",
            detail: "Objective Traffic, optimised for link clicks, placements automatic, call to action Learn More. Use these exactly; the website URL carries the tags that count visits as paid."
        ) {
            FactList([
                Fact("Campaign, ad set and ad name", target.campaignName, canCopy: true), Fact("Lifetime budget", target.lifetimeBudgetText, canCopy: true),
                Fact("Website URL", target.landingUrl, canCopy: true), Fact("Countries", target.countries.joined(separator: ", "), canCopy: true),
                Fact("Minimum age", target.ageMin.formatted(), canCopy: true), Fact("Interests", target.interests.joined(separator: ", "), canCopy: true),
                Fact("Special ad category", target.specialAdCategory ?? "None"),
            ])
            if !target.removedCountries.isEmpty {
                Notice("Left out because they are sanctioned: \(target.removedCountries.joined(separator: ", ")). Never add them in Ads Manager.", tone: .warning)
            }
        }
    }

    private var actions: [ActionItem] {
        let can = boost.available()
        return BoostActionKind.allCases.filter(can.contains).map(item)
    }

    private func ask(_ title: String, _ message: String, _ button: String, isDestructive: Bool = false, reason: Confirmation.Reason? = nil, _ action: @escaping (String) -> BoostAction) {
        confirmation = Confirmation(title: title, message: message, button: button, isDestructive: isDestructive, reason: reason) { try await perform(action($0.reason)) }
    }

    private func item(_ kind: BoostActionKind) -> ActionItem {
        switch kind {
        case .approve:
            ActionItem("Approve the ad…", "checkmark.circle") {
                ask("Approve the ad for \(summary.name)?", "This approves the version on screen. It runs once the seller has approved it too.", "Approve the ad") { _ in .approve(version: boost.creative.version) }
            }
        case .launch: ActionItem("Mark launched…", "paperplane") { sheet = .launch }
        case .retry:
            ActionItem(summary.status == .rejected ? "Retry with Meta…" : "Retry the launch…", "arrow.clockwise") {
                ask("Try the launch again?", summary.status == .rejected ? "Meta reviews the ad again. This works once, so fix the copy first." : "The launcher tries again within a minute.", "Retry") { _ in .retry }
            }
        case .resume:
            ActionItem("Resume…", "play") {
                ask("Resume the boost for \(summary.name)?", boost.fulfilment == .metaAPI ? "The campaign starts again in Meta within a minute, and the paused time is added back." : "The paused time is added back. Resume the campaign in Ads Manager too.", "Resume") { _ in .resume }
            }
        case .requestChanges:
            ActionItem("Request changes…", "arrow.uturn.backward") {
                ask("Request changes to the ad", "The seller is emailed what you write.", "Send to the seller", reason: .init(label: "What the seller should change", limit: 2000, lines: 4)) { .requestChanges(note: $0) }
            }
        case .editCopy: ActionItem("Edit copy…", "pencil") { sheet = .copy }
        case .enterStats: ActionItem("Enter daily stats…", "chart.bar") { sheet = .stats }
        case .sync:
            ActionItem("Force sync", "arrow.triangle.2.circlepath") {
                ask("Sync with Meta now?", "Fetches the latest figures and status.", "Sync") { _ in .sync }
            }
        case .pause: ActionItem("Pause…", "pause") { sheet = .pause }
        case .end:
            ActionItem("End early…", "stop.circle", isDestructive: true) {
                let message = summary.status == .approved ? "It never ran, so it is cancelled and a full refund is flagged."
                    : boost.fulfilment == .metaAPI ? "It stops now and the unspent media budget is flagged for refund. The campaign is paused in Meta within a minute."
                    : "It stops now and the unspent media budget is flagged for refund. Stop the campaign in Ads Manager too."
                ask("End the boost for \(summary.name) early?", message, "End the boost", isDestructive: true, reason: .init(label: "Note", limit: 500)) { .end(note: $0) }
            }
        case .reject:
            ActionItem("Reject…", "xmark.circle", isDestructive: true) {
                ask("Reject the boost for \(summary.name)?", "The ad won't run, a full refund of \(summary.price.formatted()) is flagged for you to issue in Stripe, and the seller is emailed your reason.",
                    "Reject the boost", isDestructive: true, reason: .init(label: "Reason, sent to the seller", limit: 2000, lines: 4)) { .reject(reason: $0) }
            }
        }
    }
}

private struct MetaCard: View {
    let boost: BoostDetail
    let meta: BoostDetail.Meta

    var body: some View {
        SectionCard(title: "Meta Marketing API") {
            if !meta.configured { Notice("The Meta credentials are not set, so nothing is synced. Set them under Integrations.", tone: .warning) }
            if let gaveUp = meta.gaveUpAt {
                Notice("The launcher gave up after \(meta.attempts) failed attempts (\(gaveUp.moment)). Fix the cause, then retry.", tone: .danger)
            } else if boost.summary.status == .approved {
                Secondary("The launcher builds and starts this campaign within a minute of approval" + (meta.nextAttemptAt.map { "; next attempt \($0.moment)." } ?? "."))
            }
            FactList([
                Fact("Campaign", meta.campaignId, url: URL(string: meta.campaignUrl)), Fact("Ad set", meta.adSetId, url: URL(string: meta.adSetUrl)),
                Fact("Ad", meta.adId, url: URL(string: meta.adUrl)), Fact("Creative", meta.creativeId),
                Fact("Wanted status", (meta.desiredStatus.isEmpty ? "Not set" : meta.desiredStatus.capitalizedFirst) + (meta.isBeingApplied ? " (being applied)" : "")),
                Fact("Status set in Meta", meta.appliedStatus.isEmpty ? "Not set" : meta.appliedStatus.capitalizedFirst),
                Fact("Meta reports", meta.effectiveStatus.spaced.lowercased().capitalizedFirst),
                Fact("Last sync", (boost.lastSyncedAt?.moment ?? "Never") + (meta.statsFrozenAt == nil ? "" : " · figures final")),
            ])
            if !meta.reviewFeedback.isEmpty {
                Notice(meta.reviewFeedback + (meta.canRetry ? "\n\nEdit the copy to meet the policy, then retry (once)." : ""), title: "Meta's review feedback", tone: .danger)
            }
            if !meta.lastError.isEmpty { Notice(meta.lastError, title: "Last error", tone: .warning) }
        }
    }
}

private struct BoostResults: View {
    let boost: BoostDetail
    @State private var selected: Date?

    var body: some View {
        let currency = boost.summary.currency
        SectionCard(title: "Results") {
            ValueRow(label: "People reached", value: boost.reach.formatted())
            Secondary("\(boost.reach >= boost.minReach ? "Met" : "Aiming for") at least \(boost.minReach.formatted())")
            ValueRow(label: "Impressions", value: boost.impressions.formatted())
            ValueRow(label: "Clicks", value: boost.clicks.formatted())
            ValueRow(label: "Ad spend", value: "\(boost.spend.short) of \(boost.mediaBudget.short)")
            if let left = boost.daysLeft { ValueRow(label: "Days left", value: left.formatted()) }
            if let synced = boost.lastSyncedAt { Secondary("Figures from the ad platform, updated \(synced.day).") }
            if !boost.daily.isEmpty {
                Hairline()
                chart
                DisclosureGroup("Every day") {
                    ForEach(boost.daily) { day in
                        VStack(alignment: .leading, spacing: 2) {
                            Text(label(day)).font(.pe(15, .semibold)).foregroundStyle(Color.peInk)
                            Secondary("\(day.clicks.formatted()) clicks · \(day.impressions.formatted()) impressions · \(day.reach.formatted()) reached · \(day.spend(currency).short)")
                        }
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .padding(.vertical, 6)
                        .accessibilityElement(children: .combine)
                    }
                }
                .font(.pe(15, .semibold))
            }
            if let during = boost.during {
                Hairline()
                Text("While it ran").font(.pe(16, .semibold)).foregroundStyle(Color.peInk)
                Secondary("What happened on the listing. Not all of it came from the ad.")
                ValueRow(label: "Listing views from the ad", value: during.paidViews.formatted())
                ValueRow(label: "NDA requests", value: during.ndaRequests.formatted())
                ValueRow(label: "Messages", value: during.messages.formatted())
                ValueRow(label: "New watchers", value: during.watches.formatted())
                ValueRow(label: "Offers", value: during.offers.formatted())
            }
        }
    }

    private func label(_ day: BoostDetail.Day) -> String {
        day.date?.formatted(Date.FormatStyle(timeZone: .gmt).month(.abbreviated).day()) ?? day.day
    }

    /// One series, so one colour and no legend.
    private var chart: some View {
        let shown = selected.flatMap { date in boost.daily.first { $0.date.map { abs($0.timeIntervalSince(date)) <= 43_200 } ?? false } }
        return VStack(alignment: .leading, spacing: 8) {
            Text("Clicks by day").font(.pe(16, .semibold)).foregroundStyle(Color.peInk)
            Text(shown.map { "\(label($0)): \($0.clicks.formatted()) clicks, \($0.spend(boost.summary.currency).short)" } ?? "Touch a bar for its day.")
                .font(.peSmall).foregroundStyle(Color.peTextSecondary)
            Chart(boost.daily) { day in
                if let date = day.date {
                    BarMark(x: .value("Day", date, unit: .day), y: .value("Clicks", day.clicks), width: .ratio(0.6))
                        .clipShape(UnevenRoundedRectangle(topLeadingRadius: 4, topTrailingRadius: 4))
                        .foregroundStyle(Color.brand)
                        .opacity(shown == nil || shown == day ? 1 : 0.4)
                        .accessibilityLabel(label(day))
                        .accessibilityValue("\(day.clicks) clicks")
                }
            }
            .environment(\.timeZone, .gmt)
            .chartXSelection(value: $selected)
            .chartYAxis { AxisMarks(values: .automatic(desiredCount: 3)) { AxisGridLine().foregroundStyle(Color.peBorder); AxisValueLabel().foregroundStyle(Color.peTextMuted) } }
            .chartXAxis { AxisMarks(values: .automatic(desiredCount: 4)) { AxisValueLabel(format: .dateTime.month(.abbreviated).day()).foregroundStyle(Color.peTextMuted) } }
            .frame(height: 160)
        }
    }
}

private enum AdFormat: String, CaseIterable, Identifiable {
    case square, vertical, landscape
    var id: Self { self }
    var title: String {
        switch self {
        case .square: "Square, for feeds (1080 × 1080)"
        case .vertical: "Vertical, for stories and reels (1080 × 1920)"
        case .landscape: "Landscape, for the right column (1200 × 628)"
        }
    }
    var ratio: Double {
        switch self {
        case .square: 1
        case .vertical: 9.0 / 16
        case .landscape: 1200.0 / 628
        }
    }
}

/// One format inside a plain mock of a sponsored post: not Meta's design, just enough to read it as an ad.
private struct AdPreview: View {
    let client: APIClient
    let format: AdFormat
    let path: String?
    let copy: BoostCopy
    @State private var image: UIImage?
    @State private var hasFailed = false

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            Text(format.title).font(.peCaption).foregroundStyle(Color.peTextMuted)
            VStack(alignment: .leading, spacing: 0) {
                VStack(alignment: .leading, spacing: 2) {
                    Text("Product Exit").font(.pe(14, .semibold)).foregroundStyle(Color.peInk)
                    Text("Sponsored · Featured on Product Exit").font(.peCaption).foregroundStyle(Color.peTextMuted)
                    Text(copy.primaryText).font(.peSmall).foregroundStyle(Color.peInk).padding(.top, 6)
                }
                .padding(12)
                ZStack {
                    Color.peInset
                    if let image {
                        Image(uiImage: image).resizable().scaledToFit().accessibilityLabel("\(format.rawValue) ad: \(copy.headline)")
                    } else if hasFailed {
                        Text("The image couldn't be loaded.").font(.peCaption).foregroundStyle(Color.peDanger)
                    } else {
                        Text(path == nil ? "No image yet." : "Loading image…").font(.peCaption).foregroundStyle(Color.peTextMuted)
                    }
                }
                .aspectRatio(format.ratio, contentMode: .fit)
                .frame(maxWidth: format == .vertical ? 224 : .infinity)
                .frame(maxWidth: .infinity)
                VStack(alignment: .leading, spacing: 2) {
                    Text(copy.headline).font(.pe(15, .semibold)).foregroundStyle(Color.peInk)
                    if !copy.description.isEmpty { Text(copy.description).font(.peCaption).foregroundStyle(Color.peTextSecondary) }
                }
                .padding(12)
            }
            .background(Color.peSurface)
            .clipShape(.rect(cornerRadius: 12))
            .overlay { RoundedRectangle(cornerRadius: 12).strokeBorder(Color.peBorder) }
        }
        .task(id: path) {
            guard let path else { return }
            image = nil
            hasFailed = false
            do {
                let data = try await BoostsAPI.creative(client, path: path)
                image = UIImage(data: data)
                hasFailed = image == nil
            } catch is CancellationError {
            } catch {
                hasFailed = true
            }
        }
    }
}
