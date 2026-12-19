import AdminCore
import ProductExitKit
import Testing

struct StaffAccessTests {
    @Test(arguments: [(PlatformRole.admin, true), (.support, true), (.user, false), (.unknown, false)])
    func onlyStaffMayEnter(role: PlatformRole, allowed: Bool) {
        let user = User(id: "1", email: "a@example.com", displayName: "A", platformRole: role)
        #expect((StaffAccess.rejection(for: user) == nil) == allowed)
    }

    @Test func passesAValueThrough() async throws {
        #expect(try await StaffResult.from { 3 } == .allowed(3))
    }

    @Test func twoFactorRequiredIsNotAnError() async throws {
        let result = try await StaffResult<Int>.from { throw Self.error(403, .mfaRequired) }
        #expect(result == .twoFactorRequired)
    }

    /// A demoted admin, or a server that is down, must not be told to turn on two-factor.
    @Test(arguments: [error(403, .forbidden), error(503, .unavailable), .sessionChanged])
    func otherErrorsAreThrown(_ expected: APIError) async {
        await #expect(throws: expected) { try await StaffResult<Int>.from { throw expected } }
    }

    private static func error(_ status: Int, _ code: APIErrorCode) -> APIError {
        .response(.init(status: status, code: code, message: "m"))
    }
}
