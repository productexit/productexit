import AdminCore
import ProductExitKit
import SwiftUI

/// The intro at the top of each category's landing page.
struct CategoriesView: View {
    let env: AdminEnvironment
    @State private var editing: CategoryPage?

    var body: some View {
        LoadedScreen("Category pages") { [client = env.client] in try await CategoriesAPI.list(client) } content: { categories, reload in
            ScreenScroll {
                Secondary("The intro is shown at the top of each category landing page and used in its search-result description.")
                ForEach(categories) { category in
                    Button { editing = category } label: {
                        VStack(alignment: .leading, spacing: 6) {
                            HStack {
                                Text(category.label).font(.pe(17, .semibold)).foregroundStyle(Color.peInk)
                                Spacer()
                                Text("Edit").font(.pe(15, .semibold)).foregroundStyle(Color.brand)
                            }
                            Secondary("/c/\(category.category) · \(category.listings) live \(category.listings == 1 ? "listing" : "listings")")
                            if category.intro.isEmpty { Badge("No intro", tone: .amber) } else { Text(category.intro).font(.peSmall).foregroundStyle(Color.peTextSecondary).lineLimit(3) }
                        }
                        .multilineTextAlignment(.leading)
                        .card(padding: 16)
                    }
                    .buttonStyle(.card)
                }
            }
            .sheet(item: $editing) { IntroEditor(client: env.client, category: $0, reload: reload) }
        }
    }
}

private struct IntroEditor: View {
    let client: APIClient
    let category: CategoryPage
    let reload: Reload
    @State private var intro: String

    init(client: APIClient, category: CategoryPage, reload: @escaping Reload) {
        self.client = client
        self.category = category
        self.reload = reload
        _intro = State(initialValue: category.intro)
    }

    var body: some View {
        EditorScreen(
            title: category.label, isDirty: intro != category.intro, canSave: CategoryPage.isValid(intro: intro),
            save: { try await CategoriesAPI.save(client, category: category.category, intro: intro) }, reload: reload
        ) {
            InputField(label: "Intro", text: $intro, help: "Plain text. A blank line starts a new paragraph. It goes live when you save.", limit: CategoryPage.introLimit, lines: 8)
        }
    }
}
