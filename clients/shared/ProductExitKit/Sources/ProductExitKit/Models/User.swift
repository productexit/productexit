import Foundation

public enum PlatformRole: String, ServerEnum {
    case user, support, admin, unknown

    /// Support or admin. The server decides what either may do.
    public var isStaff: Bool { self == .support || self == .admin }
}

public enum KYCStatus: String, ServerEnum {
    case unverified, pending, verified, rejected, unknown
}

public enum BackgroundCheckStatus: String, ServerEnum {
    case none, pending, clear, consider, suspended, expired, canceled, unknown
}

public struct User: Codable, Hashable, Sendable, Identifiable {
    public let id: String
    public let email: String
    public let displayName: String
    public let platformRole: PlatformRole
    public let kycStatus: KYCStatus
    public let backgroundCheckStatus: BackgroundCheckStatus
    public let firstName: String
    public let lastName: String
    public let about: String
    public let expertise: [String]
    /// May be a path on the API host. Empty when there is no picture.
    public let avatarUrl: String
    public let emailVerified: Bool
    public let residenceCountry: String
    public let identityError: String
    public let identityVerifiedAt: Date?
    public let createdAt: Date?

    public init(
        id: String, email: String, displayName: String, platformRole: PlatformRole = .user,
        kycStatus: KYCStatus = .unverified, backgroundCheckStatus: BackgroundCheckStatus = .none,
        firstName: String = "", lastName: String = "", about: String = "", expertise: [String] = [],
        avatarUrl: String = "", emailVerified: Bool = false, residenceCountry: String = "",
        identityError: String = "", identityVerifiedAt: Date? = nil, createdAt: Date? = nil
    ) {
        self.id = id
        self.email = email
        self.displayName = displayName
        self.platformRole = platformRole
        self.kycStatus = kycStatus
        self.backgroundCheckStatus = backgroundCheckStatus
        self.firstName = firstName
        self.lastName = lastName
        self.about = about
        self.expertise = expertise
        self.avatarUrl = avatarUrl
        self.emailVerified = emailVerified
        self.residenceCountry = residenceCountry
        self.identityError = identityError
        self.identityVerifiedAt = identityVerifiedAt
        self.createdAt = createdAt
    }

    /// Only who the person is is required, so an app already installed survives a change to the rest.
    public init(from decoder: any Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        func text(_ key: CodingKeys) throws -> String { try c.decodeIfPresent(String.self, forKey: key) ?? "" }
        self.init(
            id: try c.decode(String.self, forKey: .id),
            email: try c.decode(String.self, forKey: .email),
            displayName: try c.decode(String.self, forKey: .displayName),
            platformRole: try c.decode(PlatformRole.self, forKey: .platformRole),
            kycStatus: try c.decodeIfPresent(KYCStatus.self, forKey: .kycStatus) ?? .unknown,
            backgroundCheckStatus: try c.decodeIfPresent(BackgroundCheckStatus.self, forKey: .backgroundCheckStatus) ?? .unknown,
            firstName: try text(.firstName),
            lastName: try text(.lastName),
            about: try text(.about),
            expertise: try c.decodeIfPresent([String].self, forKey: .expertise) ?? [],
            avatarUrl: try text(.avatarUrl),
            emailVerified: try c.decodeIfPresent(Bool.self, forKey: .emailVerified) ?? false,
            residenceCountry: try text(.residenceCountry),
            identityError: try text(.identityError),
            identityVerifiedAt: try c.decodeIfPresent(Date.self, forKey: .identityVerifiedAt),
            createdAt: try c.decodeIfPresent(Date.self, forKey: .createdAt)
        )
    }
}
