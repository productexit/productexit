import MarketplaceCore
import ProductExitKit
import SwiftUI

/// Every filter and the order of results, as the website's sidebar has them. Nothing changes until "Show N results".
struct FiltersSheet: View {
    let applied: ListingFilter
    let categories: Loader<[CategoryPage]>
    let facets: FilterFacets
    /// What the price bounds are in when the filter doesn't say. Nil: each listing's own currency.
    let priceCurrency: String?
    let personID: String?
    let apply: (ListingFilter) -> Void

    @State private var draft: FilterDraft
    @State private var isAskingToDiscard = false
    @FocusState private var focus: FilterDraft.Field?
    @Environment(\.dynamicTypeSize) private var typeSize
    @Environment(\.dismiss) private var dismiss

    init(
        applied: ListingFilter, categories: Loader<[CategoryPage]>, facets: FilterFacets, priceCurrency: String?,
        personID: String?, apply: @escaping (ListingFilter) -> Void
    ) {
        self.applied = applied
        self.categories = categories
        self.facets = facets
        self.priceCurrency = priceCurrency
        self.personID = personID
        self.apply = apply
        _draft = State(initialValue: FilterDraft(applied, currency: priceCurrency))
    }

    private var hasChanges: Bool { draft != FilterDraft(applied, currency: priceCurrency) }

    var body: some View {
        NavigationStack {
            Form {
                Section("Sort by") {
                    Picker("Sort by", selection: $draft.choices.sort) {
                        ForEach(ListingSort.allCases, id: \.self) { Text($0.label).tag($0) }
                    }
                    .pickerStyle(.navigationLink)
                }
                Section("Stage") {
                    Picker("Stage", selection: $draft.choices.stage) {
                        Text("All stages").tag(ListingStage?.none)
                        Text("Post-revenue").tag(ListingStage?.some(.postRevenue))
                        Text("Pre-revenue").tag(ListingStage?.some(.preRevenue))
                    }
                    .pickerStyle(.inline)
                    .labelsHidden()
                }
                Section("Category") {
                    NavigationLink {
                        CategoryChooser(categories: categories, chosen: $draft.choices.categories)
                    } label: {
                        LabeledContent("Categories", value: chosenCategories)
                    }
                }
                typeSection
                Section("Billing model") {
                    ForEach(BillingModel.choices, id: \.self) { model in
                        Toggle(model.label ?? model.rawValue, isOn: contains(model, in: \.billingModels))
                    }
                }
                Section("Format") {
                    Picker("Format", selection: $draft.choices.format) {
                        Text("Any format").tag(ListingFormat?.none)
                        ForEach(ListingFormat.allCases, id: \.self) { Text($0.label).tag(ListingFormat?.some($0)) }
                    }
                    .pickerStyle(.inline)
                    .labelsHidden()
                }
                Section {
                    field(.minPrice, "Minimum price", prompt: "0", keyboard: .numberPad)
                    field(.maxPrice, "Maximum price", prompt: "Any", keyboard: .numberPad)
                } header: {
                    Text("Price")
                } footer: {
                    Text(priceNote)
                }
                Section("Verification") {
                    Toggle("Verified revenue only", isOn: $draft.choices.revenueVerified)
                    Toggle("Code scan passed", isOn: $draft.choices.codeScanPassed)
                }
                Section {
                    field(.maxChurn, "Churn at most (monthly)", prompt: "Any", keyboard: .decimalPad, unit: "%")
                    field(.minNrr, "Net revenue retention at least", prompt: "Any", keyboard: .decimalPad, unit: "%")
                    // Growth and margin can be negative, which the decimal pad can't type.
                    field(.minGrowth, "MRR growth at least (monthly)", prompt: "Any", keyboard: .numbersAndPunctuation, unit: "%")
                    field(.minMargin, "Profit margin at least", prompt: "Any", keyboard: .numbersAndPunctuation, unit: "%")
                } header: {
                    Text("SaaS metrics")
                } footer: {
                    Text("Listings that keep their financials behind an NDA are left out when you use these.")
                }
                techSection
            }
            .font(.peBody)
            .scrollDismissesKeyboard(.interactively)
            .navigationTitle("Filters")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar { toolbar }
            .safeAreaInset(edge: .bottom) { showButton }
            .interactiveDismissDisabled(hasChanges)
            .onAppear { facets.sheetOpened() }
            .task { await facets.loadAssetTypes() }
            .task(id: draft.result) {
                // Counted only while every field can be read.
                if let filter = draft.result { await facets.show(filter, personID: personID) }
            }
        }
    }

    @ToolbarContentBuilder
    private var toolbar: some ToolbarContent {
        ToolbarItem(placement: .cancellationAction) {
            Button("Cancel") { if hasChanges { isAskingToDiscard = true } else { dismiss() } }
                .confirmationDialog("Discard your changes to the filters?", isPresented: $isAskingToDiscard, titleVisibility: .visible) {
                    Button("Discard changes", role: .destructive) { dismiss() }
                    Button("Keep choosing", role: .cancel) {}
                }
        }
        ToolbarItem(placement: .destructiveAction) {
            Button("Reset") { draft.reset() }
                .disabled(draft == { var empty = draft; empty.reset(); return empty }())
                .accessibilityHint("Clears every filter and the order of results")
        }
        ToolbarItemGroup(placement: .keyboard) {
            Spacer()
            Button("Done") { focus = nil }
        }
    }

    private var showButton: some View {
        let problems = !draft.problems.isEmpty
        return Button {
            guard let filter = draft.result else {
                focus = FilterDraft.Field.allCases.first { draft.problems[$0] != nil }
                return
            }
            apply(filter)
            dismiss()
        } label: {
            ZStack {
                Text(problems ? "Fix the fields above" : facets.showTitle)
                    .opacity(facets.isCounting && !problems ? 0 : 1)
                if facets.isCounting && !problems { ProgressView().tint(.white) }
            }
            .frame(maxWidth: .infinity)
        }
        .buttonStyle(.brand)
        // Not disabled, so VoiceOver keeps its place: a tap with a problem goes to the field.
        .accessibilityLabel(problems ? "Show results. Fix the fields above first" : facets.showTitle)
        .accessibilityValue(facets.isCounting ? "Counting" : "")
        .padding(.horizontal, 20)
        .padding(.vertical, 12)
        .background(.bar)
    }

    /// What is being sold. Not there when the server can't filter by it.
    @ViewBuilder
    private var typeSection: some View {
        let options = facets.assetTypeOptions(for: draft.choices)
        if !options.isEmpty {
            Section("Type") {
                ForEach(options, id: \.self) { type in
                    Toggle(AssetType.label(type), isOn: contains(type, in: \.assetTypes))
                }
            }
        }
    }

    @ViewBuilder
    private var techSection: some View {
        let options = facets.techOptions(for: draft.choices)
        if !options.isEmpty {
            Section("Tech stack") {
                FlowLayout(spacing: 8) {
                    ForEach(options, id: \.self) { tech in
                        let isOn = draft.choices.techStack.contains(tech)
                        Button {
                            draft.choices.techStack = isOn ? draft.choices.techStack.filter { $0 != tech } : draft.choices.techStack + [tech]
                        } label: {
                            Text(tech)
                                .font(.pe(14, isOn ? .semibold : .regular, relativeTo: .subheadline))
                                .padding(.horizontal, 14)
                                .frame(minHeight: 44)
                                .foregroundStyle(isOn ? Color.brand : Color.peInk)
                                .background(isOn ? Color.brandTint : Color.peSurface, in: .capsule)
                                .overlay { Capsule().strokeBorder(isOn ? Color.brand : Color.peBorderStrong) }
                        }
                        .buttonStyle(.plain)
                        .accessibilityAddTraits(isOn ? .isSelected : [])
                    }
                }
                .padding(.vertical, 4)
            }
        }
    }

    private func field(
        _ field: FilterDraft.Field, _ label: String, prompt: String, keyboard: UIKeyboardType, unit: String? = nil
    ) -> some View {
        let problem = draft.problems[field]
        let stacked = typeSize.isAccessibilitySize
        let layout = stacked ? AnyLayout(VStackLayout(alignment: .leading, spacing: 6)) : AnyLayout(HStackLayout())
        return VStack(alignment: .leading, spacing: 6) {
            layout {
                Text(label).frame(maxWidth: .infinity, alignment: .leading).accessibilityHidden(true)
                HStack {
                    if unit == nil, let symbol = currencySymbol { Text(symbol).foregroundStyle(Color.peTextMuted).accessibilityHidden(true) }
                    TextField("", text: $draft[text: field], prompt: Text(prompt))
                        .keyboardType(keyboard)
                        .multilineTextAlignment(stacked ? .leading : .trailing)
                        .frame(minWidth: 80, maxWidth: stacked ? .infinity : 140, minHeight: 44)
                        .focused($focus, equals: field)
                        .accessibilityLabel(
                            forField: unit == nil ? "\(label)\(draft.currency.map { " in \($0)" } ?? "")" : "\(label), percent",
                            problem: problem
                        )
                    if let unit { Text(unit).foregroundStyle(Color.peTextMuted).accessibilityHidden(true) }
                }
            }
            if let problem { ProblemText(problem).accessibilityHidden(true) }
        }
    }

    private var currencySymbol: String? {
        guard let currency = draft.currency else { return nil }
        let formatter = NumberFormatter()
        formatter.numberStyle = .currency
        formatter.currencyCode = currency
        return formatter.currencySymbol
    }

    private var priceNote: String {
        switch (draft.currency, draft.currency == priceCurrency) {
        case (let currency?, true):
            "In \(currency), your display currency, converted at today's rate for listings priced in another. "
                + "Change your display currency in Account."
        case (let currency?, false):
            "In \(currency), the currency these bounds were typed in. Clear them to use your display currency, which you change in Account."
        case (nil, _):
            "In each listing's own currency. Choose a display currency in Account to compare prices in one."
        }
    }

    private var chosenCategories: String {
        let chosen = draft.choices.categories
        switch chosen.count {
        case 0: return "All"
        case 1: return name(chosen[0])
        default: return "\(chosen.count) chosen"
        }
    }

    private func name(_ slug: String) -> String {
        categories.state.value?.first { $0.category == slug }?.label ?? CategoryName.label(slug)
    }

    private func contains<Value: Equatable>(_ value: Value, in path: WritableKeyPath<ListingFilter, [Value]>) -> Binding<Bool> {
        Binding {
            draft.choices[keyPath: path].contains(value)
        } set: { isOn in
            var choices = draft.choices
            choices[keyPath: path].removeAll { $0 == value }
            if isOn { choices[keyPath: path].append(value) }
            draft.choices = choices
        }
    }
}

/// Chooses categories by searching their names, with how many listings each has.
private struct CategoryChooser: View {
    let categories: Loader<[CategoryPage]>
    @Binding var chosen: [String]
    @State private var text = ""

    var body: some View {
        LoadableView(list: categories.state, empty: EmptyMessage(title: "No categories", message: "Pull down to check again."), retry: categories.load) { all in
            let shown = CategoryPage.matching(text, in: all, chosen: chosen)
            List(shown) { category in
                let isOn = chosen.contains(category.category)
                Button {
                    if isOn { chosen.removeAll { $0 == category.category } } else { chosen.append(category.category) }
                } label: {
                    HStack {
                        Text(category.label).foregroundStyle(Color.peInk)
                        Spacer()
                        Text(category.listings.formatted()).foregroundStyle(Color.peTextMuted)
                        Image(systemName: "checkmark").foregroundStyle(Color.brand).opacity(isOn ? 1 : 0).accessibilityHidden(true)
                    }
                    .frame(minHeight: 44)
                    .contentShape(.rect)
                }
                .accessibilityLabel("\(category.label), \(category.listings) \(category.listings == 1 ? "listing" : "listings")")
                .accessibilityAddTraits(isOn ? .isSelected : [])
            }
            .listStyle(.plain)
            .overlay {
                if shown.isEmpty { MessageView(title: "No matches", message: "No categories match. Try another word.", systemImage: "magnifyingglass") }
            }
            .refreshable { await categories.load() }
        }
        .task { await categories.loadIfNeeded() }
        .searchable(text: $text, placement: .navigationBarDrawer(displayMode: .always), prompt: "Find a category")
        .autocorrectionDisabled()
        .navigationTitle("Categories")
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            if !chosen.isEmpty {
                ToolbarItem(placement: .primaryAction) { Button("Clear") { chosen = [] } }
            }
        }
        .font(.peBody)
    }
}
