import MarketplaceCore
import ProductExitKit
import SwiftUI

/// Recently sold: what software businesses sold for, each category's medians, and the success stories. Works signed out.
struct SoldView: View {
    private let client: APIClient
    @State private var sold: SoldSales
    @State private var page: PublicPage?
    @AccessibilityFocusState private var isSalesFocused: Bool

    init(client: APIClient) {
        self.client = client
        _sold = State(initialValue: SoldSales(client: client))
    }

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 28) {
                PageTitle(
                    "Recently sold",
                    subtitle: "Software businesses that closed on Product Exit. Each sale shows what the business sold for as a multiple of "
                        + "its annual revenue, and how long it took to sell. Sellers choose how much they show."
                )
                if sold.isNothingSold, let minSample = sold.aggregates.value?.minSample {
                    nothingSold(minSample: minSample)
                } else {
                    medians
                    sales
                }
                stories
            }
            .frame(maxWidth: 720, alignment: .leading)
            .padding(20)
            .frame(maxWidth: .infinity)
        }
        .background(Color.pePage.ignoresSafeArea())
        .font(.peBody)
        .navigationTitle("Recently sold")
        .navigationBarTitleDisplayMode(.inline)
        .refreshable { await sold.load() }
        .task { if sold.sales.value == nil { await sold.load() } }
        .navigationDestination(item: $page) { PublicPageView(page: $0) }
    }

    private func nothingSold(minSample: Int) -> some View {
        VStack(alignment: .leading, spacing: 12) {
            MessageCard(
                title: "The first sales will appear here",
                message: "When a deal closes on Product Exit, the seller chooses whether the sale is shown here, by name or anonymously. "
                    + "Category medians appear once a category has \(minSample) public sales. Until then, the valuation calculator "
                    + "prices a software or SaaS business from its revenue, growth and churn.",
                systemImage: "checkmark.seal"
            )
            LinkButton("Estimate a business's value") { page = .valuation }
            LinkButton("How to value a SaaS business") { page = .guide(slug: "how-to-value-a-saas") }
        }
    }

    @ViewBuilder
    private var medians: some View {
        VStack(alignment: .leading, spacing: 12) {
            Text("Category medians").headingStyle(22).accessibilityAddTraits(.isHeader)
            switch sold.aggregates {
            case .loading:
                ProgressView("Loading")
            case .failed(let message):
                Text(message).foregroundStyle(Color.peTextSecondary)
                LinkButton("Try again") { Task { await sold.load() } }
            case .loaded(let aggregates):
                if aggregates.withSales.isEmpty {
                    Text("No sales are public yet. Medians appear once a category has \(aggregates.minSample) public sales.")
                        .foregroundStyle(Color.peTextSecondary)
                } else {
                    VStack(spacing: 0) {
                        ForEach(aggregates.withSales) { stats in
                            MedianRow(stats: stats, aggregates: aggregates) { show(stats.category) }
                            if stats != aggregates.withSales.last { Hairline() }
                        }
                    }
                    .card(padding: 0)
                }
            }
        }
    }

    @ViewBuilder
    private var sales: some View {
        VStack(alignment: .leading, spacing: 12) {
            ViewThatFits(in: .horizontal) {
                HStack {
                    Text("Sales").headingStyle(22).accessibilityAddTraits(.isHeader)
                    Spacer()
                    categoryPicker
                }
                VStack(alignment: .leading, spacing: 8) {
                    Text("Sales").headingStyle(22).accessibilityAddTraits(.isHeader)
                    categoryPicker
                }
            }
            if let error = sold.reloadError { NoticeView(text: error) }
            switch sold.sales {
            case .loading:
                ProgressView("Loading").frame(maxWidth: .infinity, minHeight: 120)
            case .failed(let message):
                MessageCard(title: "Couldn't load the sales", message: message, systemImage: "exclamationmark.triangle") {
                    await sold.load()
                }
            case .loaded(let sales) where sales.isEmpty:
                VStack(alignment: .leading, spacing: 8) {
                    MessageCard(
                        title: sold.category == nil ? "No public sales yet" : "No public sales in this category yet",
                        message: "Sellers choose whether a closed deal is shown here. The valuation calculator gives a price range in the meantime.",
                        systemImage: "tray"
                    )
                    if sold.category != nil { LinkButton("Show all categories") { show(nil) } }
                    LinkButton("Estimate a business's value") { page = .valuation }
                }
            case .loaded(let sales):
                LazyVStack(spacing: 12) {
                    ForEach(sales) { sale in
                        NavigationLink { SaleView(sale: sale) } label: { SaleCard(sale: sale) }
                            .buttonStyle(.card)
                    }
                }
                .accessibilityFocused($isSalesFocused)
            }
        }
    }

    private var categoryPicker: some View {
        Menu {
            Picker("Category", selection: Binding(get: { sold.category }, set: { show($0) })) {
                Text("All categories").tag(String?.none)
                ForEach(sold.categoryChoices, id: \.category) { Text($0.label).tag(Optional($0.category)) }
            }
        } label: {
            Label(sold.categoryLabel ?? "All categories", systemImage: "line.3.horizontal.decrease.circle")
                .font(.pe(15, .semibold))
                .frame(minHeight: 44)
        }
        .accessibilityLabel("Category")
        .accessibilityValue(sold.categoryLabel ?? "All categories")
    }

    @ViewBuilder
    private var stories: some View {
        if !sold.stories.isEmpty {
            VStack(alignment: .leading, spacing: 12) {
                Text("Success stories").headingStyle(22).accessibilityAddTraits(.isHeader)
                ForEach(sold.stories) { story in
                    NavigationLink { StoryView(story: story) } label: {
                        VStack(alignment: .leading, spacing: 6) {
                            Text(story.headline).headingStyle(20).foregroundStyle(Color.peInk)
                            Text(story.excerpt).foregroundStyle(Color.peTextSecondary)
                        }
                        .multilineTextAlignment(.leading)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .card()
                    }
                    .buttonStyle(.card)
                }
            }
        }
    }

    private func show(_ category: String?) {
        Task {
            await sold.show(category: category)
            isSalesFocused = true // the list under the picker changed
        }
    }
}

private struct MedianRow: View {
    let stats: SoldCategoryStats
    let aggregates: SoldAggregates
    let filter: () -> Void

    var body: some View {
        Button(action: filter) {
            VStack(alignment: .leading, spacing: 4) {
                Text(stats.label).font(.pe(16, .semibold)).foregroundStyle(Color.peInk)
                Text(details).font(.peSmall).foregroundStyle(Color.peTextSecondary)
            }
            .frame(maxWidth: .infinity, minHeight: 44, alignment: .leading)
            .padding(.horizontal, 16)
            .padding(.vertical, 10)
            .contentShape(.rect)
        }
        .buttonStyle(.plain)
        .accessibilityHint("Shows the sales in this category")
    }

    private var details: String {
        let sales = stats.sampleSize == 1 ? "1 sale" : "\(stats.sampleSize) sales"
        let days = aggregates.medianDays(stats).map { " · median \($0) to sell" } ?? ""
        return "\(sales) · median multiple \(aggregates.medianMultiple(stats))\(days)"
    }
}

/// A sale in a list.
struct SaleCard: View {
    let sale: SoldSale

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            Text("\(sale.categoryLabel) · sold \(sale.completedOn.formatted(date: .abbreviated, time: .omitted))")
                .font(.peSmall)
                .foregroundStyle(Color.peTextSecondary)
            Text(sale.title).headingStyle(20).foregroundStyle(Color.peInk)
            Text(sale.price()).font(.pe(18, .semibold)).foregroundStyle(Color.peInk)
            Text(facts).font(.peSmall).foregroundStyle(Color.peTextSecondary)
            if !sale.badgeLabels.isEmpty {
                FlowLayout(spacing: 6) {
                    ForEach(sale.badgeLabels, id: \.self) { Badge($0, tone: .green, systemImage: "checkmark") }
                }
            }
        }
        .multilineTextAlignment(.leading)
        .frame(maxWidth: .infinity, alignment: .leading)
        .card()
        .accessibilityElement(children: .combine)
    }

    private var facts: String {
        var parts = ["Revenue \(sale.mrrBand)", sale.multiple ?? "No revenue at sale"]
        if let days = sale.daysToSell { parts.append("\(days) days to sell") }
        return parts.joined(separator: " · ")
    }
}
