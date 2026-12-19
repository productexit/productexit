import Foundation
import Testing
@testable import ProductExitKit

struct UploadTests {
    private func body(_ request: URLRequest) -> String { String(decoding: request.httpBody ?? Data(), as: UTF8.self) }

    @Test func uploadSendsMultipart() async throws {
        let rig = Rig { _ in Reply.noContent }
        try await rig.client.upload("/x", field: "file", file: UploadFile(name: "report.pdf", contentType: "application/pdf", data: Data("%PDF".utf8)))
        let request = try #require(rig.transport.requests.first)
        let type = try #require(request.value(forHTTPHeaderField: "Content-Type"))
        let boundary = try #require(type.split(separator: "boundary=").last.map(String.init))
        #expect(type == "multipart/form-data; boundary=\(boundary)")
        #expect(request.httpMethod == "POST")
        #expect(body(request) == "--\(boundary)\r\nContent-Disposition: form-data; name=\"file\"; filename=\"report.pdf\"\r\n"
            + "Content-Type: application/pdf\r\n\r\n%PDF\r\n--\(boundary)--\r\n")
    }

    @Test func fieldsAndSeveralFilesDecodeAnAnswer() async throws {
        let rig = Rig { _ in Reply.ok }
        let files = ["a.png", "b.png"].map { UploadFile(name: $0, contentType: "image/png", data: Data([0xFF, 0x00])) }
        let answer: OK = try await rig.client.upload("/x", fields: ["note": "héllo", "body": "two\r\nlines"], field: "files", files: files)
        #expect(answer.ok)
        let data = try #require(rig.transport.requests.first?.httpBody)
        let text = String(decoding: data, as: UTF8.self)
        #expect(text.contains("name=\"note\"\r\n\r\nhéllo\r\n"))
        #expect(text.contains("name=\"body\"\r\n\r\ntwo\r\nlines\r\n"))
        #expect(text.contains("filename=\"a.png\"") && text.contains("filename=\"b.png\""))
        #expect(data.range(of: Data([0xFF, 0x00])) != nil)
    }

    /// A file name is the person's own text and goes into a header.
    @Test func aFileNameCannotAddHeaders() async throws {
        let rig = Rig { _ in Reply.noContent }
        try await rig.client.upload("/x", field: "file", file: UploadFile(name: "a\"\r\nX-Evil: 1\\.pdf", contentType: "application/pdf", data: Data()))
        #expect(body(rig.transport.requests[0]).contains("filename=\"aX-Evil: 1.pdf\"\r\n"))
    }

    @Test func anUploadIsSentAgainAfterARefresh() async throws {
        let tries = Counter()
        let rig = Rig { request in
            switch request.path {
            case "/api/v1/auth/login": Reply.session()
            case "/api/v1/auth/refresh": Reply.session(access: "access-2", refresh: "refresh-2")
            default: tries.next() == 1 ? Reply.unauthorized : Reply.noContent
            }
        }
        try await rig.signIn()
        try await rig.client.upload("/x", field: "file", file: UploadFile(name: "a", contentType: "image/png", data: Data("z".utf8)))
        let sent = rig.transport.requests(to: "/x")
        #expect(sent.map(\.bearer) == ["Bearer access-1", "Bearer access-2"])
        #expect(sent[0].httpBody == sent[1].httpBody)
    }

    /// Their answers carry a refresh token only `AuthSession` may handle.
    @Test func uploadsRefuseThePathsThatWriteTheRefreshToken() async {
        let rig = Rig { _ in Reply.noContent }
        let file = UploadFile(name: "a", contentType: "image/png", data: Data())
        for path in AuthSession.cookiePaths {
            await #expect(throws: APIError.self) { try await rig.client.upload(path, field: "file", file: file) }
            await #expect(throws: APIError.self) { let _: OK = try await rig.client.upload(path, field: "files", files: [file]) }
        }
        #expect(rig.transport.requests.isEmpty)
    }
}
