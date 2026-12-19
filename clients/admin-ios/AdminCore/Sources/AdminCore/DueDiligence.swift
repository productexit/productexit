import Foundation
import ProductExitKit

public enum ServiceRequestStatus: String, CaseIterable, Identifiable, ServerEnum {
    case requested, delivered, cancelled, unknown
    case inProgress = "in_progress"
    /// The web's filters.
    public static var allCases: [ServiceRequestStatus] { [.requested, .inProgress, .delivered] }
    public var id: Self { self }
    public var title: String {
        switch self {
        case .requested: "Requested"
        case .inProgress: "In progress"
        case .delivered: "Delivered"
        case .cancelled: "Cancelled"
        case .unknown: "Unknown"
        }
    }
}

/// A buyer's paid, assisted due-diligence review.
public struct ServiceRequest: Decodable, Equatable, Identifiable, Sendable {
    public let id: String
    public let status: ServiceRequestStatus
    public let assigneeId: String?
    public let sellerConsentedAt: Date?
    public let createdAt: Date
    public let notes: String
    public let buyerName: String
    public let assigneeName: String
    public let dealNumber: Int

    /// The server sends this list under Go's field names, so either spelling is read.
    public init(from decoder: any Decoder) throws {
        let box = try AnyCaseContainer(decoder)
        id = try box.get("id")
        status = try box.get("status")
        assigneeId = try box.find("assigneeId")
        sellerConsentedAt = try box.find("sellerConsentedAt")
        createdAt = try box.get("createdAt")
        notes = try box.get("notes")
        buyerName = try box.get("buyerName")
        assigneeName = try box.get("assigneeName")
        dealNumber = try box.get("dealNumber")
    }

    public var reference: String { "SLB-\(dealNumber)" }
}

/// A finished review: a PDF, PNG or JPEG, told by its first bytes as the server does.
public struct ReportFile: Sendable {
    public let name: String
    let upload: UploadFile

    public init(name: String, data: Data) throws {
        let types: [(String, [UInt8])] = [("application/pdf", Array("%PDF-".utf8)), ("image/png", [0x89, 0x50, 0x4E, 0x47]), ("image/jpeg", [0xFF, 0xD8, 0xFF])]
        guard let type = types.first(where: { data.starts(with: $0.1) })?.0 else {
            throw APIError.response(.init(status: 400, code: .validationFailed, message: "Choose a PDF, PNG or JPEG file."))
        }
        self.name = name
        upload = UploadFile(name: name, contentType: type, data: data)
    }
}

public enum DueDiligenceAPI {
    public static func assign(_ client: APIClient, id: String, assigneeID: String) async throws {
        try await client.send(.post, "/api/v1/admin/service-requests/\(id)/assign", body: ["assigneeId": assigneeID])
    }

    public static func deliver(_ client: APIClient, id: String, report: ReportFile) async throws {
        try await client.upload("/api/v1/service-requests/\(id)/deliverable", field: "file", file: report.upload)
    }

    public static func list(_ client: APIClient, status: ServiceRequestStatus?) async throws -> [ServiceRequest] {
        try await client.get("/api/v1/admin/service-requests", query: .present(("status", status?.rawValue)), as: Items<ServiceRequest>.self).items
    }
}
