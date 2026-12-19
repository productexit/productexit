import MarketplaceCore
import ProductExitKit
import SwiftUI

/// Create an account. The fields and wording follow the website's signup page.
struct SignUpView: View {
    @Bindable var form: SignupForm
    let client: APIClient
    let logIn: () -> Void

    private enum Destination: Hashable { case country, document(LegalSummary) }

    @State private var destination: Destination?
    /// So that a problem isn't said twice.
    @State private var lastAnnouncement: String?
    @FocusState private var focus: SignupForm.Field?
    /// For what the keyboard can't focus: the country and the two confirmations.
    @AccessibilityFocusState private var spokenFocus: SignupForm.Field?
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    var body: some View {
        ScrollViewReader { scroller in
            ScrollView {
                VStack(alignment: .leading, spacing: 24) {
                    LogoMark()
                        .fill(Color.peInk, style: FillStyle(eoFill: true))
                        .frame(width: 85, height: 44)
                        .padding(.top, 16)
                        .accessibilityHidden(true)
                    PageTitle("Create your account", subtitle: "One account for buying and selling.")
                    if form.isClosed {
                        closed
                    } else {
                        fields { submit(scroller) }
                    }
                    LinkButton("Already have an account? Log in", action: logIn)
                        .disabled(form.isWorking)
                }
                .frame(maxWidth: 480, alignment: .leading)
                .padding(24)
                .frame(maxWidth: .infinity)
            }
            .scrollDismissesKeyboard(.interactively)
        }
        .background(Color.peSurface.ignoresSafeArea())
        .font(.peBody)
        .task { await form.load() }
        .onChange(of: form.botCheck.problem) { _, problem in
            if let problem, problem != lastAnnouncement { AccessibilityNotification.Announcement(problem).post() }
            lastAnnouncement = nil
        }
        .navigationDestination(item: $destination) { destination in
            switch destination {
            case .country: CountryPicker(selection: $form.country)
            case .document(let document):
                // The version they are asked to agree to, even if a newer one starts meanwhile.
                LegalDocumentView(client: client, kind: document.kind, version: document.version)
            }
        }
    }

    private var closed: some View {
        VStack(alignment: .leading, spacing: 16) {
            MessageCard(
                title: SignupForm.closedTitle,
                message: "An account needs our Terms of Service and Privacy Policy, and they aren't both in force at the moment. "
                    + "Try again later. You can browse listings without an account.",
                systemImage: "doc.text"
            )
            if let notice = form.reloadNotice { NoticeView(text: notice) }
            SubmitButton(title: "Try again", isWorking: form.isReloading) {
                Task {
                    await form.reload()
                    if let notice = form.reloadNotice {
                        AccessibilityNotification.Announcement(notice).post()
                    } else if !form.isClosed {
                        AccessibilityNotification.ScreenChanged().post() // the form is back
                    }
                }
            }
        }
    }

    private func fields(submit: @escaping () -> Void) -> some View {
        VStack(alignment: .leading, spacing: 16) {
            LabeledField("Display name", hint: "Buyers and sellers see this name.", problem: form.problems[.displayName]) {
                TextField("", text: $form.displayName)
                    .textContentType(.nickname)
                    .textInputAutocapitalization(.words)
                    .autocorrectionDisabled()
                    .submitLabel(.next)
                    .onSubmit { focus = .email }
                    .modifier(FormFocus(.displayName, $focus, $spokenFocus))
                    .accessibilityLabel(forField: "Display name", problem: form.problems[.displayName])
                    .accessibilityHint("Buyers and sellers see this name.")
            }
            .id(SignupForm.Field.displayName)
            LabeledField("Email", problem: form.problems[.email]) {
                TextField("", text: $form.email)
                    .textContentType(.username) // so that iOS saves it with the password
                    .keyboardType(.emailAddress)
                    .textInputAutocapitalization(.never)
                    .autocorrectionDisabled()
                    .submitLabel(.next)
                    .onSubmit { focus = .password }
                    .modifier(FormFocus(.email, $focus, $spokenFocus))
                    .accessibilityLabel(forField: "Email", problem: form.problems[.email])
            }
            .id(SignupForm.Field.email)
            if form.suggestsLogin, form.problems[.email] != nil {
                LinkButton("Log in with this email", action: logIn)
            }
            LabeledField("Password", hint: "At least 12 characters.", problem: form.problems[.password]) {
                SecureField("", text: $form.password)
                    .textContentType(.newPassword)
                    .submitLabel(.done)
                    .modifier(FormFocus(.password, $focus, $spokenFocus))
                    .accessibilityLabel(forField: "Password", problem: form.problems[.password])
                    .accessibilityHint("At least 12 characters.")
            }
            .id(SignupForm.Field.password)
            country
            confirmation(
                .eligibility, isOn: $form.isEligible,
                "I confirm that I am at least 18 years old and eligible to use Product Exit."
            )
            agreement
            BotCheckView(check: form.botCheck, client: client, action: .signup)
            if let notice = form.botCheck.problem ?? form.notice { NoticeView(text: notice) }
            if form.suggestsLogin, form.problems[.email] == nil {
                LinkButton("Log in with this email", action: logIn)
            }
            SubmitButton(title: "Create account", isWorking: form.isWorking, action: submit)
        }
    }

    private var country: some View {
        Button { destination = .country } label: {
            LabeledField("Country of residence", problem: form.problems[.country]) {
                HStack {
                    Text(form.country?.name ?? "Select a country")
                        .foregroundStyle(form.country == nil ? Color.peTextMuted : .peInk)
                        .frame(maxWidth: .infinity, alignment: .leading)
                    Image(systemName: "chevron.right").foregroundStyle(Color.peTextMuted)
                }
            }
            .contentShape(.rect)
        }
        .buttonStyle(.plain)
        .accessibilityLabel(forField: "Country of residence", problem: form.problems[.country])
        .accessibilityValue(form.country?.name ?? "None selected")
        .accessibilityFocused($spokenFocus, equals: .country)
        .id(SignupForm.Field.country)
    }

    /// Nothing to agree to until it is known which versions are in force.
    @ViewBuilder
    private var agreement: some View {
        switch form.documents {
        case .loading:
            VStack(alignment: .leading, spacing: 8) {
                ProgressView("Loading the Terms")
                if let problem = form.problems[.agreement] { ProblemText(problem) }
            }
            .accessibilityElement(children: .combine)
            .accessibilityFocused($spokenFocus, equals: .agreement)
            .id(SignupForm.Field.agreement)
        case .failed(let message):
            VStack(alignment: .leading, spacing: 8) {
                ProblemText(form.problems[.agreement] ?? "The Terms couldn't load. \(message)")
                    .accessibilityElement(children: .combine)
                    .accessibilityFocused($spokenFocus, equals: .agreement)
                LinkButton("Load the Terms again") { Task { await form.reload() } }
            }
            .id(SignupForm.Field.agreement)
        case .loaded(let documents):
            VStack(alignment: .leading, spacing: 0) {
                confirmation(.agreement, isOn: $form.hasAgreed, "I agree to the Terms and Privacy Policy")
                if let terms = documents.terms {
                    LinkButton("Read the Terms") { destination = .document(terms) }
                }
                if let privacy = documents.privacy {
                    LinkButton("Read the Privacy Policy") { destination = .document(privacy) }
                }
            }
        }
    }

    private func confirmation(_ field: SignupForm.Field, isOn: Binding<Bool>, _ text: String) -> some View {
        VStack(alignment: .leading, spacing: 6) {
            Toggle(isOn: isOn) {
                Text(text).foregroundStyle(Color.peInk).fixedSize(horizontal: false, vertical: true)
            }
            .frame(minHeight: 44)
            .accessibilityLabel(forField: text, problem: form.problems[field])
            .accessibilityFocused($spokenFocus, equals: field)
            if let problem = form.problems[field] { ProblemText(problem).accessibilityHidden(true) }
        }
        .id(field)
    }

    private func submit(_ scroller: ScrollViewProxy) {
        Task {
            await form.submit()
            if let field = form.firstProblem {
                withAnimation(reduceMotion ? nil : .default) { scroller.scrollTo(field, anchor: .center) }
                focus = field.takesTyping ? field : nil
                spokenFocus = field
            }
            lastAnnouncement = form.announcement
            if let announcement = form.announcement { AccessibilityNotification.Announcement(announcement).post() }
        }
    }
}

/// The keyboard's focus and VoiceOver's, together.
private struct FormFocus: ViewModifier {
    let field: SignupForm.Field
    let keyboard: FocusState<SignupForm.Field?>.Binding
    let spoken: AccessibilityFocusState<SignupForm.Field?>.Binding

    init(
        _ field: SignupForm.Field, _ keyboard: FocusState<SignupForm.Field?>.Binding,
        _ spoken: AccessibilityFocusState<SignupForm.Field?>.Binding
    ) {
        self.field = field
        self.keyboard = keyboard
        self.spoken = spoken
    }

    func body(content: Content) -> some View {
        content.focused(keyboard, equals: field).accessibilityFocused(spoken, equals: field)
    }
}

private struct CountryPicker: View {
    @Binding var selection: Country?
    @State private var text = ""
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        let sections = Countries.sections(matching: text, region: Locale.current.region?.identifier)
        ScrollViewReader { scroller in
            List(sections) { section in
                Section(section.title) {
                    // With the section, as the suggested country is in both.
                    ForEach(section.countries) { row($0).id("\(section.id) \($0.code)") }
                }
            }
            .listStyle(.plain)
            .overlay {
                if sections.isEmpty {
                    MessageView(title: "No matches", message: "No country has that name. Try other words.", systemImage: "magnifyingglass")
                }
            }
            .onAppear {
                if let selection, let all = sections.last { scroller.scrollTo("\(all.id) \(selection.code)", anchor: .center) }
            }
        }
        .font(.peBody)
        .searchable(text: $text, placement: .navigationBarDrawer(displayMode: .always), prompt: "Search countries")
        .autocorrectionDisabled()
        .navigationTitle("Country of residence")
        .navigationBarTitleDisplayMode(.inline)
    }

    private func row(_ country: Country) -> some View {
        Button {
            selection = country
            dismiss()
        } label: {
            HStack {
                Text(country.name).foregroundStyle(Color.peInk).frame(maxWidth: .infinity, alignment: .leading)
                if country == selection {
                    Image(systemName: "checkmark").foregroundStyle(Color.brand).accessibilityHidden(true)
                }
            }
            .frame(minHeight: 32) // 44 and more with the row's own margins
            .contentShape(.rect)
        }
        .accessibilityAddTraits(country == selection ? .isSelected : [])
    }
}
