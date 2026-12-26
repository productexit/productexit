import MarketplaceCore
import ProductExitKit
import SwiftUI

/// Asks for a copy of everything Product Exit holds about them, and hands it over.
struct YourDataView: View {
    @State private var export: DataExport
    @State private var isSharing = false

    init(session: SessionModel, user: User) { _export = State(initialValue: DataExport(session: session, user: user)) }

    var body: some View {
        FormScreen {
            PageTitle("Download your data", subtitle: "A ZIP of JSON files with what we hold about you.")
            Text("Your profile and settings, products and listings, offers, bids, your side of deals, conversations, NDA signatures, reviews, notifications and purchases, and the files you uploaded. Other people's email addresses are never included.")
                .foregroundStyle(Color.peTextSecondary)
            VStack(alignment: .leading, spacing: 12) {
                if let notice = export.notice { NoticeView(text: notice) }
                content
            }
        }
        .task(id: export.step == .building) { await export.watch() }
        .onChange(of: export.step) { _, step in
            if case .ready = step { announce("Your copy is ready.") }
        }
        .onDisappear { export.leave() }
        .sheet(isPresented: $isSharing) {
            if case .ready(let file) = export.step {
                ShareSheet(item: file) { isDone in
                    isSharing = false
                    if isDone { export.shared() }
                }
                .presentationDetents([.medium, .large])
            }
        }
    }

    @ViewBuilder
    private var content: some View {
        switch export.step {
        case .none:
            request
        case .building:
            VStack(alignment: .leading, spacing: 8) {
                ProgressView("Building your copy")
                Text("This usually takes a few minutes. You can leave: come back here, or use the link we email you.")
                    .font(.peSmall)
                    .foregroundStyle(Color.peTextSecondary)
            }
            .card()
        case .ready:
            SuccessLabel("Your copy is ready.")
            Button("Save or share the ZIP") { isSharing = true }.buttonStyle(.brand)
        case .shared:
            SuccessLabel("Done. The copy has been removed from this app.")
            Button("Get the same copy again", action: export.fetchAgain).buttonStyle(.brand(.outline))
            request
        case .unstored:
            Button("Try again", action: export.fetchAgain).buttonStyle(.brand)
        }
    }

    @ViewBuilder
    private var request: some View {
        PasswordEntry(text: $export.password, submit: ask)
        SubmitButton(title: "Request my data", isWorking: export.isWorking, action: ask)
        Text("You can ask once a day.").font(.peSmall).foregroundStyle(Color.peTextSecondary)
    }

    private func ask() {
        Task {
            await export.request()
            announce(export.notice ?? "Building your copy.")
        }
    }
}
