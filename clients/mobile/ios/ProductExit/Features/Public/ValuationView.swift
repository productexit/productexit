import MarketplaceCore
import ProductExitKit
import SwiftUI

/// "What is my SaaS worth?": a free estimate from a few numbers, as on the website. Nothing is stored unless they ask for
/// the report. Works signed out.
struct ValuationView: View {
    private let client: APIClient
    @State private var valuation: Valuation
    @State private var email = ""
    @State private var consent = false
    @State private var coming: ComingPage?
    @FocusState private var focus: ValuationDraft.Field?
    @AccessibilityFocusState private var spokenFocus: Focus?
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    private enum Focus: Hashable { case field(ValuationDraft.Field), result, reportSent }

    init(client: APIClient) {
        self.client = client
        _valuation = State(initialValue: Valuation(client: client))
    }

    var body: some View {
        ScrollViewReader { scroller in
            ScrollView {
                VStack(alignment: .leading, spacing: 24) {
                    PageTitle(
                        "What is my SaaS worth?",
                        subtitle: "A free estimate from a few numbers. No sign-up, and nothing is saved unless you ask for the report."
                    )
                    form { estimate(scroller) }
                    if let estimate = valuation.estimate {
                        result(estimate).id(Focus.result)
                        report
                        listIt
                    }
                    method
                }
                .frame(maxWidth: 560, alignment: .leading)
                .padding(20)
                .frame(maxWidth: .infinity)
            }
            .scrollDismissesKeyboard(.interactively)
        }
        .background(Color.pePage.ignoresSafeArea())
        .font(.peBody)
        .navigationTitle("Valuation")
        .navigationBarTitleDisplayMode(.inline)
        .asksBeforeLeaving(valuation.hasEntries)
        .comingNotice($coming)
        .task { await valuation.load() }
    }

    // MARK: The form

    private func form(submit: @escaping () -> Void) -> some View {
        VStack(alignment: .leading, spacing: 16) {
            field(.mrr, "Monthly recurring revenue (MRR)", prefix: "$", keyboard: .decimalPad)
            field(.ttm, "Trailing 12-month revenue", hint: "Optional if you entered MRR.", prefix: "$", keyboard: .decimalPad)
            field(.growth, "12-month MRR growth", hint: "Can be negative.", suffix: "%", keyboard: .numbersAndPunctuation)
            field(.churn, "Monthly churn", hint: "Share of MRR lost to cancellations each month.", suffix: "%", keyboard: .decimalPad)
            field(.margin, "Profit margin", hint: "Can be negative.", suffix: "%", keyboard: .numbersAndPunctuation)
            field(.ageMonths, "Business age (months)", keyboard: .numberPad)
            field(.ownerHours, "Owner hours per week", keyboard: .numberPad)
            field(.topCustomer, "Largest customer’s share of revenue", suffix: "%", keyboard: .decimalPad)
            categoryPicker
            Toggle(isOn: $valuation.draft.isRevenueVerified) {
                Text("My revenue is verified at the source (Stripe)").foregroundStyle(Color.peInk)
                    .fixedSize(horizontal: false, vertical: true)
            }
            .frame(minHeight: 44)
            BotCheckView(check: valuation.estimateCheck, client: client, action: .valuation)
            if let notice = valuation.notice ?? valuation.estimateCheck.problem { NoticeView(text: notice) }
            SubmitButton(title: "Estimate my value", isWorking: valuation.isEstimating, action: submit)
        }
        .card()
    }

    private func field(
        _ field: ValuationDraft.Field, _ label: String, hint: String? = nil, prefix: String? = nil, suffix: String? = nil,
        keyboard: UIKeyboardType
    ) -> some View {
        let problem = valuation.problems[field]
        return LabeledField(label, hint: hint, problem: problem) {
            HStack(spacing: 6) {
                if let prefix { Text(prefix).foregroundStyle(Color.peTextMuted).accessibilityHidden(true) }
                TextField("", text: Binding(get: { valuation.draft[field] }, set: { valuation.draft[field] = $0 }))
                    .font(.peMono(16))
                    .keyboardType(keyboard)
                    .autocorrectionDisabled()
                    .focused($focus, equals: field)
                    .accessibilityFocused($spokenFocus, equals: .field(field))
                    .accessibilityLabel(forField: label, problem: problem)
                    .accessibilityHint(hint ?? "")
                if let suffix { Text(suffix).foregroundStyle(Color.peTextMuted).accessibilityHidden(true) }
            }
        }
        .id(Focus.field(field))
    }

    private var categoryPicker: some View {
        LabeledContent {
            Picker("Category", selection: $valuation.draft.category) {
                Text("Not sure").tag("")
                ForEach(valuation.categories) { Text($0.label).tag($0.category) }
            }
            .pickerStyle(.menu)
        } label: {
            Text("Category").foregroundStyle(Color.peInk)
        }
        .frame(minHeight: 44)
    }

    private func estimate(_ scroller: ScrollViewProxy) {
        focus = nil
        Task {
            await valuation.estimateValue()
            let target: Focus? = ValuationDraft.Field.allCases.first { valuation.problems[$0] != nil }.map { .field($0) }
                ?? (valuation.notice == nil && valuation.estimateCheck.problem == nil && valuation.estimate != nil ? .result : nil)
            if let target {
                withAnimation(reduceMotion ? nil : .default) { scroller.scrollTo(target, anchor: .top) }
                spokenFocus = target
            }
            if target != .result { announce(valuation.announcement) }
        }
    }

    // MARK: The result

    private func result(_ estimate: Valuation.Estimate) -> some View {
        let result = estimate.result
        return VStack(alignment: .leading, spacing: 16) {
            VStack(alignment: .leading, spacing: 6) {
                Text("Estimated value").headingStyle(22).accessibilityAddTraits(.isHeader)
                Text("\(ValuationText.dollars(result.lowCents)) to \(ValuationText.dollars(result.highCents))")
                    .displayStyle(34)
                    .foregroundStyle(Color.peInk)
                Text("Middle estimate \(ValuationText.dollars(result.midCents))").foregroundStyle(Color.peTextSecondary)
            }
            .accessibilityElement(children: .combine)
            .accessibilityFocused($spokenFocus, equals: .result)
            HStack(alignment: .top, spacing: 12) {
                PublicFact("Multiple of annual revenue", ValuationText.multiple(result.multipleRevenue))
                PublicFact("Multiple of annual profit", result.multipleProfit.map(ValuationText.multiple) ?? "n/a")
            }
            Text("What moved the multiple most").font(.pe(17, .semibold)).accessibilityAddTraits(.isHeader)
            if result.factors.isEmpty {
                Text("Nothing stood out: your figures sit at the typical \(ValuationText.multiple(result.baseMultiple)) for this kind of business.")
                    .foregroundStyle(Color.peTextSecondary)
            } else {
                VStack(spacing: 8) {
                    ForEach(result.factors, id: \.label) { factor in
                        HStack(alignment: .firstTextBaseline) {
                            Text(factor.label).foregroundStyle(Color.peInk)
                            Spacer(minLength: 12)
                            Text(ValuationText.delta(factor.delta)).font(.peMono(16, .medium))
                                .foregroundStyle(factor.delta >= 0 ? Color.peSuccess : .peDanger)
                        }
                        .accessibilityElement(children: .combine)
                    }
                }
            }
            Text("Starting from a typical \(ValuationText.multiple(result.baseMultiple)) annual revenue for the category. Model \(result.version).")
                .font(.peCaption)
                .foregroundStyle(Color.peTextSecondary)
        }
        .card()
    }

    private var report: some View {
        VStack(alignment: .leading, spacing: 14) {
            Text("Get the full report by email").font(.pe(17, .semibold)).accessibilityAddTraits(.isHeader)
            if let sentTo = valuation.reportSentTo {
                SuccessLabel("Done. The report is on its way to \(sentTo).")
                    .accessibilityFocused($spokenFocus, equals: .reportSent)
            } else {
                LabeledField("Email", problem: valuation.emailProblem) {
                    TextField("", text: $email)
                        .textContentType(.emailAddress)
                        .keyboardType(.emailAddress)
                        .textInputAutocapitalization(.never)
                        .autocorrectionDisabled()
                        .submitLabel(.send)
                        .onSubmit(sendReport)
                        .accessibilityLabel(forField: "Email", problem: valuation.emailProblem)
                }
                Toggle(isOn: $consent) {
                    Text("Send me occasional tips and product updates from Product Exit. Optional.")
                        .foregroundStyle(Color.peInk)
                        .fixedSize(horizontal: false, vertical: true)
                }
                .frame(minHeight: 44)
                BotCheckView(check: valuation.reportCheck, client: client, action: .valuationReport)
                if let notice = valuation.reportNotice ?? valuation.reportCheck.problem { NoticeView(text: notice) }
                SubmitButton(title: "Email me the report", isWorking: valuation.isSendingReport, action: sendReport)
                Text("We store your figures with your email so we can send it. Calculating without this never stores anything.")
                    .font(.peSmall)
                    .foregroundStyle(Color.peTextSecondary)
            }
        }
        .card()
    }

    private func sendReport() {
        Task {
            if await valuation.emailReport(email: email, consent: consent) {
                spokenFocus = .reportSent // the form it was sent from has gone
            } else {
                announce(valuation.emailProblem ?? valuation.reportNotice ?? valuation.reportCheck.problem)
            }
        }
    }

    private var listIt: some View {
        VStack(alignment: .leading, spacing: 10) {
            Text("Ready to see what buyers would pay?").font(.pe(17, .semibold)).accessibilityAddTraits(.isHeader)
            Text("Start a listing with these figures. Connect Stripe to turn them into verified revenue.")
                .foregroundStyle(Color.peTextSecondary)
                .fixedSize(horizontal: false, vertical: true)
            Button("List your SaaS") { coming = .newListing }
                .buttonStyle(.brand)
                .accessibilityHint("Selling is on the website for now")
        }
        .card()
    }

    private var method: some View {
        VStack(alignment: .leading, spacing: 10) {
            Text("How this works").headingStyle(20).accessibilityAddTraits(.isHeader)
            Text("Small SaaS businesses usually sell for a multiple of their annual recurring revenue. We start from a typical multiple for "
                + "your category, based on public small-business SaaS benchmarks until we have enough sales on Product Exit, then adjust it "
                + "for growth, churn, profit margin, age, how much of your time the business needs, how concentrated your customers are "
                + "and whether your revenue is verified. The low and high figures are a fixed spread around the middle.")
                .foregroundStyle(Color.peTextSecondary)
            Text("This is an estimate, not financial advice. What a buyer pays depends on the buyer and on diligence.")
                .font(.pe(14, .medium, relativeTo: .subheadline))
                .foregroundStyle(Color.peInk)
        }
        .fixedSize(horizontal: false, vertical: true)
    }
}
