import AdminCore
import ProductExitKit
import SwiftUI

/// A list the server sends whole, behind a filter. A new filter asks again.
struct LoadedList<Filter: Hashable & Sendable, Item: Identifiable & Sendable, Row: View, Top: View>: View where Item.ID == String {
    let title: String
    let label: String
    let filters: [FilterChips<Filter>.Option]
    let empty: (Filter) -> String
    let load: @Sendable (Filter) async throws -> [Item]
    let row: (Item, ListActions) -> Row
    /// What somebody tapped in the inbox to get here.
    let focusID: String?
    let top: Top
    @State private var filter: Filter
    @State private var confirmation: Confirmation?
    @State private var form: ListActions.Form?

    init(
        _ title: String, label: String = "Status", filters: [FilterChips<Filter>.Option], initial: Filter, focusID: String? = nil, empty: @escaping (Filter) -> String,
        load: @escaping @Sendable (Filter) async throws -> [Item], @ViewBuilder top: () -> Top = { EmptyView() },
        @ViewBuilder row: @escaping (Item, ListActions) -> Row
    ) {
        self.title = title
        self.label = label
        self.filters = filters
        self.empty = empty
        self.load = load
        self.row = row
        self.focusID = focusID
        self.top = top()
        _filter = State(initialValue: initial)
    }

    var body: some View {
        LoadedScreen(title) { [load, filter] in try await load(filter) } content: { items, reload in
            ScreenScroll {
                top
                if items.isEmpty { EmptyCard(title: empty(filter)) }
                let actions = ListActions(reload: reload, confirm: { confirmation = $0 }, present: { form = $0 })
                LazyVStack(spacing: 12) { ForEach(items.leading(with: focusID)) { row($0, actions).focused($0.id == focusID) } }
            }
            .hostsSheets(confirmation: $confirmation, form: $form, reload: reload)
        }
        .id(filter)
        .filterBar { if !filters.isEmpty { FilterChips(label: label, options: filters, selection: $filter) } }
    }
}
