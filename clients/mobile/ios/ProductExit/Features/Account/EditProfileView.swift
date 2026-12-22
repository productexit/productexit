import MarketplaceCore
import ProductExitKit
import SwiftUI

/// What other people see: the photo, the name, a few words and qualifications.
struct EditProfileView: View {
    private let session: SessionModel
    private let opener: User
    @State private var draft: ProfileDraft
    @State private var isChoosingPhoto = false
    @State private var isOpeningPhoto = false
    @State private var photo: ChosenPhoto?
    @State private var photoNotice: String?
    @State private var isPhotoSaved = false
    @FocusState private var focus: ProfileDraft.Field?

    /// - Parameter user: who is signed in.
    init(session: SessionModel, user: User) {
        self.session = session
        opener = user
        _draft = State(initialValue: ProfileDraft(session: session, user: user))
    }

    /// As they are now: the photo changes while this is open.
    private var user: User { session.user ?? opener }

    var body: some View {
        ScrollViewReader { scroller in
            FormScreen {
                PageTitle("Your profile", subtitle: "Buyers and sellers see this. Your email stays private.")
                photoSection
                names
                aboutYou
                expertise
                VStack(alignment: .leading, spacing: 12) {
                    if let notice = draft.notice { NoticeView(text: notice) }
                    if draft.isSaved { SuccessLabel("Profile saved.") }
                    SubmitButton(title: "Save profile", isWorking: draft.isWorking) { save(scroller) }
                }
            }
        }
        .asksBeforeLeaving(draft.hasChanges)
        .task { await draft.load() }
        .choosesPhoto(isPresented: $isChoosingPhoto, isOpening: $isOpeningPhoto) { result in
            switch result {
            case .success(let chosen): photo = chosen
            case .failure(let failure):
                photoNotice = failure.message
                announce(failure.message)
            }
        }
        .navigationDestination(item: $photo) { photo in
            CropPhotoView(session: session, photo: photo) {
                isPhotoSaved = true
                announce("Photo saved.")
            }
        }
    }

    private var photoSection: some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack(spacing: 16) {
                ProfileAvatar(user: user, size: 72)
                VStack(alignment: .leading, spacing: 0) {
                    LinkButton(user.avatarUrl.isEmpty ? "Add a photo" : "Change photo") {
                        photoNotice = nil
                        isPhotoSaved = false
                        isChoosingPhoto = true
                    }
                    Text("People trust a clear picture of your face.").font(.peSmall).foregroundStyle(Color.peTextSecondary)
                }
            }
            if isOpeningPhoto { ProgressView("Opening the photo").font(.peSmall) }
            if let photoNotice { NoticeView(text: photoNotice) }
            if isPhotoSaved { SuccessLabel("Photo saved.") }
        }
    }

    private var names: some View {
        VStack(alignment: .leading, spacing: 16) {
            name("First name", .firstName, text: $draft.firstName, type: .givenName) { focus = .lastName }
            name("Last name", .lastName, text: $draft.lastName, type: .familyName) { focus = nil }
        }
    }

    private func name(
        _ label: String, _ field: ProfileDraft.Field, text: Binding<String>, type: UITextContentType, next: @escaping () -> Void
    ) -> some View {
        LabeledField(label, problem: draft.problems[field]) {
            TextField("", text: text)
                .textContentType(type)
                .textInputAutocapitalization(.words)
                .autocorrectionDisabled()
                .submitLabel(field == .firstName ? .next : .done)
                .onSubmit(next)
                .focused($focus, equals: field)
                .accessibilityLabel(forField: label, problem: draft.problems[field])
        }
        .id(field)
    }

    private var aboutYou: some View {
        LabeledField("About you", hint: draft.aboutHint, problem: draft.problems[.about]) {
            TextField(
                "", text: $draft.about, prompt: Text("What you build, what you're looking for, and how you work."), axis: .vertical
            )
            .lineLimit(5...12)
            .focused($focus, equals: .about)
            .accessibilityLabel(forField: "About you", problem: draft.problems[.about])
            .accessibilityHint(draft.aboutHint)
        }
        .id(ProfileDraft.Field.about)
    }

    private var expertise: some View {
        VStack(alignment: .leading, spacing: 8) {
            LabeledField(
                "Expertise", hint: "Skills, roles or credentials. Up to \(ProfileDraft.maxExpertise).", problem: draft.problems[.expertise]
            ) {
                HStack {
                    TextField("", text: $draft.qualification, prompt: Text("Full-stack engineering"))
                        .submitLabel(.done)
                        .onSubmit(add)
                        .focused($focus, equals: .expertise)
                        .accessibilityLabel(forField: "Add to your expertise", problem: draft.problems[.expertise])
                    LinkButton("Add", action: add)
                        .accessibilityLabel("Add to your expertise")
                }
            }
            FlowLayout(spacing: 8) {
                ForEach(draft.expertise, id: \.self) { item in
                    Button { draft.removeQualification(item) } label: {
                        HStack(spacing: 8) {
                            Text(item).multilineTextAlignment(.leading)
                            Image(systemName: "xmark").imageScale(.small).foregroundStyle(Color.peTextMuted)
                        }
                        .font(.peSmall)
                        .foregroundStyle(Color.peInk)
                        .padding(.horizontal, 14)
                        .frame(minHeight: 44)
                        .background(Color.brandTint, in: .rect(cornerRadius: 22))
                        .contentShape(.rect)
                    }
                    .buttonStyle(.plain)
                    .accessibilityLabel("Remove \(item)")
                }
            }
        }
        .id(ProfileDraft.Field.expertise)
    }

    private func add() {
        let isEmpty = draft.qualification.isEmpty
        draft.addQualification()
        announce(draft.problems[.expertise])
        focus = isEmpty ? nil : .expertise // ready for the next
    }

    private func save(_ scroller: ScrollViewProxy) {
        Task {
            if await draft.save() {
                focus = nil
                announce("Profile saved.")
            } else {
                if let field = draft.firstProblem { scroller.scrollTo(field, anchor: .center) }
                focus = draft.firstProblem
                announce(draft.announcement)
            }
        }
    }
}
