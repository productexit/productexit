import AdminCore
import ProductExitKit
import SwiftUI

/// What Product Exit sells. Saving syncs the price to Stripe.
struct CatalogView: View {
    let env: AdminEnvironment
    @State private var editing: Editing?

    private enum Editing: Identifiable {
        case new, product(BillingProduct)
        var id: String { if case .product(let product) = self { product.key } else { "" } }
    }

    var body: some View {
        LoadedScreen("Catalog") { [client = env.client] in try await CatalogAPI.list(client) } content: { products, reload in
            ScreenScroll {
                SectionCard(title: "Entitlements", detail: "To see, grant or revoke what someone has, open their account.") {
                    NavigationLink("Find an account", value: AdminRoute.section(.accounts)).buttonStyle(.brand(.outline))
                }
                if products.isEmpty { EmptyCard(title: "Nothing in the catalog yet", systemImage: "tag") }
                ForEach(products) { product in
                    Button { editing = .product(product) } label: {
                        VStack(alignment: .leading, spacing: 6) {
                            Text(product.name).font(.pe(17, .semibold)).foregroundStyle(Color.peInk)
                            Text(product.priceText).font(.peBody).foregroundStyle(Color.peInk)
                            Text(product.key).font(.peMono(13)).foregroundStyle(Color.peTextMuted)
                            FlowLayout {
                                Badge(product.active ? "On sale" : "Off sale", tone: product.active ? .green : .neutral)
                                Badge(product.synced ? "Synced to Stripe" : "Not synced to Stripe", tone: product.synced ? .neutral : .amber)
                                Badge(product.subject == .listing ? "For a listing" : "For an account")
                            }
                        }
                        .multilineTextAlignment(.leading)
                        .card(padding: 16)
                    }
                    .buttonStyle(.card)
                    .accessibilityHint("Edits this product")
                }
            }
            .actionBar([ActionItem("New product", "plus") { editing = .new }])
            .sheet(item: $editing) {
                if case .product(let product) = $0 {
                    ProductEditor(client: env.client, product: product, reload: reload)
                } else {
                    ProductEditor(client: env.client, product: nil, reload: reload)
                }
            }
        }
    }
}

private struct ProductEditor: View {
    let client: APIClient
    let product: BillingProduct?
    let reload: Reload
    private let original: ProductDraft
    @State private var draft: ProductDraft

    init(client: APIClient, product: BillingProduct?, reload: @escaping Reload) {
        self.client = client
        self.product = product
        self.reload = reload
        original = product.map(ProductDraft.init) ?? ProductDraft()
        _draft = State(initialValue: original)
    }

    var body: some View {
        EditorScreen(
            title: product?.key ?? "New product", isDirty: draft != original, canSave: draft.isValid,
            save: { try await CatalogAPI.save(client, key: draft.key, draft) }, reload: reload
        ) {
            if let product, let cents = draft.cents {
                let new = Money(cents: cents, currency: draft.currency)
                if new != product.price {
                    Notice("New purchases pay \(new.formatted()) as soon as you save. Stripe gets a new price and the old one is archived.", title: "\(product.price.formatted()) → \(new.formatted())", tone: .warning)
                }
            }
            if product == nil {
                InputField(label: "Key", text: $draft.key, prompt: "featured_7d", help: "Code refers to the product by this. It can't change later.", isCode: true)
            }
            InputField(label: "Name", text: $draft.name, limit: 120)
            InputField(label: "Description", text: $draft.description, limit: 500, lines: 2)
            Choices(label: "Kind", options: [.init(value: .oneTime, title: "One-time"), .init(value: .subscription, title: "Subscription")], selection: $draft.kind)
            InputField(label: "Amount", text: $draft.amount, help: "Such as 29 or 29.99.", keyboard: .numbersAndPunctuation)
            InputField(label: "Currency", text: $draft.currency, help: "Three letters, such as usd.", isCode: true)
            if draft.kind == .subscription {
                Choices(label: "Interval", options: [.init(value: .month, title: "Monthly"), .init(value: .year, title: "Yearly")], selection: $draft.interval)
            } else {
                InputField(label: "Lasts (days)", text: $draft.days, prompt: "No end", keyboard: .numberPad)
            }
            Choices(label: "Applies to", options: [.init(value: .user, title: "The buyer's account"), .init(value: .listing, title: "One of their listings")], selection: $draft.subject)
            if draft.canBePro { Toggle("Pro buyer membership plan", isOn: $draft.isPro).tint(.brandFill) }
            Toggle("On sale", isOn: $draft.isActive).tint(.brandFill)
            Secondary("Saving creates or updates the Stripe product and price, so the amount lives in one place.")
        }
    }
}
