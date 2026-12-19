import Foundation
import Security
import Synchronization

/// Where the refresh token is kept between launches.
///
/// Synchronous on purpose: `AuthSession` must save a rotated token without giving up its actor.
public protocol RefreshTokenStore: Sendable {
    /// The saved token, or nil when there is none. Throws when it can't tell, which must not look like signed out.
    func load() throws -> String?
    func save(_ token: String) throws
    func delete() throws
}

/// Keeps the token in the Keychain, on this device only.
public struct KeychainRefreshTokenStore: RefreshTokenStore {
    public struct KeychainError: Error, Equatable {
        public let status: OSStatus
    }

    let service: String
    let account: String

    /// - Parameters:
    ///   - service: the app's bundle identifier, for example.
    ///   - account: the API origin (`APIConfiguration.origin`), so each server has its own token.
    public init(service: String, account: String) {
        self.service = service
        self.account = account
    }

    public func load() throws -> String? {
        var query = self.query
        query[kSecReturnData] = true
        query[kSecMatchLimit] = kSecMatchLimitOne
        var result: CFTypeRef?
        let status = SecItemCopyMatching(query as CFDictionary, &result)
        switch status {
        case errSecSuccess:
            guard let data = result as? Data, let token = String(data: data, encoding: .utf8) else {
                throw KeychainError(status: errSecDecode)
            }
            return token.isEmpty ? nil : token
        case errSecItemNotFound:
            return nil
        default:
            throw KeychainError(status: status)
        }
    }

    public func save(_ token: String) throws {
        let values = self.values(for: token)
        var status = SecItemUpdate(query as CFDictionary, values as CFDictionary)
        if status == errSecItemNotFound {
            status = SecItemAdd(query.merging(values) { $1 } as CFDictionary, nil)
        }
        guard status == errSecSuccess else { throw KeychainError(status: status) }
    }

    public func delete() throws {
        let status = SecItemDelete(query as CFDictionary)
        guard status == errSecSuccess || status == errSecItemNotFound else { throw KeychainError(status: status) }
    }

    var query: [CFString: Any] {
        [kSecClass: kSecClassGenericPassword, kSecAttrService: service, kSecAttrAccount: account]
    }

    func values(for token: String) -> [CFString: Any] {
        [kSecValueData: Data(token.utf8), kSecAttrAccessible: kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly]
    }
}

/// Forgets everything when the app closes. For tests and previews.
public final class InMemoryRefreshTokenStore: RefreshTokenStore {
    private let token: Mutex<String?>

    public init(token: String? = nil) { self.token = Mutex(token) }

    public func load() -> String? { token.withLock { $0 } }
    public func save(_ token: String) { self.token.withLock { $0 = token } }
    public func delete() { token.withLock { $0 = nil } }
}
