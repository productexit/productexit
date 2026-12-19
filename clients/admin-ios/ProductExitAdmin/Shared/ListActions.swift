import AdminCore
import ProductExitKit
import SwiftUI

/// What a row may ask its screen to do. The screen holds the sheet: a row goes away when its item is dealt with, by
/// anyone, and would take the sheet and its message along.
@MainActor
struct ListActions {
    struct Form: Identifiable {
        let id = UUID()
        let view: AnyView
    }

    let reload: Reload
    let confirm: (Confirmation) -> Void
    let present: (Form) -> Void

    func edit(_ form: some View) { present(Form(view: AnyView(form))) }
}

extension View {
    /// Holds the sheets for the rows inside. Put it on something that outlives them.
    func hostsSheets(confirmation: Binding<Confirmation?>, form: Binding<ListActions.Form?>, reload: @escaping Reload) -> some View {
        self.confirmation(confirmation, reload: reload).sheet(item: form) { $0.view }
    }

    /// A filter that stays put while what it filters loads, or fails to.
    func filterBar(@ViewBuilder _ bar: () -> some View) -> some View {
        safeAreaInset(edge: .top, spacing: 0) {
            bar().frame(maxWidth: 720).padding(.horizontal, 20).padding(.vertical, 8).frame(maxWidth: .infinity).background(Color.pePage)
        }
    }

    /// Marks the one thing somebody came here for.
    func focused(_ isFocused: Bool) -> some View {
        overlay { if isFocused { RoundedRectangle(cornerRadius: 16).strokeBorder(Color.brand, lineWidth: 2) } }
            .accessibilityHint(isFocused ? "From your inbox" : "")
    }
}

extension Array where Element: Identifiable, Element.ID == String {
    /// With the one somebody came for at the top.
    func leading(with id: String?) -> Self {
        guard let id, let index = firstIndex(where: { $0.id == id }) else { return self }
        var rest = self
        rest.insert(rest.remove(at: index), at: 0)
        return rest
    }
}
