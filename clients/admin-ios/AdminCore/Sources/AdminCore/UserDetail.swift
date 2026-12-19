import Foundation
import ProductExitKit

/// An entry about an account in the audit log.
public struct AccountActivity: Decodable, Equatable, Identifiable, Sendable {
    public let id: Int
    let action: String
    public let actorName: String
    let data: [String: JSONValue]
    public let createdAt: Date

    public var label: String {
        switch action {
        case "user.suspended": "Suspended"
        case "user.reinstated": "Reinstated"
        case "user.role_changed": "Role changed"
        case "user.suspension_email": "Suspension email"
        case "user.reinstatement_email": "Reinstatement email"
        case "email.suppressed": "Email suppressed"
        case "email.suppression_cleared": "Email suppression cleared"
        case "referral.reward_rate_set": "Referral share changed"
        case "billing.success_fee_waiver_set": "Success fee waiver changed"
        default: action
        }
    }

    public var detail: String {
        var lines: [String] = []
        switch data["reason"]?.string {
        case "hard_bounce": lines.append("Hard bounce")
        case "complaint": lines.append("Spam complaint")
        case let reason?: lines.append(reason)
        case nil: break
        }
        if let from = data["from"]?.string, let to = data["to"]?.string { lines.append("\(from) → \(to)") }
        if let waived = data["waived"]?.bool { lines.append(waived ? "Success fee waived" : "Success fee restored") }
        if let to = data["toBps"] { lines.append("\(Self.share(data["fromBps"])) → \(Self.share(to))") }
        if data["sent"]?.bool == false, let error = data["error"]?.string { lines.append(error) }
        if data["sent"]?.bool == true { lines.append("Delivered to the mail server") }
        return lines.joined(separator: "\n")
    }

    private static func share(_ value: JSONValue?) -> String { value?.int.map(percent) ?? "default" }
}

/// 1250 as "12.5%".
public func percent(_ basisPoints: Int) -> String { FormParsing.text(basisPoints: basisPoints) + "%" }

public struct StaffUserDetail: Decodable, Equatable, Identifiable, Sendable {
    public enum SuppressionReason: String, ServerEnum {
        case hardBounce = "hard_bounce", complaint, unknown
        public var label: String {
            switch self {
            case .hardBounce: "a hard bounce"
            case .complaint: "a spam complaint"
            case .unknown: "a hard bounce or spam complaint"
            }
        }
    }

    public let id: String
    public let email: String
    public let displayName: String
    public let platformRole: PlatformRole
    public let kycStatus: KYCStatus
    public let backgroundCheckStatus: BackgroundCheckStatus
    public let suspendedAt: Date?
    public let suspensionReason: String
    public let createdAt: Date
    public let lastSignInAt: Date?
    public let listingCount: Int
    public let offersMade: Int
    public let dealsAsBuyer: Int
    public let dealsAsSeller: Int
    public let activity: [AccountActivity]
    public let emailSuppressedAt: Date?
    public let emailSuppressedReason: SuppressionReason?
    /// Nil for the platform's standard share.
    public let referralRewardBps: Int?
    public let referralDefaultBps: Int
    public let successFeeWaived: Bool
    public let successFeeBps: Int
}

extension KYCStatus {
    public var label: String {
        switch self {
        case .verified: "Verified"
        case .pending: "Pending"
        case .rejected: "Failed"
        case .unverified: "Not verified"
        case .unknown: "Unknown"
        }
    }
}

public enum SuspendState: Equatable, Sendable {
    case canSuspend, canReinstate
    /// An admin has to lose the role first.
    case isAdmin
    case isYou

    public init(_ user: StaffUserDetail, currentUserID: String) {
        self = user.id == currentUserID ? .isYou : user.suspendedAt != nil ? .canReinstate : user.platformRole == .admin ? .isAdmin : .canSuspend
    }
}

public struct SuspensionResult: Decodable, Equatable, Sendable {
    let user: StaffUser
    public let emailSent: Bool
    let emailError: String

    public var notice: String {
        emailSent ? "Done. \(user.displayName) was emailed." : "Done, but \(user.displayName) was not emailed. \(emailError)"
    }
}

extension StaffUsersAPI {
    private static func path(_ id: String, _ action: String = "") -> String { "/api/v1/admin/users/\(id)" + action }

    public static func detail(_ client: APIClient, id: String) async throws -> StaffUserDetail {
        struct Answer: Decodable { let user: StaffUserDetail }
        return try await client.get(path(id), as: Answer.self).user
    }

    public static func setRole(_ client: APIClient, id: String, _ role: PlatformRole) async throws {
        try await client.send(.patch, path(id), body: ["platformRole": role.rawValue])
    }

    /// They see the reason word for word.
    public static func suspend(_ client: APIClient, id: String, reason: String) async throws -> SuspensionResult {
        try await client.post(path(id, "/suspend"), body: ["reason": reason])
    }

    public static func reinstate(_ client: APIClient, id: String) async throws -> SuspensionResult {
        try await client.post(path(id, "/reinstate"))
    }

    public static func clearEmailSuppression(_ client: APIClient, id: String) async throws {
        try await client.send(.post, path(id, "/email-suppression/clear"))
    }

    /// - Parameter basisPoints: nil returns them to the standard share.
    public static func setReferralReward(_ client: APIClient, id: String, basisPoints: Int?) async throws {
        try await client.send(.put, path(id, "/referral-reward"), body: ["rewardBps": basisPoints])
    }

    public static func setSuccessFeeWaiver(_ client: APIClient, id: String, _ isWaived: Bool) async throws {
        try await client.send(.put, path(id, "/success-fee-waiver"), body: ["waived": isWaived])
    }
}
