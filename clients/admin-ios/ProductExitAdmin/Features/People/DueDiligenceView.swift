import AdminCore
import ProductExitKit
import SwiftUI
import UniformTypeIdentifiers

/// Assisted due-diligence requests: assign a reviewer, then deliver the report.
struct DueDiligenceView: View {
    let env: AdminEnvironment

    var body: some View {
        LoadedList(
            "Assisted due diligence",
            filters: ServiceRequestStatus.allCases.map { .init(value: ServiceRequestStatus?.some($0), title: $0.title) } + [.init(value: nil, title: "All")],
            initial: ServiceRequestStatus?.some(.requested), empty: { _ in "Nothing here" },
            load: { [client = env.client] in try await DueDiligenceAPI.list(client, status: $0) }
        ) { request, reload in
            RequestCard(env: env, request: request, reload: reload)
        }
    }
}

private struct RequestCard: View {
    let env: AdminEnvironment
    let request: ServiceRequest
    let reload: Reload
    @State private var isAssigning = false
    @State private var isChoosingFile = false
    @State private var fileError: String?
    @State private var confirmation: Confirmation?

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            Text("\(request.reference) · \(request.buyerName)").font(.pe(17, .semibold)).foregroundStyle(Color.peInk)
            FlowLayout {
                Badge(request.status.title, tone: request.status == .delivered ? .green : .amber)
                Badge(request.sellerConsentedAt == nil ? "Waiting for the seller to allow access" : "Seller has allowed access")
            }
            Secondary("Requested \(request.createdAt.day)" + (request.assigneeName.isEmpty ? "" : " · reviewer \(request.assigneeName)"))
            if !request.notes.isEmpty { Prose(request.notes) }
            if request.status == .requested {
                if env.isAdmin { Button("Assign a reviewer…") { isAssigning = true }.buttonStyle(.brand) } else { Secondary("An admin assigns the reviewer.") }
            }
            if request.status == .inProgress {
                Button("Deliver the report…") { isChoosingFile = true }.buttonStyle(.brand)
                Secondary("A PDF, PNG or JPEG.")
            }
            if let fileError { ErrorText(fileError) }
        }
        .card(padding: 16)
        .sheet(isPresented: $isAssigning) { AssignEditor(client: env.client, request: request, reload: reload) }
        .fileImporter(isPresented: $isChoosingFile, allowedContentTypes: [.pdf, .png, .jpeg], onCompletion: chosen)
        .confirmation($confirmation, reload: reload)
    }

    private func chosen(_ result: Result<URL, any Error>) {
        fileError = nil
        do {
            let url = try result.get()
            let isScoped = url.startAccessingSecurityScopedResource()
            defer { if isScoped { url.stopAccessingSecurityScopedResource() } }
            let report = try ReportFile(name: url.lastPathComponent, data: Data(contentsOf: url))
            confirmation = Confirmation(
                title: "Deliver \(report.name)?", message: "\(request.buyerName) gets this report for \(request.reference), and the review is finished.", button: "Deliver report"
            ) { [client = env.client] _ in try await DueDiligenceAPI.deliver(client, id: request.id, report: report) }
        } catch {
            fileError = error is APIError ? error.userMessage : "Couldn't read that file. Choose another."
        }
    }
}

private struct AssignEditor: View {
    let client: APIClient
    let request: ServiceRequest
    let reload: Reload
    @State private var assigneeID: String?

    var body: some View {
        EditorScreen(
            title: "Assign a reviewer", saveTitle: "Assign", isDirty: assigneeID != nil,
            save: { if let assigneeID { try await DueDiligenceAPI.assign(client, id: request.id, assigneeID: assigneeID) } }, reload: reload
        ) {
            Text("\(request.reference) for \(request.buyerName)").headingStyle().foregroundStyle(Color.peInk)
            StaffPicker(client: client, label: "Reviewer", selection: $assigneeID)
        }
    }
}
