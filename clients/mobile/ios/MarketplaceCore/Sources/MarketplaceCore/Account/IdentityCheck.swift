import Foundation
import Observation
import ProductExitKit

/// Has Stripe check who someone is, on Stripe's own page. The app sees only how it went.
@MainActor
@Observable
public final class IdentityCheck {
    /// Stripe's page, while it is open. It works once and is a secret: never store or print it.
    public private(set) var page: URL?
    public private(set) var isWorking = false
    public private(set) var notice: String?

    public var status: KYCStatus { session.user?.kycStatus ?? .unknown }
    public var canStart: Bool { status == .unverified || status == .rejected }

    @ObservationIgnored private let session: SessionModel
    @ObservationIgnored private let api: AccountAPI

    public init(session: SessionModel) {
        self.session = session
        api = AccountAPI(client: session.client)
    }

    /// On the row in Account.
    public static func label(_ status: KYCStatus) -> String {
        switch status {
        case .unverified: "Not verified"
        case .pending: "Being checked"
        case .verified: "Verified"
        case .rejected: "Try again"
        case .unknown: "Unknown"
        }
    }

    public func start() async {
        guard !isWorking, page == nil else { return }
        isWorking = true
        defer { isWorking = false }
        notice = nil
        do {
            guard let address = try await api.startIdentityCheck() else {
                return await session.refreshUser() // already checked, or being checked
            }
            guard let url = URL(string: address), WebPage.isAllowed(url, hosts: WebPage.stripeHosts) else {
                notice = "Product Exit sent an address that isn't Stripe's, so it wasn't opened. Try again later, or contact support."
                return
            }
            page = url
        } catch is CancellationError {
        } catch {
            notice = error.code == .unavailable
                ? "Identity verification isn't available at the moment. Try again later, or contact support." : error.userMessage
        }
    }

    /// Call when Stripe's page has closed, however it closed.
    public func pageClosed() async {
        page = nil
        await refresh()
    }

    /// Reads how it went. A failure shows only to someone who is waiting for it.
    public func refresh() async {
        guard status != .verified else { return await session.refreshUser() }
        do {
            try await api.refreshIdentity()
            notice = nil
        } catch is CancellationError {
            return
        } catch {
            notice = "Couldn't check how it went. \(error.userMessage)"
        }
        await session.refreshUser()
    }

    /// Reads it again every 15 seconds while Stripe is checking. Run it while the screen is open.
    public func watch() async { await watch { try await Task.sleep(for: $0) } }

    func watch(sleep: @MainActor (Duration) async throws -> Void) async {
        while status == .pending {
            guard (try? await sleep(.seconds(15))) != nil, !Task.isCancelled else { return }
            if page == nil { await refresh() }
        }
    }
}
