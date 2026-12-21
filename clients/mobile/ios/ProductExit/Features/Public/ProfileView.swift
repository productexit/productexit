import MarketplaceCore
import ProductExitKit
import SwiftUI

/// Someone's public profile: who they are, their track record and reviews, and what they look for as a buyer. Open it
/// through `ProfileRoute`, which gives each signed-in person fresh state.
struct ProfileView: View {
    @State private var model: PublicProfileModel
    /// What they are writing in reply to, or to report, a review.
    @State private var drafts: [PublicProfileModel.AnswerKey: String] = [:]
    @Environment(\.openURL) private var openURL
    @Environment(\.apiBaseURL) private var site
    @State private var isAddressCopied = false
    @State private var profileAddress: URL?

    init(session: SessionModel, userID: String) {
        _model = State(initialValue: PublicProfileModel(session: session, userID: userID))
    }

    var body: some View {
        content
            .background(Color.pePage.ignoresSafeArea())
            .font(.peBody)
            .navigationTitle(model.profile?.name ?? "Profile")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                if let profile = model.profile, !model.isMine {
                    ToolbarItem(placement: .topBarTrailing) {
                        switch model.blocks {
                        case .notNeeded, .known:
                            BlockAction(
                                userID: profile.id, name: profile.name, isBlocked: model.isBlockedByMe, report: report,
                                reportNeedsAccount: false
                            ) { model.blockChanged($0) }
                        case .loading, .failed:
                            // Block or Unblock waits until it is known which; reporting doesn't.
                            Button("Report", systemImage: "flag", action: report)
                                .labelStyle(.iconOnly)
                                .frame(minWidth: 44, minHeight: 44)
                                .accessibilityLabel("Report \(profile.name)")
                        }
                    }
                }
            }
            .asksBeforeLeaving(drafts.values.contains { !$0.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty })
            .alert("Email support", isPresented: $isAddressCopied) {
                Button("Copy the address") { UIPasteboard.general.string = Help.supportEmail }
                Button("OK", role: .cancel) {}
            } message: {
                Text("There's no mail app on this device, so we copied the address: \(Help.supportEmail). Email it the profile's address, \(profileAddress?.absoluteString ?? ""), and say what's wrong.")
            }
            .task { await model.loadIfNeeded() }
    }

    @ViewBuilder
    private var content: some View {
        switch model.state {
        case .loading:
            ProgressView("Loading").frame(maxWidth: .infinity, maxHeight: .infinity)
        case .notFound:
            MessageView(title: "Profile not found", message: "This account may have been removed.", systemImage: "person.crop.circle.badge.questionmark")
        case .failed(let message):
            MessageView(title: "We couldn't load this profile", message: message, systemImage: "exclamationmark.triangle") {
                await model.load()
            }
        case .loaded(let profile):
            ScrollView {
                VStack(alignment: .leading, spacing: 28) {
                    if let error = model.reloadError { NoticeView(text: error) }
                    header(profile)
                    if case .failed(let message) = model.blocks {
                        VStack(alignment: .leading, spacing: 0) {
                            NoticeView(text: message)
                            LinkButton("Try again") { Task { await model.retryBlocks() } }
                        }
                    }
                    HeadedSection("About me") {
                        Text(profile.about.isEmpty ? "No bio yet." : profile.about)
                            .foregroundStyle(profile.about.isEmpty ? Color.peTextSecondary : .peInk)
                            .fixedSize(horizontal: false, vertical: true)
                    }
                    TrackRecordSection(model: model, profile: profile, drafts: $drafts)
                    if let buyer = profile.buyer { BuyerSection(buyer: buyer) }
                    if !profile.expertise.isEmpty {
                        HeadedSection("My expertise") {
                            FlowLayout(spacing: 8) { ForEach(profile.expertise, id: \.self) { Tag($0) } }
                        }
                    }
                    if model.isMine {
                        Text("This is how other people see your profile. Change it in Account.")
                            .font(.peSmall)
                            .foregroundStyle(Color.peTextSecondary)
                    }
                }
                .frame(maxWidth: 680, alignment: .leading)
                .padding(20)
                .frame(maxWidth: .infinity)
            }
            .refreshable { await model.load() }
        }
    }

    private func header(_ profile: PublicProfile) -> some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack(spacing: 16) {
                ProfileAvatar(name: profile.name, photo: profile.avatarUrl, size: 72)
                VStack(alignment: .leading, spacing: 4) {
                    Text(profile.name).displayStyle(28).foregroundStyle(Color.peInk).accessibilityAddTraits(.isHeader)
                    Text(profile.subtitle()).font(.peSmall).foregroundStyle(Color.peTextSecondary)
                }
                .fixedSize(horizontal: false, vertical: true)
            }
            if profile.identityVerified { Label("Identity verified with Stripe Identity.", systemImage: "checkmark.shield") }
            if profile.backgroundClear { Label("Background check clear with Checkr.", systemImage: "checkmark.seal") }
        }
        .labelStyle(VerifiedLabelStyle())
    }

    /// Reporting a person goes to support by email: there is no form for it yet. Blocking is separate.
    private func report() {
        guard let profile = model.profile else { return }
        let page = site.appending(path: "u/\(profile.id)")
        profileAddress = page
        var mail = URLComponents()
        mail.scheme = "mailto"
        mail.path = Help.supportEmail
        mail.queryItems = [
            URLQueryItem(name: "subject", value: "Report a profile"),
            URLQueryItem(name: "body", value: "I'd like to report this profile: \(page.absoluteString)\n\nWhat's wrong:\n"),
        ]
        guard let url = mail.url else { return }
        openURL(url) { isOpened in
            guard !isOpened else { return }
            UIPasteboard.general.string = Help.supportEmail
            isAddressCopied = true
            announce("Address copied")
        }
    }
}

/// A heading over what it introduces.
private struct HeadedSection<Content: View>: View {
    let title: String
    @ViewBuilder let content: Content

    init(_ title: String, @ViewBuilder content: () -> Content) {
        self.title = title
        self.content = content()
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            Text(title).headingStyle(20).foregroundStyle(Color.peInk).accessibilityAddTraits(.isHeader)
            content
        }
    }
}

private struct VerifiedLabelStyle: LabelStyle {
    func makeBody(configuration: Configuration) -> some View {
        HStack(alignment: .firstTextBaseline, spacing: 8) {
            configuration.icon.foregroundStyle(Color.peSuccess).accessibilityHidden(true)
            configuration.title.font(.peSmall).foregroundStyle(Color.peSuccess)
        }
    }
}

private struct TrackRecordSection: View {
    let model: PublicProfileModel
    let profile: PublicProfile
    @Binding var drafts: [PublicProfileModel.AnswerKey: String]
    @AccessibilityFocusState private var focusedReview: String?

    var body: some View {
        HeadedSection("Track record on Product Exit") {
            VStack(alignment: .leading, spacing: 14) {
                PublicFact("Deals as seller", "\(profile.track.dealsAsSeller)")
                PublicFact("Deals as buyer", "\(profile.track.dealsAsBuyer)")
                PublicFact("Deal volume", profile.track.volume)
                HStack(alignment: .firstTextBaseline, spacing: 8) {
                    PublicFact("Rating", profile.track.rating())
                    if let stars = profile.track.stars, let label = profile.track.starsLabel {
                        ReviewStars(value: stars, label: label)
                    }
                }
                .accessibilityElement(children: .combine)
                PublicFact("First reply to inquiries", profile.track.responseTime)
                if profile.buyer?.proofOfFunds == true { PublicFact("Funds", "Proof of funds verified") }
            }
            .card()
            if !profile.track.recentDeals.isEmpty {
                Text("Completed deals").font(.pe(17, .semibold)).accessibilityAddTraits(.isHeader).padding(.top, 8)
                ForEach(Array(profile.track.recentDeals.enumerated()), id: \.offset) { _, deal in
                    Text("\(deal.line) · \(deal.completedAt.formatted(date: .abbreviated, time: .omitted))")
                        .foregroundStyle(Color.peInk)
                        .fixedSize(horizontal: false, vertical: true)
                }
            }
            Text("Reviews").font(.pe(17, .semibold)).accessibilityAddTraits(.isHeader).padding(.top, 8)
            if model.reviews.isEmpty {
                Text("No reviews yet. Both sides review each other after a deal completes.").foregroundStyle(Color.peTextSecondary)
            }
            LazyVStack(spacing: 12) {
                ForEach(model.reviews) { review in
                    ReviewCard(review: review, model: model, drafts: $drafts)
                        .accessibilityFocused($focusedReview, equals: review.id)
                }
            }
            if let error = model.moreError { NoticeView(text: error) }
            if model.hasMoreReviews {
                SubmitButton(title: "Show more reviews", isWorking: model.isLoadingMore) { more() }
            }
        }
    }

    private func more() {
        let shown = model.reviews.count
        Task {
            await model.loadMoreReviews()
            // The button may have gone: VoiceOver goes on to the first new review.
            if model.reviews.count > shown { focusedReview = model.reviews[shown].id } else { announce(model.moreError) }
        }
    }
}

private struct BuyerSection: View {
    let buyer: PublicBuyer

    var body: some View {
        HeadedSection("Buyer") {
            VStack(alignment: .leading, spacing: 10) {
                if !buyer.kindLine.isEmpty { Text(buyer.kindLine).foregroundStyle(Color.peInk) }
                if !buyer.about.isEmpty { Text(buyer.about).foregroundStyle(Color.peInk).fixedSize(horizontal: false, vertical: true) }
                if let budget = buyer.budget() { Text(budget).foregroundStyle(Color.peInk) }
                if !buyer.categoryLabels.isEmpty {
                    FlowLayout(spacing: 8) { ForEach(buyer.categoryLabels, id: \.self) { Tag($0) } }
                        .accessibilityElement(children: .combine)
                        .accessibilityLabel("Categories they buy: \(buyer.categoryLabels.joined(separator: ", "))")
                }
                if let models = buyer.businessModelsText { Text(models).font(.peSmall).foregroundStyle(Color.peTextSecondary) }
                if let proof = buyer.proofText { Text(proof).font(.pe(14, .semibold)).foregroundStyle(Color.peSuccess) }
                if !buyer.links.isEmpty {
                    HStack(spacing: 20) {
                        ForEach(buyer.links, id: \.label) { link in
                            Link(destination: link.url) {
                                Text(link.label).font(.pe(16, .semibold)).foregroundStyle(Color.brand).frame(minHeight: 44)
                            }
                            .accessibilityHint("Opens in Safari")
                        }
                    }
                }
            }
        }
    }
}
