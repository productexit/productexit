import MarketplaceCore
import ProductExitKit
import SwiftUI

/// Their saved searches: open one in Browse, change its name or alerts, or delete it.
struct SavedSearchesView: View {
    @Environment(SavedSearches.self) private var searches
    @Environment(\.openInBrowse) private var openInBrowse
    @State private var editing: SavedSearchForm?
    @State private var deleting: SavedSearch?
    @AccessibilityFocusState private var introFocused: Bool

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 18) {
                Text(intro)
                    .font(.peBody)
                    .foregroundStyle(Color.peTextSecondary)
                    .fixedSize(horizontal: false, vertical: true)
                    .accessibilityFocused($introFocused)
                if let error = searches.reloadError {
                    Label("Couldn't refresh. \(error)", systemImage: "exclamationmark.triangle")
                        .font(.peSmall)
                        .foregroundStyle(Color.peDanger)
                }
                content
            }
            .padding(20)
            .frame(maxWidth: 680)
            .frame(maxWidth: .infinity)
        }
        .refreshable { await searches.load() }
        .task { await searches.loadIfStale() }
        .sheet(item: $editing) { SaveSearchSheet(form: $0) }
        .confirmationDialog(
            "Delete “\(deleting?.name ?? "")”?", isPresented: isDeleting, titleVisibility: .visible, presenting: deleting
        ) { search in
            Button("Delete", role: .destructive) {
                Task {
                    if await searches.delete(search) {
                        announce("Deleted “\(search.name)”.")
                        introFocused = true // its row is gone
                    }
                }
            }
            Button("Keep it", role: .cancel) {}
        } message: { _ in
            Text("You'll stop getting emails about new listings that match it.")
        }
    }

    private var intro: String {
        var text = "Save the filters you use in Browse and we'll email you when a new listing matches."
        if let limit = searches.limits.savedSearches {
            text += " The free plan keeps \(limit) with daily or weekly alerts."
        }
        return text
    }

    private var isDeleting: Binding<Bool> {
        Binding(get: { deleting != nil }, set: { if !$0 { deleting = nil } })
    }

    @ViewBuilder
    private var content: some View {
        switch searches.state {
        case .loading:
            ProgressView("Loading").frame(maxWidth: .infinity).padding(.top, 40)
        case .failed(let message):
            MessageCard(title: "Couldn't load your saved searches", message: message, systemImage: "exclamationmark.triangle") {
                await searches.load()
            }
        case .loaded(let list) where list.isEmpty:
            MessageCard(
                title: "No saved searches yet",
                message: "Filter Browse by category, price or metrics, then choose “Save this search”. We'll email you when a new listing matches.",
                systemImage: "bookmark", actionTitle: "Go to Browse"
            ) { openInBrowse(ListingFilter()) }
        case .loaded(let list):
            VStack(spacing: 12) {
                ForEach(list) { search in
                    SavedSearchRow(
                        search: search, pausedReason: search.pausedReason(limit: searches.limits.savedSearches),
                        isDeleting: searches.working.contains(search.id), problem: searches.problems[search.id],
                        open: { openInBrowse(search.filter) },
                        edit: { editing = SavedSearchForm(editing: search, searches: searches) },
                        delete: { searches.clearProblem(search.id); deleting = search }
                    )
                }
            }
        }
    }
}

private struct SavedSearchRow: View {
    let search: SavedSearch
    let pausedReason: String?
    let isDeleting: Bool
    let problem: String?
    let open: () -> Void
    let edit: () -> Void
    let delete: () -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            VStack(alignment: .leading, spacing: 4) {
                Text(search.name).headingStyle(18).foregroundStyle(Color.peInk)
                Text([search.alertFrequency.label, search.lastAlert()].compactMap(\.self).joined(separator: " · "))
                    .font(.peSmall)
                    .foregroundStyle(Color.peTextSecondary)
            }
            .accessibilityElement(children: .combine)
            if let pausedReason {
                Label(pausedReason, systemImage: "pause.circle")
                    .font(.peSmall)
                    .foregroundStyle(Color.peInk)
                    .padding(10)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .background(Color.yellow.opacity(0.16), in: .rect(cornerRadius: 10))
            }
            HStack(spacing: 20) {
                Button("Open in Browse", action: open).frame(minHeight: 44)
                    .accessibilityHint("Runs this search in Browse")
                Button("Edit", action: edit).frame(minHeight: 44)
                    .accessibilityLabel("Edit \(search.name)")
                Spacer()
                if isDeleting {
                    ProgressView().accessibilityLabel("Deleting")
                } else {
                    Button("Delete", role: .destructive, action: delete).frame(minHeight: 44)
                        .accessibilityLabel("Delete \(search.name)")
                }
            }
            .font(.pe(15, .semibold, relativeTo: .subheadline))
            if let problem { ProblemText(problem) }
        }
        .card()
    }
}
