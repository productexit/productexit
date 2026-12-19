import Foundation
import Network
import Testing
@testable import ProductExitKit

/// The real URLSession against a small local server, for what a fake can't show.
@Suite(.timeLimit(.minutes(1))) struct URLSessionTransportTests {
    @Test func setCookieIsReadableButNeverSentBack() async throws {
        let server = try await LocalServer { _ in
            "HTTP/1.1 200 OK\r\nSet-Cookie: other=1; Expires=Thu, 10 Dec 2099 00:00:00 GMT\r\nSet-Cookie: bts_refresh=tok; Path=/; HttpOnly; Secure\r\nContent-Length: 2\r\nConnection: close\r\n\r\n{}"
        }
        let transport = URLSessionTransport()
        var request = URLRequest(url: server.url("/api/v1/auth/login"))
        request.httpShouldHandleCookies = false
        #expect(RefreshCookie.token(in: try await transport.send(request)) == "tok")
        _ = try await transport.send(request)
        request.setValue("bts_refresh=mine", forHTTPHeaderField: "Cookie")
        _ = try await transport.send(request)
        let seen = await server.seen.map { $0.lowercased() }
        #expect(seen.count == 3)
        #expect(!seen[1].contains("cookie:"))
        #expect(seen[2].contains("cookie: bts_refresh=mine"))
    }

    @Test func redirectsAreNotFollowed() async throws {
        let server = try await LocalServer { _ in
            "HTTP/1.1 302 Found\r\nLocation: /elsewhere\r\nContent-Length: 0\r\nConnection: close\r\n\r\n"
        }
        let response = try await URLSessionTransport().send(URLRequest(url: server.url("/start")))
        #expect(response.status == 302)
        #expect(await server.seen.count == 1)
    }
}

private actor LocalServer {
    private let listener: NWListener
    private(set) var seen: [String] = []
    nonisolated let port: UInt16

    nonisolated func url(_ path: String) -> URL { URL(string: "http://127.0.0.1:\(port)\(path)")! }

    init(_ reply: @escaping @Sendable (String) -> String) async throws {
        let parameters = NWParameters.tcp
        parameters.requiredLocalEndpoint = .hostPort(host: "127.0.0.1", port: .any)
        let listener = try NWListener(using: parameters)
        self.listener = listener
        let (connections, incoming) = AsyncStream.makeStream(of: NWConnection.self)
        listener.newConnectionHandler = { incoming.yield($0) }
        let (states, changes) = AsyncStream.makeStream(of: NWListener.State.self)
        listener.stateUpdateHandler = { changes.yield($0) }
        listener.start(queue: .global())
        for await state in states {
            if case .ready = state { break }
            if case .failed(let error) = state { throw error }
        }
        port = listener.port!.rawValue
        Task { [weak self] in
            for await connection in connections {
                guard let self else { return }
                let saw: @Sendable (String) async -> Void = { await self.saw($0) }
                connection.start(queue: .global())
                connection.receive(minimumIncompleteLength: 1, maximumLength: 65_536) { data, _, _, _ in
                    let text = String(decoding: data ?? Data(), as: UTF8.self)
                    Task {
                        await saw(text)
                        connection.send(content: Data(reply(text).utf8), completion: .contentProcessed { _ in connection.cancel() })
                    }
                }
            }
        }
    }

    private func saw(_ text: String) { seen.append(text) }
    deinit { listener.cancel() }
}
