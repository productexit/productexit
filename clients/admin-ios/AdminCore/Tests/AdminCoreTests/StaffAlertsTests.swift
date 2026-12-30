import AdminCore
import Foundation
import ProductExitKit
import Testing

struct StaffAlertsTests {
    @Test func settings() async throws {
        let api = FakeAPI(always: #"{"signups":true,"listings":false,"flags":true,"revenue":false}"#)
        let settings = try await StaffAlertsAPI.settings(api.client)
        #expect(StaffAlertKind.allCases.map { settings[$0] } == [true, false, true, false])
        try await StaffAlertsAPI.set(api.client, .revenue, true)
        #expect(api.sent.map(\.line) == ["GET /me/staff-alerts", "PUT /me/staff-alerts"])
        #expect(api.sent[1].json == #"{"revenue":true}"#) // the others are left as they are
    }

    @Test func supportHasNoMoneySwitch() {
        #expect(StaffAlertKind.visible(to: .admin) == [.signups, .listings, .flags, .revenue])
        #expect(StaffAlertKind.visible(to: .support) == [.signups, .listings, .flags])
    }

    @Test(arguments: [
        ("/admin/users/u1", .user("u1"), nil),
        ("/admin/users", .section(.accounts), nil),
        ("/admin/listings/l1", .listing("l1"), .listing("l1")),
        ("/admin/listings", .section(.listings), .section(.listings)),
        ("/admin/listings?flagged=true", .listings(ListingFilter(flagged: true)), .listings(ListingFilter(flagged: true))),
        ("/admin/billing", .section(.revenue), nil),
        ("/admin/something-new", nil, nil),
        ("/listings/l1", nil, nil),
        ("", nil, nil),
    ] as [(String, AdminRoute?, AdminRoute?)])
    func tapsOpenWhatThePersonMayOpen(link: String, admin: AdminRoute?, support: AdminRoute?) {
        #expect(AdminRoute(alertLink: link, role: .admin) == admin)
        #expect(AdminRoute(alertLink: link, role: .support) == support)
    }

    /// The links are the server's: each one it can send opens something for an admin.
    @Test func everyLinkTheServerSendsOpens() throws {
        let root = URL(filePath: #filePath).deletingLastPathComponent().appending(path: "../../../../..").standardizedFileURL
        let server = try String(contentsOf: root.appending(path: "server/internal/service/staff_alerts.go"), encoding: .utf8)
        let links = server.matches(of: /alert\w+Link\s+= "([^"]+)"/).map { String($0.1) }
        #expect(links.count == 4)
        for link in links { #expect(AdminRoute(alertLink: link, role: .admin) != nil, "\(link)") }
    }
}

/// `PushRegistration` for this app: the marketplace's tests (PushRegistrationTests) cover the rest of its rules.
@MainActor
struct AdminPushTests {
    @MainActor private final class System: PushSystem {
        func permission() async -> PushPermission { .allowed }
        func requestPermission() async -> Bool { true }
        func register() {}
        func unregister() {}
        func removeDelivered() {}
        func setBadge(_ count: Int) {}
    }

    @MainActor private final class Store: PushStore {
        var token: String?
        var account: PushAccount?
        var hasAsked = false
    }

    @Test func theTokenIsRegisteredForTheAdminAppAndRemovedOnSignOut() async throws {
        let api = FakeAPI()
        let configuration = try APIConfiguration(baseURL: "https://api.test")
        let auth = AuthSession(configuration: configuration, store: Tokens(), transport: SigningIn())
        let session = SessionModel(session: auth, client: APIClient(configuration: configuration, session: auth, transport: api))
        let store = Store()
        let push = PushRegistration(session: session, system: System(), store: store, environment: .sandbox, app: .admin)
        push.start()
        await session.signIn(email: "a@x.test", password: "p")
        try #require(session.user != nil, "\(session.errorMessage ?? "")")
        await push.sessionChanged()
        await push.received(token: Data([0xAB, 0x01]))
        let put = try #require(api.sent.first { $0.line == "PUT /me/push-devices" })
        #expect(put.json == #"{"app":"admin","environment":"sandbox","token":"ab01"}"#)
        await session.signOut()
        #expect(api.sent.contains { $0.line == "DELETE /me/push-devices/ab01" })
        #expect(store.token == nil && store.account == nil)
    }

    /// Answers the sign-in, with its refresh cookie.
    private struct SigningIn: HTTPTransport {
        func send(_ request: URLRequest) async throws -> HTTPResponse {
            guard request.url?.path == "/api/v1/auth/login" else { return HTTPResponse(status: 204) }
            let user = String(decoding: try JSONEncoder().encode(User(id: "u1", email: "a@x.test", displayName: "Ada", platformRole: .admin)), as: UTF8.self)
            return HTTPResponse(
                status: 200, headers: ["Set-Cookie": "bts_refresh=r; Path=/api/v1/auth; HttpOnly"],
                body: Data(#"{"user":\#(user),"accessToken":"t","accessTokenExpiresAt":"2099-01-01T00:00:00Z"}"#.utf8)
            )
        }
    }

    private struct Tokens: RefreshTokenStore {
        func load() throws -> String? { nil }
        func save(_ token: String) throws {}
        func delete() throws {}
    }
}
