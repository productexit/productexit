import Foundation
import Observation
import ProductExitKit

/// Signing up for the weekly digest. Works signed out. The server emails a link, and nothing else is sent until it is
/// opened. Make one per screen and `load` it when the screen appears.
@MainActor
@Observable
public final class Newsletter {
    /// Where the signup came from, for the server's records.
    public static let source = "ios_app"

    /// What is wrong with the address.
    public private(set) var problem: String?
    /// Why it wasn't sent.
    public private(set) var notice: String?
    public private(set) var isSending = false
    /// Where the confirmation link went, once it has.
    public private(set) var subscribedEmail: String?
    public let botCheck = BotCheck()

    @ObservationIgnored private let client: APIClient
    @ObservationIgnored private var hasLoaded = false

    public init(client: APIClient) { self.client = client }

    public static let sentMessage = "Check your inbox. We sent a link to confirm the address; the digest starts once you open "
        + "it. If you already get the digest, there’s nothing to do."

    /// What VoiceOver says when a try fails.
    public var announcement: String? { problem ?? notice ?? botCheck.problem }

    public func load() async {
        guard !hasLoaded else { return }
        hasLoaded = true
        // Its own task: opening another screen cancels the view's, and the check would stay at "loading".
        await Task { [client, botCheck] in await botCheck.load(from: client) }.value
    }

    /// Call when they change the address, so an old problem doesn't stay next to it.
    public func edited() { problem = nil }

    /// - Returns: whether the server took it. It says the same whether or not the address is already subscribed.
    @discardableResult
    public func subscribe(email: String) async -> Bool {
        guard !isSending else { return false }
        notice = nil
        let address = EmailAddress.cleaned(email)
        problem = EmailAddress.problem(with: address) ?? (address.utf8.count > 254 ? "Enter a valid email address." : nil)
        guard problem == nil, botCheck.allowsSubmit() else { return false }
        isSending = true
        defer {
            isSending = false
            botCheck.reset() // a token works once
        }
        struct Body: Encodable, Sendable {
            let email: String
            let source: String
            let turnstileToken: String?
        }
        do {
            try await client.send(.post, "/api/v1/newsletter", body: Body(
                email: address, source: Self.source, turnstileToken: botCheck.token
            ))
            subscribedEmail = address
            return true
        } catch is CancellationError {
        } catch {
            if error.code == .validationFailed || error.code == .badRequest {
                problem = error.userMessage
            } else {
                notice = error.userMessage
            }
        }
        return false
    }
}
