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

/// When the digest and the seller reports go out, who gets the digest, and the pages visitors signed up on.
struct NewsletterView: View {
    let env: AdminEnvironment
    @State private var editing: WeeklyEmail?
    @State private var queuing: WeeklyEmail?
    @State private var tested: [WeeklyEmailKind: String] = [:]
    @State private var confirmation: Confirmation?

    private struct Values: Sendable {
        let reach: NewsletterOverview
        let weekly: WeeklyEmails
    }

    var body: some View {
        LoadedScreen("Weekly emails") { [client = env.client] in
            async let reach = NewsletterAPI.overview(client)
            async let weekly = WeeklyEmailsAPI.overview(client)
            return try await Values(reach: reach, weekly: weekly)
        } content: { (state: Values, reload) in
            ScreenScroll {
                ForEach(state.weekly.emails.filter { $0.kind != .unknown }) { email in card(email) }
                if !state.weekly.sends.isEmpty {
                    SectionCard(title: "Queued and recent") {
                        ForEach(state.weekly.sends) { send in row(send) }
                    }
                }
                SectionCard(title: "Digest readers") {
                    FactList([
                        Fact("Would get the next issue", state.reach.nextIssueRecipients.formatted()),
                        Fact("Last issue", state.reach.lastIssue.map { "\($0.recipients.formatted()) people, \($0.week)" } ?? "None yet"),
                    ])
                }
                SectionCard(title: "Visitor signups by page") {
                    if state.reach.sources.isEmpty {
                        Secondary("No visitor has signed up yet.")
                    } else {
                        FactList(state.reach.sources.map { Fact($0.name, $0.summary) })
                        Secondary("Signups that are never confirmed are deleted after 30 days.")
                    }
                }
            }
            .sheet(item: $editing) { WeeklyTimeEditor(client: env.client, email: $0, reload: reload) }
            .sheet(item: $queuing) { QueueEmailEditor(client: env.client, email: $0, reload: reload) }
            .confirmation($confirmation, reload: reload)
        }
    }

    private func card(_ email: WeeklyEmail) -> some View {
        SectionCard(title: email.kind.title) {
            FactList([Fact("Every week", email.time), Fact("Would go out now", email.recipients.formatted())])
            Button("Change weekly time") { editing = email }.buttonStyle(.brand(.outline))
            Button("Queue one") { queuing = email }.buttonStyle(.brand(.outline))
            ActionButton("Send me a test") { tested[email.kind] = try await WeeklyEmailsAPI.sendTest(env.client, email.kind) }
            if let result = tested[email.kind] { Notice(result, tone: .good) }
        }
    }

    private func row(_ send: ScheduledEmail) -> some View {
        VStack(alignment: .leading, spacing: 6) {
            Text(send.kind.title).font(.pe(16, .semibold)).foregroundStyle(Color.peInk)
            Secondary("\(send.sendAt.moment). \(send.result)")
            if !send.note.isEmpty { Secondary(send.note) }
            if send.canCancel {
                Button("Cancel…") {
                    confirmation = Confirmation(title: "Cancel this send?", message: "\(send.kind.title), \(send.sendAt.moment).", button: "Cancel it", isDestructive: true) { _ in
                        try await WeeklyEmailsAPI.cancel(env.client, id: send.id)
                    }
                }
                .buttonStyle(.brand(.outline))
            }
        }
    }
}

private struct WeeklyTimeEditor: View {
    let client: APIClient
    let email: WeeklyEmail
    let reload: Reload
    @State private var enabled: Bool
    @State private var weekday: Int
    @State private var hour: Int

    init(client: APIClient, email: WeeklyEmail, reload: @escaping Reload) {
        self.client = client
        self.email = email
        self.reload = reload
        _enabled = State(initialValue: email.enabled)
        _weekday = State(initialValue: email.weekday)
        _hour = State(initialValue: email.hour)
    }

    var body: some View {
        EditorScreen(
            title: email.kind.title, isDirty: enabled != email.enabled || weekday != email.weekday || hour != email.hour,
            save: { try await WeeklyEmailsAPI.setSchedule(client, email.kind, enabled: enabled, weekday: weekday, hour: hour) },
            reload: reload
        ) {
            Toggle("Send it every week", isOn: $enabled).tint(.brandFill)
            if enabled {
                Picker("Day", selection: $weekday) { ForEach(0..<7, id: \.self) { Text(WeeklyEmail.weekdays[$0]) } }
                Picker("Time", selection: $hour) { ForEach(0..<24, id: \.self) { Text(WeeklyEmail.hourLabel($0)) } }
                Secondary(email.kind == .digest ? "In UTC." : "In each seller’s own time zone.")
            }
            if email.kind == .digest, !enabled || weekday != 1 {
                Notice("The signup forms on the site tell visitors that the digest comes every Monday.", tone: .warning)
            }
        }
    }
}

private struct QueueEmailEditor: View {
    let client: APIClient
    let email: WeeklyEmail
    let reload: Reload
    @State private var sendAt = Date.now.addingTimeInterval(3600)

    var body: some View {
        EditorScreen(
            title: "Queue \(email.kind.title.lowercased())", saveTitle: "Queue", isDirty: false, savesUnchanged: true,
            save: { try await WeeklyEmailsAPI.queue(client, email.kind, at: sendAt) },
            reload: reload
        ) {
            DatePicker("Date and time", selection: $sendAt, in: Date.now...)
            Secondary("Built when it goes out, so it has that day’s figures. At most one a day.")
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
