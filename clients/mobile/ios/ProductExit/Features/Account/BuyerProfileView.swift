import MarketplaceCore
import ProductExitKit
import SwiftUI

/// What a buyer buys, which sellers see when they offer, bid or sign an NDA, and their proof of funds.
struct BuyerProfileView: View {
    private let session: SessionModel
    @State private var profile: Loader<BuyerProfile>

    init(session: SessionModel) {
        self.session = session
        let api = BuyerAPI(client: session.client)
        _profile = State(initialValue: Loader { try await api.profile() })
    }

    var body: some View {
        LoadableView(profile.state, retry: { await profile.load() }) { loaded in
            BuyerProfileForm(session: session, profile: loaded)
        }
        .navigationTitle("Buyer profile")
        .task { await profile.loadIfNeeded() }
    }
}

private struct BuyerProfileForm: View {
    @State private var draft: BuyerProfileDraft
    @FocusState private var focus: BuyerProfileDraft.Field?
    @State private var hasAppeared = false

    init(session: SessionModel, profile: BuyerProfile) {
        _draft = State(initialValue: BuyerProfileDraft(session: session, profile: profile))
    }

    var body: some View {
        ScrollViewReader { scroller in
            FormScreen {
                PageTitle("Buyer profile", subtitle: "Sellers see this when you offer, bid or sign an NDA. Your email stays private.")
                completeness
                proofOfFunds
                buyerType
                text("Company, fund or search fund", .companyName, text: $draft.companyName)
                about
                amounts
                choices(
                    "Categories", .categories, all: BuyerChoices.categories, chosen: draft.categories,
                    label: BuyerChoices.label(category:), toggle: draft.toggle(category:)
                )
                choices(
                    "Business models", .businessModels, all: BuyerChoices.businessModels, chosen: draft.businessModels,
                    label: BuyerChoices.label(model:), toggle: draft.toggle(model:)
                )
                text("Acquisitions you've completed", .acquisitions, text: $draft.acquisitions, keyboard: .numberPad)
                text("LinkedIn", .linkedin, text: $draft.linkedin, prompt: "https://www.linkedin.com/in/…", keyboard: .URL)
                text("Website", .website, text: $draft.website, prompt: "https://", keyboard: .URL)
                invitations
                VStack(alignment: .leading, spacing: 12) {
                    if let notice = draft.notice { NoticeView(text: notice) }
                    if draft.isSaved { SuccessLabel("Saved. Your profile is \(draft.completeness)% complete.") }
                    SubmitButton(title: "Save buyer profile", isWorking: draft.isWorking) { save(scroller) }
                }
            }
        }
        .asksBeforeLeaving(draft.hasChanges)
        .task {
            // Just loaded the first time. On coming back, as from Proof of funds, read it again.
            if hasAppeared { await draft.load() } else { hasAppeared = true }
        }
    }

    private var completeness: some View {
        VStack(alignment: .leading, spacing: 6) {
            Text("\(draft.completeness)% complete").font(.pe(14, .semibold, relativeTo: .subheadline)).foregroundStyle(Color.peInk)
            ProgressView(value: Double(draft.completeness), total: 100).tint(.brand)
        }
        .accessibilityElement(children: .ignore)
        .accessibilityLabel("Profile completeness")
        .accessibilityValue("\(draft.completeness) percent")
    }

    private var proofOfFunds: some View {
        NavigationLink(value: AccountPage.proofOfFunds) {
            HStack(spacing: 12) {
                Image(systemName: "banknote").foregroundStyle(Color.brand).accessibilityHidden(true)
                VStack(alignment: .leading, spacing: 2) {
                    Text("Proof of funds").font(.pe(16, .semibold)).foregroundStyle(Color.peInk)
                    Text(draft.proof.label).font(.peSmall).foregroundStyle(Color.peTextSecondary)
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                Image(systemName: "chevron.forward").foregroundStyle(Color.peTextMuted).accessibilityHidden(true)
            }
            .padding(12)
            .frame(minHeight: 44)
            .background(Color.pePage, in: .rect(cornerRadius: 12))
            .contentShape(.rect)
        }
        .buttonStyle(.plain)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel("Proof of funds")
        .accessibilityValue(draft.proof.label)
        .accessibilityAddTraits(.isButton)
    }

    private var buyerType: some View {
        let problem = draft.problems[.buyerType]
        return VStack(alignment: .leading, spacing: 6) {
            ViewThatFits(in: .horizontal) {
                HStack {
                    Text("Buyer type").foregroundStyle(Color.peInk).accessibilityHidden(true)
                    Spacer()
                    buyerTypePicker(problem)
                }
                VStack(alignment: .leading, spacing: 4) {
                    Text("Buyer type").foregroundStyle(Color.peInk).accessibilityHidden(true)
                    buyerTypePicker(problem)
                }
            }
            if let problem { ProblemText(problem).accessibilityHidden(true) }
        }
        .id(BuyerProfileDraft.Field.buyerType)
    }

    private func buyerTypePicker(_ problem: String?) -> some View {
        Picker("Buyer type", selection: $draft.buyerType) {
            if draft.buyerType == .unset { Text(BuyerType.unset.label).tag(BuyerType.unset) }
            if draft.buyerType == .unknown { Text(BuyerType.unknown.label).tag(BuyerType.unknown) }
            ForEach(BuyerType.choices, id: \.self) { Text($0.label).tag($0) }
        }
        .pickerStyle(.menu)
        .tint(.brand)
        .frame(minHeight: 44)
        .accessibilityLabel(forField: "Buyer type", problem: problem)
    }

    private var about: some View {
        LabeledField("About you as a buyer", hint: "Up to 2,000 characters.", problem: draft.problems[.about]) {
            TextField("", text: $draft.about, prompt: Text("What you buy, how you run what you buy, and how fast you close."), axis: .vertical)
                .lineLimit(4...10)
                .focused($focus, equals: .about)
                .accessibilityLabel(forField: "About you as a buyer", problem: draft.problems[.about])
        }
        .id(BuyerProfileDraft.Field.about)
    }

    private var amounts: some View {
        VStack(alignment: .leading, spacing: 16) {
            text("Minimum budget (USD)", .budgetMin, text: $draft.budgetMin, keyboard: .numbersAndPunctuation)
            text("Maximum budget (USD)", .budgetMax, text: $draft.budgetMax, keyboard: .numbersAndPunctuation)
            text("Minimum MRR you'll consider (USD)", .minMrr, text: $draft.minMrr, keyboard: .numbersAndPunctuation)
            text("Maximum MRR you'll consider (USD)", .maxMrr, text: $draft.maxMrr, keyboard: .numbersAndPunctuation)
            if let budget = draft.budgetSellersSee { Text(budget).font(.peSmall).foregroundStyle(Color.peTextSecondary) }
        }
    }

    private func text(
        _ label: String, _ field: BuyerProfileDraft.Field, text: Binding<String>, prompt: String? = nil,
        keyboard: UIKeyboardType = .default
    ) -> some View {
        let isLink = keyboard == .URL
        return LabeledField(label, problem: draft.problems[field]) {
            TextField("", text: text, prompt: prompt.map { Text($0) })
                .keyboardType(keyboard)
                .textContentType(isLink ? .URL : nil)
                .textInputAutocapitalization(isLink ? .never : .sentences)
                .autocorrectionDisabled(isLink || keyboard != .default)
                .focused($focus, equals: field)
                .accessibilityLabel(forField: label, problem: draft.problems[field])
        }
        .id(field)
    }

    /// Chips to turn on and off. Ones the website added and this version doesn't list stay, and can be removed.
    private func choices(
        _ title: String, _ field: BuyerProfileDraft.Field, all: [String], chosen: [String], label: @escaping (String) -> String,
        toggle: @escaping (String) -> Void
    ) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            Text(title).font(.pe(14, .medium, relativeTo: .subheadline)).foregroundStyle(Color.peTextSecondary)
                .accessibilityAddTraits(.isHeader)
            FlowLayout(spacing: 8) {
                ForEach(all + chosen.filter { !all.contains($0) }, id: \.self) { value in
                    let isOn = chosen.contains(value)
                    Button { toggle(value) } label: {
                        HStack(spacing: 6) {
                            if isOn { Image(systemName: "checkmark").imageScale(.small).accessibilityHidden(true) }
                            Text(label(value)).multilineTextAlignment(.leading)
                        }
                        .font(.peSmall)
                        .foregroundStyle(isOn ? Color.white : Color.peInk)
                        .padding(.horizontal, 14)
                        .frame(minHeight: 44)
                        .background(isOn ? Color.brand : Color.brandTint, in: .rect(cornerRadius: 22))
                        .contentShape(.rect)
                    }
                    .buttonStyle(.plain)
                    .accessibilityLabel(label(value))
                    .accessibilityAddTraits(isOn ? .isSelected : [])
                }
            }
            if let problem = draft.problems[field] { ProblemText(problem) }
        }
        .id(field)
    }

    private var invitations: some View {
        VStack(alignment: .leading, spacing: 8) {
            Toggle(isOn: $draft.openToInvitations) {
                VStack(alignment: .leading, spacing: 4) {
                    Text("Let sellers invite me to their listings").foregroundStyle(Color.peInk)
                    Text("When a listing fits what you buy, its seller can send you an invitation, at most five a week. They don't see who you are.")
                        .font(.peSmall)
                        .foregroundStyle(Color.peTextSecondary)
                }
            }
            .tint(.brand)
            NavigationLink(value: AccountPage.invitations) {
                Label("Your invitations", systemImage: "envelope.open")
                    .font(.pe(15, .semibold, relativeTo: .subheadline))
                    .frame(minHeight: 44)
                    .contentShape(.rect)
            }
            .foregroundStyle(Color.brand)
            .accessibilityHint("Listings sellers have invited you to look at")
        }
    }

    private func save(_ scroller: ScrollViewProxy) {
        Task {
            if await draft.save() {
                focus = nil
                announce("Saved. Your profile is \(draft.completeness)% complete.")
            } else {
                if let field = draft.firstProblem { withAnimation { scroller.scrollTo(field, anchor: .center) } }
                focus = draft.firstProblem
                announce(draft.announcement)
            }
        }
    }
}
