import AdminCore
import ProductExitKit
import SwiftUI

/// Picks a staff member by name, where the web asks for an id.
struct StaffPicker: View {
    let client: APIClient
    let label: String
    /// Offers "nobody".
    var none: String?
    @Binding var selection: String?
    @State private var loader: Loader<[StaffUser]>

    init(client: APIClient, label: String, none: String? = nil, selection: Binding<String?>) {
        self.client = client
        self.label = label
        self.none = none
        _selection = selection
        _loader = State(initialValue: Loader { try await StaffUsersAPI.staff(client) })
    }

    var body: some View {
        ZStack {
            switch loader.state {
            case .loading: ProgressView("Loading staff").frame(maxWidth: .infinity, minHeight: 80)
            case .failed(let message):
                VStack(alignment: .leading, spacing: 12) {
                    ErrorText(message)
                    Button("Try again") { Task { await loader.load() } }.buttonStyle(.brand(.outline))
                }
            case .loaded(let staff):
                Choices(
                    label: label,
                    options: (none.map { [.init(value: nil, title: $0)] } ?? []) + staff.map {
                        .init(value: $0.id, title: $0.displayName, detail: "\($0.platformRole.label) · \($0.email)")
                    },
                    selection: $selection
                )
            }
        }
        .task { await loader.loadIfNeeded() }
    }
}
