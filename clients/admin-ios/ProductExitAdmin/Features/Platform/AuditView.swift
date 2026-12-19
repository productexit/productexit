import AdminCore
import ProductExitKit
import SwiftUI

/// Who changed what, newest first.
struct AuditView: View {
    let env: AdminEnvironment
    @State private var filter: AuditFilter
    @State private var isFiltering = false

    init(env: AdminEnvironment, filter: AuditFilter = AuditFilter()) {
        self.env = env
        _filter = State(initialValue: filter)
    }

    var body: some View {
        StaffListScreen(title: "Audit log", scope: "\(filter)", fetch: { [client = env.client, filter] in try await AuditAPI.page(client, filter: filter, cursor: $1) }) {
            VStack(alignment: .leading, spacing: 10) {
                Button(filter.isEmpty ? "Filter…" : "Change filter…", systemImage: "line.3.horizontal.decrease") { isFiltering = true }.buttonStyle(.brand(.outline))
                if !filter.isEmpty {
                    Secondary(summary)
                    Button("Clear filter") { filter = AuditFilter() }.font(.pe(15, .semibold)).frame(minHeight: 44)
                }
            }
        } row: { AuditCard(entry: $0) }
        .sheet(isPresented: $isFiltering) { AuditFilterEditor(filter: $filter) }
    }

    private var summary: String {
        [("By", filter.actorID), ("Action", filter.action), ("On", filter.entity), ("Id", filter.entityID), ("From", filter.from?.day ?? ""), ("To", filter.to?.day ?? "")]
            .filter { !$0.1.isEmpty }.map { "\($0.0): \($0.1)" }.joined(separator: "\n")
    }
}

private struct AuditCard: View {
    let entry: AuditEntry

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            Text(entry.action).font(.peMono(15)).foregroundStyle(Color.peInk).textSelection(.enabled)
            Secondary(entry.createdAt.formatted(date: .abbreviated, time: .standard))
            if let id = entry.actorId { link("By \(entry.actorName)", .user(id)) } else { Secondary("By \(entry.actorName)") }
            if let route = entry.route { link("Open the \(entry.entity.spaced)", route) }
            DisclosureGroup("Details") {
                FactList([Fact("Entity", entry.entity), Fact("Entity id", entry.entityId, isCode: true, canCopy: true), Fact("Data", entry.dataText, isCode: true)])
                    .padding(.top, 8).frame(maxWidth: .infinity, alignment: .leading)
            }
            .font(.pe(15, .semibold))
        }
        .card(padding: 16)
    }

    private func link(_ title: String, _ route: AdminRoute) -> some View {
        NavigationLink(title, value: route).font(.pe(15, .semibold)).frame(minHeight: 44)
    }
}

private struct AuditFilterEditor: View {
    @Binding var filter: AuditFilter
    @State private var draft: AuditFilter
    @Environment(\.dismiss) private var dismiss

    init(filter: Binding<AuditFilter>) {
        _filter = filter
        _draft = State(initialValue: filter.wrappedValue)
    }

    var body: some View {
        NavigationStack {
            ScreenScroll {
                InputField(label: "Action", text: $draft.action, prompt: "user.role_changed", help: "An exact match, such as deal.escrow_funded.", isCode: true)
                InputField(label: "Entity", text: $draft.entity, prompt: "user", isCode: true)
                InputField(label: "Entity id", text: $draft.entityID, isCode: true)
                InputField(label: "Account id of who did it", text: $draft.actorID, isCode: true)
                day("From", $draft.from)
                day("To", $draft.to)
            }
            .screenTitle("Filter")
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button("Cancel") { dismiss() } }
                ToolbarItem(placement: .confirmationAction) { Button("Search") { filter = draft; dismiss() } }
            }
        }
    }

    private func day(_ title: String, _ date: Binding<Date?>) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            Toggle(title, isOn: Binding { date.wrappedValue != nil } set: { date.wrappedValue = $0 ? .now : nil }).tint(.brandFill)
            if let value = date.wrappedValue {
                DatePicker("\(title) day", selection: Binding { value } set: { date.wrappedValue = $0 }, displayedComponents: .date)
            }
        }
    }
}
