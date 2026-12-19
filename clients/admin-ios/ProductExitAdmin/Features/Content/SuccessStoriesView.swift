import AdminCore
import ProductExitKit
import SwiftUI

/// Success stories from completed deals both parties agreed to.
struct SuccessStoriesView: View {
    let env: AdminEnvironment
    @State private var confirmation: Confirmation?
    @State private var isDrafting = false

    var body: some View {
        LoadedScreen("Success stories") { [client = env.client] in try await StoriesAPI.list(client) } content: { stories, reload in
            ScreenScroll {
                Secondary("A story needs both parties' consent on the deal. Its timeline and multiple are copied from the deal when it is drafted. Withdrawn consent takes it down at once.")
                if stories.isEmpty { EmptyCard(title: "No stories yet", message: "Draft one from a completed deal.", systemImage: "quote.bubble") }
                ForEach(stories) { card($0) }
            }
            .actionBar([ActionItem("Draft a story", "square.and.pencil") { isDrafting = true }])
            .confirmation($confirmation, reload: reload)
            .sheet(isPresented: $isDrafting) { StoryEditor(client: env.client, reload: reload) }
        }
    }

    private func card(_ story: SuccessStory) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            Text(story.headline).font(.pe(17, .semibold)).foregroundStyle(Color.peInk)
            FlowLayout {
                Badge(story.status, tone: story.status == "Published" ? .green : story.status == "Draft" ? .neutral : .orange)
                Badge(story.saleLabel)
                Badge(story.sellerConsent ? "Seller agreed" : "Seller has not agreed", tone: story.sellerConsent ? .green : .amber)
                Badge(story.buyerConsent ? "Buyer agreed" : "Buyer has not agreed", tone: story.buyerConsent ? .green : .amber)
            }
            Secondary("Deal \(story.dealRef)" + (story.publishedAt.map { " · published \($0.day)" } ?? ""))
            if !story.summary.isEmpty { DisclosureGroup("Read it") { Prose(story.summary).padding(.top, 8).frame(maxWidth: .infinity, alignment: .leading) }.font(.pe(15, .semibold)) }
            if story.canChange {
                let isPublished = story.publishedAt != nil
                Button(isPublished ? "Unpublish…" : "Publish…") {
                    confirmation = Confirmation(
                        title: "\(isPublished ? "Unpublish" : "Publish") “\(story.headline)”?",
                        message: isPublished ? "It leaves Recently sold at once." : "It appears on Recently sold at once, for everyone.", button: isPublished ? "Unpublish" : "Publish"
                    ) { _ in try await StoriesAPI.setPublished(env.client, id: story.id, !isPublished) }
                }
                .buttonStyle(.brand(.outline))
            } else {
                Secondary("It can be published once both have agreed.")
            }
        }
        .card(padding: 16)
    }
}

private struct StoryEditor: View {
    let client: APIClient
    let reload: Reload
    @State private var draft = StoryDraft()

    var body: some View {
        EditorScreen(
            title: "Draft a story", saveTitle: "Draft", isDirty: draft != StoryDraft(), canSave: draft.isValid,
            save: { try await StoriesAPI.create(client, draft) }, reload: reload
        ) {
            InputField(label: "Deal", text: $draft.deal, help: "Paste the deal room's address, or the deal's id.", isCode: true)
            if !draft.deal.isEmpty, draft.dealID == nil { ErrorText("There is no deal id in that.") }
            InputField(label: "Headline", text: $draft.headline, limit: StoryDraft.headlineLimit)
            InputField(label: "Summary", text: $draft.summary, help: "Plain text. A blank line starts a new paragraph.", limit: StoryDraft.summaryLimit, lines: 6)
            Text("Quotes (up to three)").headingStyle(17).foregroundStyle(Color.peInk)
            ForEach(draft.quotes.indices, id: \.self) { index in
                VStack(alignment: .leading, spacing: 12) {
                    InputField(label: "Quote \(index + 1)", text: $draft.quotes[index].text, limit: StoryDraft.quoteLimit, lines: 2)
                    InputField(label: "Author", text: $draft.quotes[index].author, limit: StoryDraft.nameLimit)
                    InputField(label: "Role", text: $draft.quotes[index].role, limit: StoryDraft.nameLimit)
                }
                .card(padding: 16)
            }
            if draft.quotes.count < StoryDraft.quoteCount { Button("Add a quote") { draft.quotes.append(StoryQuote()) }.buttonStyle(.brand(.outline)) }
        }
    }
}
