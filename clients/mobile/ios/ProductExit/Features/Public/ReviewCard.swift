import MarketplaceCore
import ProductExitKit
import SwiftUI

/// One published review. The person reviewed can reply once, publicly, and report it to staff.
struct ReviewCard: View {
    let review: Review
    let model: PublicProfileModel
    @Binding var drafts: [PublicProfileModel.AnswerKey: String]
    @State private var open: ReviewAnswerKind?
    @AccessibilityFocusState private var spoken: Spoken?

    private enum Spoken: Hashable { case reply, reported, answer }

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            header
            if !review.scores.isEmpty {
                Text(review.scores.map { "\($0.label) \($0.value)" }.joined(separator: " · "))
                    .font(.peSmall)
                    .foregroundStyle(Color.peTextSecondary)
            }
            if !review.body.isEmpty {
                Text(review.body).foregroundStyle(Color.peInk).fixedSize(horizontal: false, vertical: true)
            }
            if let reply = review.reply {
                VStack(alignment: .leading, spacing: 4) {
                    Text("Reply · \(reply.createdAt.formatted(date: .long, time: .omitted))").font(.pe(14, .semibold))
                    Text(reply.body).foregroundStyle(Color.peInk).fixedSize(horizontal: false, vertical: true)
                }
                .padding(12)
                .frame(maxWidth: .infinity, alignment: .leading)
                .background(Color.peInset, in: .rect(cornerRadius: 10))
                .accessibilityElement(children: .combine)
                .accessibilityFocused($spoken, equals: .reply)
            }
            if model.reported.contains(review.id) {
                SuccessLabel("Thanks. Our team will look at this review.").accessibilityFocused($spoken, equals: .reported)
            }
            answers
        }
        .card()
        .onChange(of: review.reply != nil) {
            // Someone already replied, as a reload found: there is nothing left to post.
            if open == .reply, !model.canReply(review) {
                open = nil
                drafts[key(.reply)] = nil
                spoken = .reply
            }
        }
    }

    private var header: some View {
        HStack(alignment: .top, spacing: 12) {
            ProfileAvatar(name: review.reviewerName, photo: review.reviewerAvatarUrl, size: 40)
            VStack(alignment: .leading, spacing: 2) {
                NavigationLink { ProfileRoute(userID: review.reviewerId) } label: {
                    Text(review.reviewerName).font(.pe(16, .semibold)).foregroundStyle(Color.peInk)
                        .frame(minHeight: 44, alignment: .leading)
                }
                .accessibilityHint("Opens their profile")
                Text(review.context).font(.peSmall).foregroundStyle(Color.peTextSecondary)
                Text(review.date.formatted(date: .long, time: .omitted)).font(.peSmall).foregroundStyle(Color.peTextSecondary)
            }
            .fixedSize(horizontal: false, vertical: true)
            Spacer(minLength: 8)
            ReviewStars(value: review.rating)
        }
    }

    @ViewBuilder
    private var answers: some View {
        if let open {
            AnswerForm(review: review, kind: open, model: model, text: draft(open)) { posted in
                self.open = nil
                drafts[key(open)] = nil
                // The form has gone: VoiceOver goes to what came of it, or back to the review.
                spoken = posted ? (open == .reply ? .reply : .reported) : .answer
            }
        } else {
            let canReply = model.canReply(review)
            let canReport = model.canReport(review) && !model.reported.contains(review.id)
            if canReply || canReport {
                ViewThatFits(in: .horizontal) {
                    HStack(spacing: 20) { answerButtons(canReply: canReply, canReport: canReport) }
                    VStack(alignment: .leading, spacing: 0) { answerButtons(canReply: canReply, canReport: canReport) }
                }
                .accessibilityFocused($spoken, equals: .answer)
            }
        }
    }

    @ViewBuilder
    private func answerButtons(canReply: Bool, canReport: Bool) -> some View {
        if canReply { LinkButton("Reply publicly") { open = .reply } }
        if canReport { LinkButton("Report this review") { open = .report } }
    }

    private func key(_ kind: ReviewAnswerKind) -> PublicProfileModel.AnswerKey { .init(reviewID: review.id, kind: kind) }

    private func draft(_ kind: ReviewAnswerKind) -> Binding<String> {
        Binding(get: { drafts[key(kind)] ?? "" }, set: { drafts[key(kind)] = $0; model.edited(key(kind)) })
    }
}

/// Writing a reply or a report, under the review.
private struct AnswerForm: View {
    let review: Review
    let kind: ReviewAnswerKind
    let model: PublicProfileModel
    @Binding var text: String
    let done: (_ posted: Bool) -> Void
    @FocusState private var isFocused: Bool

    var body: some View {
        let key = PublicProfileModel.AnswerKey(reviewID: review.id, kind: kind)
        let problem = model.answerProblems[key]
        VStack(alignment: .leading, spacing: 12) {
            LabeledField(label, hint: hint, problem: problem) {
                TextField("", text: $text, axis: .vertical)
                    .lineLimit(3...8)
                    .focused($isFocused)
                    .accessibilityLabel(forField: label, problem: problem)
                    .accessibilityHint(hint)
            }
            HStack(spacing: 16) {
                SubmitButton(title: kind == .reply ? "Post reply" : "Send report", isWorking: model.sending.contains(key)) { submit() }
                LinkButton("Cancel") { done(false) }
            }
        }
        .onAppear { isFocused = true }
    }

    private var label: String { kind == .reply ? "Your public reply" : "What is wrong with this review?" }

    private var hint: String {
        kind == .reply ? "One only, and it can't be edited. At most 1,000 characters." : "Only our team sees this. At most 1,000 characters."
    }

    private func submit() {
        Task {
            let posted = switch kind {
            case .reply: await model.reply(to: review, text: text)
            case .report: await model.report(review, reason: text)
            }
            if posted {
                done(true)
            } else {
                announce(model.answerProblems[.init(reviewID: review.id, kind: kind)])
            }
        }
    }
}

/// Five stars filled to the rating, read as "4 out of 5".
struct ReviewStars: View {
    let value: Int
    /// What VoiceOver says: "4 out of 5" unless given.
    var label: String?

    var body: some View {
        HStack(spacing: 1) {
            ForEach(1...5, id: \.self) { star in
                Image(systemName: star <= value ? "star.fill" : "star")
                    .foregroundStyle(star <= value ? Color(red: 0.96, green: 0.62, blue: 0.04) : .peBorderStrong)
            }
        }
        .font(.caption)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(label ?? "\(value) out of 5")
    }
}
