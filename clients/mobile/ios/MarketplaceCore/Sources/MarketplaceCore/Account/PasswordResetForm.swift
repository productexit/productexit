import Observation
import ProductExitKit

/// Asks for a link to choose a new password. The answer is the same whether or not the address has an account.
@MainActor
@Observable
public final class PasswordResetForm {
    /// What is wrong with the address.
    public private(set) var problem: String?
    /// Why it couldn't be sent.
    public private(set) var notice: String?
    public private(set) var isWorking = false
    /// The address the server accepted.
    public private(set) var sentTo: String?

    @ObservationIgnored private let client: APIClient

    public init(client: APIClient) { self.client = client }

    public func send(to email: String) async {
        guard !isWorking else { return }
        let email = EmailAddress.cleaned(email)
        problem = EmailAddress.problem(with: email)
        notice = nil
        guard problem == nil else { return }
        isWorking = true
        defer { isWorking = false }
        do {
            try await client.send(.post, "/api/v1/auth/password-reset", body: ["email": email])
            sentTo = email
        } catch is CancellationError {
        } catch {
            notice = error.userMessage
        }
    }

    /// Back to the form, for another address or another email.
    public func startAgain() { sentTo = nil }
}
