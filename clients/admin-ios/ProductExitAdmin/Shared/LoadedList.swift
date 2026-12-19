import AdminCore
import ProductExitKit
import SwiftUI

/// A list the server sends whole, behind a filter. A new filter asks again.
struct LoadedList<Filter: Hashable & Sendable, Item: Identifiable & Sendable, Row: View, Top: View>: View {
    let title: String
    let label: String
    let filters: [FilterChips<Filter>.Option]
    let empty: (Filter) -> String
    let load: @Sendable (Filter) async throws -> [Item]
    let row: (Item, @escaping Reload) -> Row
    let top: Top
    @State private var filter: Filter

    init(
        _ title: String, label: String = "Status", filters: [FilterChips<Filter>.Option], initial: Filter, empty: @escaping (Filter) -> String,
        load: @escaping @Sendable (Filter) async throws -> [Item], @ViewBuilder top: () -> Top = { EmptyView() },
        @ViewBuilder row: @escaping (Item, @escaping Reload) -> Row
    ) {
        self.title = title
        self.label = label
        self.filters = filters
        self.empty = empty
        self.load = load
        self.row = row
        self.top = top()
        _filter = State(initialValue: initial)
    }

    var body: some View {
        LoadedScreen(title) { [load, filter] in try await load(filter) } content: { items, reload in
            ScreenScroll {
                top
                if items.isEmpty { EmptyCard(title: empty(filter)) }
                LazyVStack(spacing: 12) { ForEach(items) { row($0, reload) } }
            }
        }
        .id(filter)
        .safeAreaInset(edge: .top, spacing: 0) {
            if !filters.isEmpty {
                FilterChips(label: label, options: filters, selection: $filter)
                    .frame(maxWidth: 720)
                    .padding(.horizontal, 20)
                    .padding(.vertical, 8)
                    .frame(maxWidth: .infinity)
                    .background(Color.pePage)
            }
        }
    }
}
