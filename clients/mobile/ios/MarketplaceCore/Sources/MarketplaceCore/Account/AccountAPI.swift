import Foundation
import ProductExitKit

/// The signed-in person's own account: `/api/v1/me` and what is under it. The password isn't here, because changing it
/// needs the session: see `SessionModel.changePassword`.
public struct AccountAPI: Sendable {
    private let client: APIClient

    public init(client: APIClient) { self.client = client }

    private struct UserAnswer: Decodable { let user: User }

    // MARK: Profile

    func user() async throws -> User {
        let answer: UserAnswer = try await client.get("/api/v1/me")
        return answer.user
    }

    func save(_ profile: ProfileUpdate) async throws { try await client.send(.patch, "/api/v1/me", body: profile) }

    /// - Parameter jpeg: under 2 MB.
    func savePhoto(_ jpeg: Data) async throws {
        try await client.upload("/api/v1/me/avatar", field: "photo", file: UploadFile(name: "photo.jpg", contentType: "image/jpeg", data: jpeg))
    }

    // MARK: Settings

    func settings() async throws -> AccountSettings { try await client.get("/api/v1/me/settings") }

    func save(_ settings: AccountSettings) async throws -> AccountSettings { try await client.put("/api/v1/me/settings", body: settings) }

    /// What prices can be shown in.
    func currencies() async throws -> [String] {
        struct Answer: Decodable { let supportedCurrencies: [String] }
        let answer: Answer = try await client.get("/api/v1/settings")
        return answer.supportedCurrencies
    }

    // MARK: Two-factor

    public func twoFactor() async throws -> TwoFactorStatus { try await client.get("/api/v1/me/mfa") }

    /// A new key each time. It does nothing until `confirmTwoFactor`.
    func startTwoFactor(password: String) async throws -> TwoFactorKey {
        try await client.post("/api/v1/me/mfa/setup", body: ["password": password])
    }

    func confirmTwoFactor(code: String) async throws -> RecoveryCodes {
        try await client.post("/api/v1/me/mfa/confirm", body: SecondFactor.code(code).fields)
    }

    func replaceRecoveryCodes(_ factor: SecondFactor) async throws -> RecoveryCodes {
        try await client.post("/api/v1/me/mfa/recovery-codes", body: factor.fields)
    }

    func turnOffTwoFactor(_ factor: SecondFactor) async throws {
        try await client.send(.post, "/api/v1/me/mfa/disable", body: factor.fields)
    }

    // MARK: Identity

    /// - Returns: Stripe's page, which works once and is a secret. Nil when there is nothing left for them to do there.
    func startIdentityCheck() async throws -> String? {
        struct Answer: Decodable { let verificationUrl: String }
        let answer: Answer = try await client.post("/api/v1/me/identity-verification")
        return answer.verificationUrl.isEmpty ? nil : answer.verificationUrl
    }

    /// Has the server ask Stripe how it went.
    func refreshIdentity() async throws { try await client.send(.post, "/api/v1/me/identity-verification/refresh") }

    // MARK: Data

    enum Export: Equatable, Sendable {
        case building
        case file(Data)
    }

    /// Once a day. Returns the id to ask for it with.
    func requestExport(password: String) async throws -> String {
        struct Answer: Decodable { let id: String }
        let answer: Answer = try await client.post("/api/v1/me/export", body: ["password": password])
        return answer.id
    }

    func export(_ id: String) async throws -> Export {
        let data = try await client.data(.get, "/api/v1/me/export/\(id)")
        // A 202 says how far it is, as JSON. A 200 is the ZIP.
        if data.starts(with: Data("PK".utf8)) { return .file(data) }
        struct Status: Decodable { let status: String }
        guard (try? APIJSON.decoder().decode(Status.self, from: data)) != nil else {
            throw APIError.decoding("The export is neither a ZIP nor a status.")
        }
        return .building
    }

    /// - Returns: when the account will be deleted. Every session has ended by then, this one too.
    func delete(password: String, confirmation: String) async throws -> Date {
        struct Answer: Decodable { let scheduledFor: Date }
        let answer: Answer = try await client.post("/api/v1/me/delete", body: ["password": password, "confirm": confirmation])
        return answer.scheduledFor
    }
}
