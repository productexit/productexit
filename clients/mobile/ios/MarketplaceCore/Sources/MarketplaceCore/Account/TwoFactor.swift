import Foundation
import Observation
import ProductExitKit

public struct TwoFactorStatus: Decodable, Equatable, Sendable {
    public let enabled: Bool
    public let enabledAt: Date?
    public let recoveryCodesLeft: Int

    /// On the row in Account. Nil while it loads.
    public static func label(_ state: Loadable<TwoFactorStatus>) -> String? {
        switch state {
        case .loading: nil
        case .failed: "Couldn't load"
        case .loaded(let status): status.enabled ? "On" : "Off"
        }
    }
}

/// What an authenticator app needs to make codes for this account. A secret: only ever in memory.
public struct TwoFactorKey: Decodable, Equatable, Sendable, Secret {
    public let secret: String
    let otpauthUrl: String
    let qrPngBase64: String

    /// Opens an authenticator app with the key in it.
    public var link: URL? { URL(string: otpauthUrl).flatMap { $0.scheme?.lowercased() == "otpauth" ? $0 : nil } }
    /// A PNG, for another device's camera.
    public var qrCode: Data? { Data(base64Encoded: qrPngBase64) }
    /// In fours, for reading and typing.
    public var spacedSecret: String {
        stride(from: 0, to: secret.count, by: 4).map { String(secret.dropFirst($0).prefix(4)) }.joined(separator: " ")
    }
}

/// Each signs in once without the authenticator app. A secret, and the server never shows them again.
public struct RecoveryCodes: Decodable, Equatable, Sendable, Secret {
    public let codes: [String]

    enum CodingKeys: String, CodingKey { case codes = "recoveryCodes" }

    /// For copying and sharing.
    public var text: String { "Product Exit recovery codes\n\n\(codes.joined(separator: "\n"))\n" }
}

/// Turns two-factor on: their password, a key for the authenticator app, a code from it, then the recovery codes. Make one per screen,
/// so that the secrets go when it does.
@MainActor
@Observable
public final class TwoFactorSetup {
    public enum Step: Equatable, Sendable {
        case start
        case key(TwoFactorKey)
        case codes(RecoveryCodes)
        /// It is on, but the recovery codes never arrived. They need new ones.
        case codesLost
    }

    public private(set) var step = Step.start
    /// Theirs, which getting a key takes.
    public var password = ""
    public var code = "" { didSet { if code != oldValue { problem = nil } } }
    /// What is wrong with the code.
    public private(set) var problem: String?
    public private(set) var notice: String?
    public private(set) var isWorking = false

    @ObservationIgnored private let api: AccountAPI

    public init(client: APIClient) { api = AccountAPI(client: client) }

    /// Gets a key.
    public func start() async {
        guard !isWorking, step == .start else { return }
        guard !password.isEmpty else { return notice = "Enter your password." }
        isWorking = true
        defer { isWorking = false }
        notice = nil
        do {
            step = .key(try await api.startTwoFactor(password: password))
            password = ""
        } catch is CancellationError {
        } catch {
            notice = error.userMessage
        }
    }

    /// Sends `code`, which turns two-factor on.
    public func confirm() async {
        guard !isWorking, case .key = step else { return }
        (problem, notice) = (nil, nil)
        let digits = code.filter { !$0.isWhitespace }
        guard digits.count == 6, digits.allSatisfy(\.isNumber) else { return problem = "Enter the 6-digit code from your authenticator app." }
        isWorking = true
        defer { isWorking = false }
        do {
            step = .codes(try await api.confirmTwoFactor(code: digits))
        } catch is CancellationError {
        } catch where error.code == "MFA_ALREADY_ENABLED" {
            step = .codesLost // by an earlier try, whose answer was lost
        } catch where error.code == .mfaInvalidCode || error.code == .validationFailed {
            problem = error.userMessage
        } catch {
            notice = error.userMessage
            if error.mayHaveWorked {
                if let status = try? await api.twoFactor() {
                    if status.enabled { (step, notice) = (.codesLost, nil) }
                } else {
                    notice = "We didn't get an answer, so two-factor may be on, with recovery codes you haven't seen. "
                        + "Check your connection and try again before you leave."
                }
            }
        }
        if case .key = step {} else { code = "" }
    }
}

/// What needs a fresh code once two-factor is on.
@MainActor
@Observable
public final class TwoFactorChange {
    public enum Kind: Hashable, Sendable { case replaceCodes, turnOff }

    public let kind: Kind
    public private(set) var isWorking = false
    public private(set) var notice: String?
    /// The new recovery codes, when it was those they asked for.
    public private(set) var codes: RecoveryCodes?
    public private(set) var isDone = false

    @ObservationIgnored private let api: AccountAPI

    public init(_ kind: Kind, client: APIClient) {
        self.kind = kind
        api = AccountAPI(client: client)
    }

    public func submit(_ factor: SecondFactor) async {
        guard !isWorking, !isDone else { return }
        isWorking = true
        defer { isWorking = false }
        notice = nil
        do {
            switch kind {
            case .replaceCodes: codes = try await api.replaceRecoveryCodes(factor)
            case .turnOff: try await api.turnOffTwoFactor(factor)
            }
            isDone = true
        } catch is CancellationError {
        } catch {
            notice = error.userMessage
            guard error.mayHaveWorked else { return }
            switch kind {
            case .replaceCodes:
                notice = "We didn't get an answer, so your recovery codes may have changed and the old ones stopped working. "
                    + "Make new ones now with the next code from your app."
            case .turnOff:
                if let status = try? await api.twoFactor(), !status.enabled { (isDone, notice) = (true, nil) }
            }
        }
    }
}
