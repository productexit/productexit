import ProductExitKit
import SwiftUI

/// A screen with a form or a few words on it, as wide as is easy to read.
struct FormScreen<Content: View>: View {
    @ViewBuilder let content: Content

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 24) { content }
                .frame(maxWidth: 480, alignment: .leading)
                .padding(24)
                .frame(maxWidth: .infinity)
        }
        .scrollDismissesKeyboard(.interactively)
        .background(Color.peSurface.ignoresSafeArea())
        .navigationBarTitleDisplayMode(.inline)
        .font(.peBody)
    }
}

/// Something worked.
struct SuccessLabel: View {
    private let text: String

    init(_ text: String) { self.text = text }

    var body: some View {
        Label(text, systemImage: "checkmark.circle.fill")
            .font(.peSmall)
            .foregroundStyle(Color.peSuccess)
            .fixedSize(horizontal: false, vertical: true)
    }
}

/// Has VoiceOver say it. Nothing when nil.
@MainActor
func announce(_ text: String?) {
    if let text { AccessibilityNotification.Announcement(text).post() }
}

extension View {
    /// For a pushed screen: while `hasChanges`, going back or closing the sheet around it asks first.
    func asksBeforeLeaving(_ hasChanges: Bool) -> some View { modifier(AsksBeforeLeaving(hasChanges: hasChanges)) }
}

extension View {
    /// For a pushed screen: no way back, and no closing the sheet around it, until something has had its answer.
    func staysWhile(_ isWorking: Bool) -> some View {
        navigationBarBackButtonHidden(isWorking).interactiveDismissDisabled(isWorking)
    }
}

private struct AsksBeforeLeaving: ViewModifier {
    let hasChanges: Bool
    @State private var isAsking = false
    @Environment(\.dismiss) private var dismiss

    func body(content: Content) -> some View {
        content
            .navigationBarBackButtonHidden(hasChanges) // and the swipe with it
            .interactiveDismissDisabled(hasChanges)
            .toolbar {
                if hasChanges {
                    ToolbarItem(placement: .topBarLeading) {
                        Button { isAsking = true } label: { Label("Back", systemImage: "chevron.backward") }
                            .confirmationDialog("Leave without saving?", isPresented: $isAsking, titleVisibility: .visible) {
                                Button("Discard changes", role: .destructive) { dismiss() }
                                Button("Keep editing", role: .cancel) {}
                            }
                    }
                }
            }
    }
}
