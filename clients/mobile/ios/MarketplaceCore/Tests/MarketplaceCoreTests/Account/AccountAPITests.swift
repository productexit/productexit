import Foundation
import ProductExitKit
import Testing
@testable import MarketplaceCore

@MainActor
@Suite(.timeLimit(.minutes(1)))
struct AccountAPITests {
    private let server = FakeServer()
    private let session: SessionModel
    private let api: AccountAPI

    init() async {
        session = await server.signedIn()
        api = AccountAPI(client: session.client)
    }

    @Test func exportIsBuildingOrAFile() async throws {
        let path = "/api/v1/me/export"
        server[path] = .json(#"{"id":"e1","status":"queued"}"#, status: 202)
        #expect(try await api.requestExport(password: "my password") == "e1")
        #expect(server.bodies(to: path) as NSArray == [["password": "my password"]])
        server["\(path)/e1"] = .json(#"{"id":"e1","status":"running"}"#, status: 202)
        #expect(try await api.export("e1") == .building)
        server["\(path)/e1"] = HTTPResponse(status: 200, body: Data("PK\u{3}\u{4}zip".utf8))
        #expect(try await api.export("e1") == .file(Data("PK\u{3}\u{4}zip".utf8)))
        server["\(path)/e1"] = HTTPResponse(status: 200, body: Data("<html>".utf8))
        await #expect(throws: APIError.self) { try await api.export("e1") }
    }

    @Test func deletingSendsThePasswordAndTheTypedWord() async throws {
        server["/api/v1/me/delete"] = .json(#"{"scheduledFor":"2027-01-02T10:00:00Z"}"#, status: 202)
        #expect(try await api.delete(password: " pw ", confirmation: "DELETE") == Date(timeIntervalSince1970: 1_798_884_000))
        #expect(server.bodies(to: "/api/v1/me/delete") as NSArray == [["password": " pw ", "confirm": "DELETE"]])
    }

    @Test func thePhotoGoesInItsOwnField() async throws {
        server["/api/v1/me/avatar"] = .me()
        try await api.savePhoto(Data("jpeg".utf8))
        let body = String(decoding: server.requests(to: "/api/v1/me/avatar").first?.httpBody ?? Data(), as: UTF8.self)
        #expect(body.contains(#"name="photo"; filename="photo.jpg""#) && body.contains("Content-Type: image/jpeg"))
    }

    @Test func codesGoInTheFieldTheyBelongIn() async throws {
        server["/api/v1/me/mfa/disable"] = HTTPResponse(status: 204)
        try await api.turnOffTwoFactor(.code("123 456"))
        try await api.turnOffTwoFactor(.recoveryCode("ABCD-2345"))
        #expect(server.bodies(to: "/api/v1/me/mfa/disable") as NSArray == [["code": "123456"], ["recoveryCode": "ABCD-2345"]])
    }

    @Test func secretsDoNotPrint() throws {
        let key = try APIJSON.decoder().decode(
            TwoFactorKey.self, from: Data(#"{"secret":"S3CRETKEY","otpauthUrl":"otpauth://totp/x?secret=S3CRETKEY","qrPngBase64":"aGk="}"#.utf8)
        )
        let codes = try APIJSON.decoder().decode(RecoveryCodes.self, from: Data(#"{"recoveryCodes":["S3CRETCODE"]}"#.utf8))
        for step in [TwoFactorSetup.Step.key(key), .codes(codes)] {
            var dumped = ""
            dump(step, to: &dumped)
            #expect(!"\(step)\(String(reflecting: step))\(dumped)".contains("S3CRET"))
        }
        #expect(key.link != nil && key.spacedSecret == "S3CR ETKE Y" && key.qrCode == Data("hi".utf8) && codes.text.contains("S3CRETCODE"))
    }

    @Test func onlyAnAuthenticatorLinkIsOpened() throws {
        let json = #"{"secret":"A","otpauthUrl":"https://evil.test","qrPngBase64":""}"#
        #expect(try APIJSON.decoder().decode(TwoFactorKey.self, from: Data(json.utf8)).link == nil)
    }
}
