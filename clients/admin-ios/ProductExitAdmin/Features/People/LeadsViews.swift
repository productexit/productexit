import AdminCore
import ProductExitKit
import SwiftUI

/// Visitors who asked the calculator for a report.
struct ValuationLeadsView: View {
    let env: AdminEnvironment

    var body: some View {
        StaffListScreen(title: "Valuation leads", fetch: { [client = env.client] in try await ValuationLeadsAPI.page(client, cursor: $1) }) {
            Secondary("Only email people who opted in to marketing for anything beyond the report.")
        } row: { (lead: ValuationLead) in
            VStack(alignment: .leading, spacing: 8) {
                Text(lead.email).font(.pe(16, .semibold)).foregroundStyle(Color.peInk).textSelection(.enabled)
                FactList([Fact("Estimate", lead.estimate), Fact("MRR", lead.mrr)])
                FlowLayout {
                    Badge(lead.consentMarketing ? "Marketing: opted in" : "Marketing: no", tone: lead.consentMarketing ? .green : .neutral)
                    if lead.convertedUserId != nil { Badge("Signed up", tone: .brand) }
                }
                Secondary(lead.createdAt.day)
                if let id = lead.convertedUserId { NavigationLink("Open account", value: AdminRoute.user(id)).font(.pe(15, .semibold)).frame(minHeight: 44) }
            }
            .card(padding: 16)
        }
    }
}

/// Who gets the weekly digest, and the pages visitors signed up on.
struct NewsletterView: View {
    let env: AdminEnvironment

    var body: some View {
        LoadedScreen("Weekly digest") { [client = env.client] in try await NewsletterAPI.overview(client) } content: { state, _ in
            ScreenScroll {
                SectionCard(title: "Reach") {
                    FactList([
                        Fact("Would get the next issue", state.nextIssueRecipients.formatted()),
                        Fact("Last issue", state.lastIssue.map { "\($0.recipients.formatted()) people, \($0.week)" } ?? "None yet"),
                    ])
                }
                SectionCard(title: "Visitor signups by page") {
                    if state.sources.isEmpty {
                        Secondary("No visitor has signed up yet.")
                    } else {
                        FactList(state.sources.map { Fact($0.name, $0.summary) })
                        Secondary("Signups that are never confirmed are deleted after 30 days.")
                    }
                }
            }
        }
    }
}

/// Waitlist mode, how many joined, and the export.
struct WaitlistView: View {
    let env: AdminEnvironment
    @State private var confirmation: Confirmation?

    var body: some View {
        LoadedScreen("Waitlist") { [client = env.client] in try await WaitlistAPI.status(client) } content: { state, reload in
            ScreenScroll {
                SectionCard(title: state.enabled ? "Waitlist mode is on" : "Waitlist mode is off") {
                    Secondary("While it is on, the home page and marketplace ask visitors to join the waitlist. Listings, sign-in, sign-up and the admin portal keep working.")
                    Button(state.enabled ? "Turn off…" : "Turn on…") {
                        confirmation = Confirmation(
                            title: state.enabled ? "Turn waitlist mode off?" : "Turn waitlist mode on?",
                            message: state.enabled ? "Visitors see the home page and marketplace at once." : "Visitors to the home page and marketplace are asked to join the waitlist instead, at once.",
                            button: state.enabled ? "Turn off" : "Turn on"
                        ) { _ in try await WaitlistAPI.setEnabled(env.client, !state.enabled) }
                    }
                    .buttonStyle(.brand(.outline))
                }
                SectionCard(title: state.count == 1 ? "1 person has joined" : "\(state.count.formatted()) people have joined") {
                    if state.count > 0 { ExportButton(title: "Export CSV", filename: "waitlist.csv") { try await WaitlistAPI.csv(env.client) } }
                }
            }
            .confirmation($confirmation, reload: reload)
        }
    }
}

/// Downloads a file, then offers the share sheet.
struct ExportButton: View {
    let title: String
    let filename: String
    let load: @MainActor () async throws -> Data
    @State private var file: URL?
    @State private var isLoading = false
    @State private var error: String?
    @State private var hasLeft = false

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            if let file {
                ShareLink(item: file) { Label("Share \(filename)", systemImage: "square.and.arrow.up") }.buttonStyle(.brand(.outline))
            } else {
                Button(isLoading ? "Preparing…" : title, action: export)
                .buttonStyle(.brand(.outline))
            }
            if let error { ErrorText(error) }
        }
        .onAppear { hasLeft = false }
        .onDisappear {
            hasLeft = true
            if let file { DocumentButton.discard(file) }
            file = nil
        }
    }

    private func export() {
        guard !isLoading else { return }
        isLoading = true
        error = nil
        Task {
            defer { isLoading = false }
            do {
                let data = try await load()
                if !hasLeft { file = try DocumentButton.store(data, as: filename) }
            } catch is CancellationError {
            } catch {
                self.error = error.userMessage
            }
        }
    }
}
