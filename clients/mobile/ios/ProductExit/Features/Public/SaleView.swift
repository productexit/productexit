import MarketplaceCore
import ProductExitKit
import SwiftUI

/// One public sale, opened from a link: loads it first.
struct SaleRoute: View {
    @State private var loader: Loader<SoldSale>

    init(client: APIClient, id: String) {
        _loader = State(initialValue: Loader { try await SoldAPI(client: client).sale(id: id) })
    }

    var body: some View {
        LoadableView(loader.state, retry: loader.load) { SaleView(sale: $0) }
            .navigationTitle(loader.state.value?.title ?? "Sale")
            .navigationBarTitleDisplayMode(.inline)
            .task { await loader.loadIfNeeded() }
    }
}

/// One public sale: what it sold for and how fast. A masked sale is its category and ranges only.
struct SaleView: View {
    let sale: SoldSale
    @State private var page: PublicPage?
    @State private var coming: ComingPage?

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 20) {
                VStack(alignment: .leading, spacing: 6) {
                    Text("\(sale.categoryLabel) · sold \(sale.completedOn.formatted(date: .long, time: .omitted))")
                        .font(.peSmall)
                        .foregroundStyle(Color.peTextSecondary)
                    Text(sale.title).displayStyle(32).foregroundStyle(Color.peInk).accessibilityAddTraits(.isHeader)
                }
                VStack(alignment: .leading, spacing: 16) {
                    PublicFact(sale.isPriceExact ? "Sale price" : "Price range", sale.price())
                    PublicFact("Multiple", sale.multiple ?? "No revenue at sale")
                    PublicFact("Revenue at sale", sale.mrrBand)
                    PublicFact("Business model", sale.businessModelText.prefix(1).uppercased() + sale.businessModelText.dropFirst())
                    if let days = sale.daysToSell { PublicFact("Time to sell", "\(days) days") }
                }
                .card()
                if !sale.badgeLabels.isEmpty {
                    FlowLayout(spacing: 6) {
                        ForEach(sale.badgeLabels, id: \.self) { Badge($0, tone: .green, systemImage: "checkmark") }
                    }
                }
                VStack(alignment: .leading, spacing: 0) {
                    Text("Thinking of selling a business like this?").foregroundStyle(Color.peTextSecondary)
                    LinkButton("Estimate its value") { page = .valuation }
                    LinkButton("Or list your SaaS") { coming = .newListing }
                }
            }
            .frame(maxWidth: 720, alignment: .leading)
            .padding(20)
            .frame(maxWidth: .infinity)
        }
        .background(Color.pePage.ignoresSafeArea())
        .font(.peBody)
        .navigationTitle(sale.title)
        .navigationBarTitleDisplayMode(.inline)
        .navigationDestination(item: $page) { PublicPageView(page: $0) }
        .comingNotice($coming)
    }
}

/// A label over a value.
struct PublicFact: View {
    private let label: String
    private let value: String

    init(_ label: String, _ value: String) {
        self.label = label
        self.value = value
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 2) {
            Text(label).font(.pe(14, .semibold, relativeTo: .subheadline)).foregroundStyle(Color.peTextSecondary)
            Text(value).font(.pe(18)).foregroundStyle(Color.peInk).fixedSize(horizontal: false, vertical: true)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .accessibilityElement(children: .combine)
    }
}
