import MarketplaceCore
import ProductExitKit
import SwiftUI

/// Saves a search, in Browse and on category pages (`SaveSearchOffer` says when and in what words). Signed out, they
/// sign in first.
struct SaveSearchButton: View {
    let title: String
    let filter: ListingFilter
    let categoryName: (String) -> String
    @Environment(SavedSearches.self) private var searches
    @Environment(SignInPrompt.self) private var signInPrompt
    @State private var form: SavedSearchForm?

    var body: some View {
        Button {
            signInPrompt.require { form = SavedSearchForm(new: filter, searches: searches, categoryName: categoryName) }
        } label: {
            Label(title, systemImage: "bookmark")
                .font(.pe(15, .semibold, relativeTo: .subheadline))
                .frame(minHeight: 44)
                .contentShape(.rect)
        }
        .buttonStyle(.plain)
        .foregroundStyle(Color.brand)
        .accessibilityHint("Emails you when a new listing matches")
        .sheet(item: $form) { SaveSearchSheet(form: $0) }
    }
}

extension SavedSearchForm: @retroactive Identifiable {}

/// Saving a search, or renaming one and changing how often it emails.
struct SaveSearchSheet: View {
    let form: SavedSearchForm
    @Environment(\.dismiss) private var dismiss
    @Environment(AppNavigation.self) private var navigator
    @FocusState private var focus: SavedSearchForm.Field?
    @AccessibilityFocusState private var resultFocused: Bool
    @State private var isAsking = false

    var body: some View {
        @Bindable var form = form
        NavigationStack {
            FormScreen {
                if form.isNew, form.saved != nil {
                    saved
                } else {
                    fields(name: $form.name, frequency: $form.frequency)
                }
            }
            .navigationTitle(form.isNew ? "Save this search" : "Edit saved search")
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    if form.saved == nil {
                        Button("Cancel") { if form.hasChanges { isAsking = true } else { dismiss() } }
                            .confirmationDialog("Discard your changes?", isPresented: $isAsking, titleVisibility: .visible) {
                                Button("Discard changes", role: .destructive) { dismiss() }
                                Button("Keep editing", role: .cancel) {}
                            }
                    }
                }
                if form.saved != nil {
                    ToolbarItem(placement: .confirmationAction) { Button("Done") { dismiss() } }
                }
            }
        }
        .interactiveDismissDisabled(form.hasChanges || form.isWorking)
    }

    private var saved: some View {
        VStack(alignment: .leading, spacing: 12) {
            SuccessLabel("Saved. We'll tell you when a new listing matches.")
                .accessibilityFocused($resultFocused)
            Text("It's in Saved, under Searches, where you can change how often we email you.")
                .foregroundStyle(Color.peTextSecondary)
                .fixedSize(horizontal: false, vertical: true)
            Button("Your saved searches") {
                dismiss()
                navigator.open(SaveSearchOffer.savedSearches)
            }
            .buttonStyle(.brand(.outline))
            .accessibilityHint("Opens Saved, at Searches")
        }
        .onAppear { resultFocused = true }
    }

    @ViewBuilder
    private func fields(name: Binding<String>, frequency: Binding<AlertFrequency>) -> some View {
        VStack(alignment: .leading, spacing: 6) {
            Text("Name").font(.pe(15, .semibold, relativeTo: .subheadline)).foregroundStyle(Color.peInk)
            TextField("Name", text: name, axis: .vertical)
                .focused($focus, equals: .name)
                .textFieldStyle(.roundedBorder)
                .submitLabel(.done)
                .accessibilityLabel("Name")
            if let problem = form.problems[.name] { ProblemText(problem) }
        }
        VStack(alignment: .leading, spacing: 6) {
            Text("Email me").font(.pe(15, .semibold, relativeTo: .subheadline)).foregroundStyle(Color.peInk).accessibilityHidden(true)
            VStack(spacing: 0) {
                ForEach(AlertFrequency.choices, id: \.self) { choice in
                    let isOn = frequency.wrappedValue == choice
                    Button { frequency.wrappedValue = choice } label: {
                        HStack {
                            Text(choice.label ?? choice.rawValue).foregroundStyle(Color.peInk)
                            Spacer(minLength: 12)
                            if isOn { Image(systemName: "checkmark").foregroundStyle(Color.brand).accessibilityHidden(true) }
                        }
                        .frame(minHeight: 44)
                        .contentShape(.rect)
                    }
                    .buttonStyle(.plain)
                    .accessibilityLabel(choice.label ?? choice.rawValue)
                    .accessibilityAddTraits(isOn ? .isSelected : [])
                    .accessibilityHint("Email me")
                    if choice != AlertFrequency.choices.last { Hairline() }
                }
            }
            if let problem = form.problems[.frequency] { ProblemText(problem) }
        }
        VStack(alignment: .leading, spacing: 12) {
            if let notice = form.notice { NoticeView(text: notice) }
            SubmitButton(title: form.isNew ? "Save search" : "Save changes", isWorking: form.isWorking) { save() }
        }
    }

    private func save() {
        Task {
            if await form.save() {
                focus = nil
                if form.isNew {
                    announce("Saved. We'll tell you when a new listing matches.")
                } else {
                    announce("Saved.")
                    dismiss()
                }
            } else {
                focus = form.firstProblem == .name ? .name : nil
                announce(form.firstProblem.flatMap { form.problems[$0] } ?? form.notice)
            }
        }
    }
}
