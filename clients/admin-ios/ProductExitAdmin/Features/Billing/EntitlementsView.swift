import AdminCore
import ProductExitKit
import SwiftUI

/// What one account has bought or been given.
struct EntitlementsView: View {
    let env: AdminEnvironment
    let userID: String
    let name: String
    @State private var confirmation: Confirmation?
    @State private var isGranting = false

    var body: some View {
        LoadedScreen("Entitlements") { [client = env.client, userID] in try await EntitlementsAPI.list(client, userID: userID) } content: { items, reload in
            ScreenScroll {
                Text(name).headingStyle(24).foregroundStyle(Color.peInk).accessibilityAddTraits(.isHeader)
                Secondary("Grants and revocations by hand are recorded in the audit log.")
                if items.isEmpty { EmptyCard(title: "No entitlements", message: "Nothing bought or granted yet.", systemImage: "tag") }
                ForEach(items) { card($0) }
            }
            .actionBar([ActionItem("Grant something…", "gift") { isGranting = true }])
            .confirmation($confirmation, reload: reload)
            .sheet(isPresented: $isGranting) { GrantEditor(client: env.client, userID: userID, name: name, reload: reload) }
        }
    }

    private func card(_ item: Entitlement) -> some View {
        let state = item.state()
        return VStack(alignment: .leading, spacing: 8) {
            Text(item.productName).font(.pe(17, .semibold)).foregroundStyle(Color.peInk)
            FlowLayout {
                switch state {
                case .active: Badge("Active", tone: .green)
                case .scheduled: Badge("Scheduled", tone: .brand)
                case .revoked: Badge("Revoked", tone: .orange)
                case .ended: Badge("Ended")
                }
                Badge(item.source.capitalizedFirst)
                if item.subjectType == .listing { Badge("For a listing") }
            }
            Secondary("From \(item.startsAt.day)" + (item.endsAt.map { " until \($0.day)" } ?? ", no end"))
            if let grace = item.graceUntil { Secondary("Payment failed. Access continues until \(grace.day).") }
            if state.canRevoke {
                Button("Revoke…") {
                    confirmation = Confirmation(
                        title: "Revoke \(item.productName) from \(name)?", message: "They lose it at once. This doesn't refund anything: do that in Stripe.",
                        button: "Revoke", isDestructive: true
                    ) { _ in try await EntitlementsAPI.revoke(env.client, id: item.id) }
                }
                .buttonStyle(.brand(.danger))
            }
        }
        .card(padding: 16)
    }
}

private struct GrantEditor: View {
    let client: APIClient
    let userID: String
    let name: String
    let reload: Reload
    @State private var products: Loader<[BillingProduct]>
    @State private var productKey: String?
    @State private var listing: StaffListing?

    init(client: APIClient, userID: String, name: String, reload: @escaping Reload) {
        self.client = client
        self.userID = userID
        self.name = name
        self.reload = reload
        _products = State(initialValue: Loader { try await CatalogAPI.list(client) })
    }

    private var product: BillingProduct? { products.state.value?.first { $0.key == productKey } }

    var body: some View {
        EditorScreen(
            title: "Grant", saveTitle: "Grant", isDirty: productKey != nil, canSave: product != nil && (product?.subject != .listing || listing != nil),
            save: {
                guard let product else { return }
                try await EntitlementsAPI.grant(client, userID: userID, product: product, listingProductID: listing?.productId)
            }, reload: reload
        ) {
            Text("To \(name)").headingStyle().foregroundStyle(Color.peInk)
            switch products.state {
            case .loading: ProgressView("Loading products")
            case .failed(let message):
                ErrorText(message)
                Button("Try again") { Task { await products.load() } }.buttonStyle(.brand(.outline))
            case .loaded(let products):
                Choices(label: "What to grant, for free", options: products.map { .init(value: String?.some($0.key), title: $0.name, detail: $0.priceText) }, selection: $productKey)
            }
            if product?.subject == .listing { ListingPicker(client: client, initialText: name, selection: $listing) }
        }
        .task { await products.loadIfNeeded() }
    }
}

/// Finds a listing by name or seller, where the web asks for a product id.
private struct ListingPicker: View {
    let client: APIClient
    @Binding var selection: StaffListing?
    @State private var text: String
    @State private var search: StaffSearch<StaffListing>

    init(client: APIClient, initialText: String, selection: Binding<StaffListing?>) {
        self.client = client
        _selection = selection
        _text = State(initialValue: initialText)
        _search = State(initialValue: StaffSearch { try await StaffListingsAPI.page(client, text: $0, cursor: $1) })
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            Text("Which listing").font(.pe(14, .medium, relativeTo: .subheadline)).foregroundStyle(Color.peTextSecondary)
            if let selection { Notice("\(selection.name), by \(selection.sellerName)", title: "Chosen", tone: .good) }
            SearchBox(prompt: "Product, seller, or email", text: $text)
            switch search.state {
            case .loading: ProgressView("Searching")
            case .failed(let message): ErrorText(message)
            case .loaded(.twoFactorRequired): TwoFactorCard(retry: search.reload)
            case .loaded(.allowed(let listings)):
                if listings.isEmpty { Secondary("No listings match.") }
                Choices(
                    label: "Listing",
                    options: listings.prefix(20).map { .init(value: $0.id, title: $0.name, detail: "\($0.status.label) · by \($0.sellerName)") },
                    selection: Binding { selection?.id ?? "" } set: { id in selection = listings.first { $0.id == id } }
                )
            }
        }
        .task(id: text) { await search.show(text) }
    }
}
